package stats

import (
	"fmt"
	"slices"
	"sort"
	"time"
)

// Status of a node or of the cluster.
const (
	StatusOK       = "ok"
	StatusUnknown  = "unknown" // not read yet: Galley just started
	StatusWarning  = "warning"
	StatusCritical = "critical"
)

var statusRank = map[string]int{StatusOK: 0, StatusUnknown: 1, StatusWarning: 2, StatusCritical: 3}

func worse(a, b string) string {
	if statusRank[b] > statusRank[a] {
		return b
	}
	return a
}

// Thresholds of the health status.
type Thresholds struct {
	// Share of the machine's CPU: Typesense has no CPU limit, the machine is what saturates.
	CPUWarning  float64 `json:"cpu_warning"`
	CPUCritical float64 `json:"cpu_critical"`
	// Share of the container's memory limit, or of the machine's memory without one.
	MemoryWarning  float64 `json:"memory_warning"`
	MemoryCritical float64 `json:"memory_critical"`
	// Share of the data volume.
	DiskWarning  float64 `json:"disk_warning"`
	DiskCritical float64 `json:"disk_critical"`
	// A node's search latency is a warning over LatencyFactor times its median of the last hour, and over LatencyFloorMS
	// so that 1 ms becoming 2 ms is not one. Minutes with fewer than LatencyMinSearches searches are left out of the median.
	LatencyFactor      float64 `json:"latency_factor"`
	LatencyFloorMS     float64 `json:"latency_floor_ms"`
	LatencyMinSearches float64 `json:"latency_min_searches"`
	// Write batches waiting this many minutes in a row are a warning: a moment of it is normal under an import.
	PendingMinutes int `json:"pending_minutes"`
}

// DefaultThresholds are the thresholds in use: change them here.
var DefaultThresholds = Thresholds{
	CPUWarning: 70, CPUCritical: 85,
	MemoryWarning: 80, MemoryCritical: 90,
	DiskWarning: 80, DiskCritical: 90,
	LatencyFactor: 2, LatencyFloorMS: 10, LatencyMinSearches: 30,
	PendingMinutes: 2,
}

// level is the status of value against its warning and critical thresholds.
func level(value, warning, critical float64) string {
	switch {
	case value > critical:
		return StatusCritical
	case value > warning:
		return StatusWarning
	}
	return StatusOK
}

// nodeNow is the latest reading of a node: its requests every 10 seconds, its resources and role every 30.
type nodeNow struct {
	reachable bool // /stats.json answered
	healthy   bool // /health said ok
	role      string
	// Host figures of /metrics.json, once read.
	metrics                             bool
	cpu, mem, memTotal, disk, diskTotal float64
	container                           *containerUsage
	// Per second, monitoring left out.
	rps, searchRPS, writeRPS, overloaded float64
	searchLatency                        float64 // ms, weighted by the searches
	pending                              float64
}

// Health is the state of a cluster now: the status of each node, and of the cluster.
type Health struct {
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
	// Up counts the nodes that answer and say they are healthy.
	Up     int    `json:"up"`
	Total  int    `json:"total"`
	Leader string `json:"leader"`

	// Cluster figures, from the nodes that answer. CPU is their average and the busiest; Memory and Disk the node
	// closest to its limit, the one at risk: every node holds the whole data, a sum would count each copy.
	CPU           float64 `json:"cpu"`
	CPUMax        float64 `json:"cpu_max"`
	Busiest       string  `json:"busiest"`
	Memory        float64 `json:"memory"`
	MemoryNode    string  `json:"memory_node"`
	Disk          float64 `json:"disk"`
	DiskNode      string  `json:"disk_node"`
	RPS           float64 `json:"rps"`
	SearchRPS     float64 `json:"search_rps"`
	WriteRPS      float64 `json:"write_rps"`
	SearchLatency float64 `json:"search_latency"` // weighted by each node's searches
	LatencyMax    float64 `json:"latency_max"`
	Pending       float64 `json:"pending"`    // the most on a node
	Overloaded    float64 `json:"overloaded"` // requests turned away per second, all nodes

	// Alerts is the level of each figure that is not ok: cpu, memory, disk, latency, pending, overloaded.
	Alerts     map[string]string `json:"alerts"`
	Nodes      []NodeHealth      `json:"nodes"`
	Thresholds Thresholds        `json:"thresholds"`
}

type NodeHealth struct {
	URL       string            `json:"url"`
	Status    string            `json:"status"`
	Reasons   []string          `json:"reasons"`
	Alerts    map[string]string `json:"alerts"`
	Reachable bool              `json:"reachable"`
	Healthy   bool              `json:"healthy"`
	Role      string            `json:"role,omitempty"`

	CPU          float64  `json:"cpu"`           // % of the machine
	ContainerCPU *float64 `json:"container_cpu"` // cores, with a container source
	// Memory is a share of MemoryLimit: the container's limit, or the machine's memory without one.
	Memory            float64 `json:"memory"`
	MemoryUsed        float64 `json:"memory_used"`
	MemoryLimit       float64 `json:"memory_limit"`
	MemoryOfContainer bool    `json:"memory_of_container"`
	Disk              float64 `json:"disk"`
	DiskUsed          float64 `json:"disk_used"`
	DiskTotal         float64 `json:"disk_total"`

	RPS           float64 `json:"rps"`
	SearchRPS     float64 `json:"search_rps"`
	WriteRPS      float64 `json:"write_rps"`
	SearchLatency float64 `json:"search_latency"`
	Pending       float64 `json:"pending"`
	Overloaded    float64 `json:"overloaded"`

	metrics bool // CPU, memory and disk read: the cluster averages leave the others out
}

// Health evaluates the cluster from the latest reading of each node and the last hour of statistics.
func (c *Collector) Health(cluster string) (*Health, error) {
	urls := c.nodeURLs(cluster)
	hist, err := c.lastHour(cluster)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	latest := map[string]nodeNow{}
	for _, u := range urls {
		if n := c.latest[u]; n != nil {
			cp := *n
			latest[u] = cp
		}
	}
	c.mu.Unlock()

	t := DefaultThresholds
	h := &Health{Status: StatusOK, Reasons: []string{}, Total: len(urls), Alerts: map[string]string{}, Thresholds: t}
	var answering []NodeHealth
	unknown := 0
	for _, u := range urls {
		n, ok := latest[u]
		var nh NodeHealth
		if !ok {
			nh = NodeHealth{URL: u, Status: StatusUnknown, Reasons: []string{"not read yet"}, Alerts: map[string]string{}}
			unknown++
		} else {
			nh = evaluateNode(u, n, nodeHistory(hist, u), t)
		}
		h.Nodes = append(h.Nodes, nh)
		h.Status = worse(h.Status, nh.Status)
		if nh.Reachable && nh.Healthy {
			h.Up++
		}
		if nh.Reachable {
			answering = append(answering, nh)
		}
		if nh.Role == "leader" {
			h.Leader = u
		}
	}
	if unknown == len(urls) {
		h.Status = StatusUnknown
		return h, nil
	}
	for _, nh := range h.Nodes {
		if nh.Status != StatusOK && nh.Status != StatusUnknown {
			h.Reasons = append(h.Reasons, fmt.Sprintf("%s: %s", nodeName(nh.URL), nh.Reasons[0]))
		}
	}
	// While a node has not been read yet, right after Galley starts, its absence says nothing of the quorum or leader.
	if len(urls) > 1 && unknown == 0 {
		if h.Leader == "" {
			h.Status = StatusCritical
			h.Reasons = append([]string{"no leader: writes are refused"}, h.Reasons...)
		}
		if quorum := len(urls)/2 + 1; len(answering) < quorum {
			h.Status = StatusCritical
			h.Reasons = append([]string{fmt.Sprintf("quorum lost: %d of %d nodes answer, %d needed", len(answering), len(urls), quorum)}, h.Reasons...)
		}
	}

	var searches, latencySum float64
	measured := 0
	for _, nh := range answering {
		if nh.metrics {
			measured++
		}
	}
	for _, nh := range answering {
		if nh.metrics {
			h.CPU += nh.CPU / float64(measured)
		}
		if nh.CPU >= h.CPUMax {
			h.CPUMax, h.Busiest = nh.CPU, nh.URL
		}
		if nh.Memory >= h.Memory {
			h.Memory, h.MemoryNode = nh.Memory, nh.URL
		}
		if nh.Disk >= h.Disk {
			h.Disk, h.DiskNode = nh.Disk, nh.URL
		}
		h.RPS += nh.RPS
		h.SearchRPS += nh.SearchRPS
		h.WriteRPS += nh.WriteRPS
		searches += nh.SearchRPS
		latencySum += nh.SearchLatency * nh.SearchRPS
		h.LatencyMax = max(h.LatencyMax, nh.SearchLatency)
		h.Pending = max(h.Pending, nh.Pending)
		h.Overloaded += nh.Overloaded
		for k, v := range nh.Alerts {
			// The cluster CPU is an average: its level is its own, below.
			if k != "cpu" {
				h.Alerts[k] = worse(h.Alerts[k], v)
			}
		}
	}
	if searches > 0 {
		h.SearchLatency = latencySum / searches
	}
	if l := level(h.CPU, t.CPUWarning, t.CPUCritical); l != StatusOK {
		h.Alerts["cpu"] = l
	}
	return h, nil
}

// lastHour is the last hour of statistics of a cluster, its complete minutes: read again once a minute only, when a
// minute is complete, while every open Overview asks for the health every 10 seconds. The minute in progress is the
// latest reading's.
func (c *Collector) lastHour(cluster string) (*Result, error) {
	minute := c.now().Truncate(time.Minute)
	c.mu.Lock()
	cached, ok := c.hours[cluster]
	c.mu.Unlock()
	if ok && cached.minute.Equal(minute) {
		return cached.res, nil
	}
	res, err := c.Query(cluster, minute.Add(-time.Hour).Unix(), minute.Unix(), time.UTC)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.hours[cluster] = hourCache{minute: minute, res: res}
	c.mu.Unlock()
	return res, nil
}

type hourCache struct {
	minute time.Time
	res    *Result
}

// role is the Raft role of rn readings of /debug, leader of them as the leader: the one it had most.
func role(rn, leader float64) string {
	if leader*2 > rn {
		return "leader"
	}
	return "follower"
}

// searchLatency is the average latency of the searches and multi-searches of ops, weighted by their counts; latency
// holds the average of each operation. 0 without searches.
func searchLatency(ops, latency map[string]float64) float64 {
	n := ops[OpSearch] + ops[OpMultiSearch]
	if n == 0 {
		return 0
	}
	return (latency[OpSearch]*ops[OpSearch] + latency[OpMultiSearch]*ops[OpMultiSearch]) / n
}

// nodeMinute is a node in one minute of the last hour.
type nodeMinute struct {
	pending  float64
	searches float64
	latency  float64
}

func nodeHistory(res *Result, url string) []nodeMinute {
	var out []nodeMinute
	for _, p := range res.Points {
		n := p.Nodes[url]
		if n == nil || n.Ops == nil {
			continue
		}
		out = append(out, nodeMinute{pending: n.Pending, searches: n.Ops[OpSearch] + n.Ops[OpMultiSearch], latency: searchLatency(n.Ops, n.Latency)})
	}
	return out
}

func evaluateNode(url string, n nodeNow, hist []nodeMinute, t Thresholds) NodeHealth {
	nh := NodeHealth{URL: url, Status: StatusOK, Reasons: []string{}, Alerts: map[string]string{}, Reachable: n.reachable, Healthy: n.healthy, Role: n.role}
	raise := func(metric, status, reason string) {
		if status == StatusOK {
			return
		}
		nh.Status = worse(nh.Status, status)
		if metric != "" {
			nh.Alerts[metric] = worse(nh.Alerts[metric], status)
		}
		nh.Reasons = append(nh.Reasons, reason)
	}
	if !n.reachable {
		raise("", StatusCritical, "does not answer")
		return nh
	}
	if !n.healthy {
		raise("", StatusCritical, "/health is not ok: not ready, or lagging behind the leader")
	}

	nh.RPS, nh.SearchRPS, nh.WriteRPS, nh.SearchLatency = n.rps, n.searchRPS, n.writeRPS, n.searchLatency
	nh.Pending, nh.Overloaded = n.pending, n.overloaded
	if n.overloaded > 0 {
		raise("overloaded", StatusCritical, fmt.Sprintf("turns requests away: %.1f/s overloaded", n.overloaded))
	}

	if n.metrics {
		nh.metrics = true
		nh.CPU = n.cpu
		nh.MemoryUsed, nh.MemoryLimit = n.mem, n.memTotal
		if n.container != nil {
			cpu := n.container.CPU
			nh.ContainerCPU = &cpu
			if n.container.MemLimit > 0 {
				nh.MemoryUsed, nh.MemoryLimit, nh.MemoryOfContainer = n.container.Mem, n.container.MemLimit, true
			}
		}
		if nh.MemoryLimit > 0 {
			nh.Memory = nh.MemoryUsed / nh.MemoryLimit * 100
		}
		nh.DiskUsed, nh.DiskTotal = n.disk, n.diskTotal
		if n.diskTotal > 0 {
			nh.Disk = n.disk / n.diskTotal * 100
		}
		raise("cpu", level(nh.CPU, t.CPUWarning, t.CPUCritical), fmt.Sprintf("CPU of the machine at %.0f %%", nh.CPU))
		of := "of the machine"
		if nh.MemoryOfContainer {
			of = "of the container limit"
		}
		raise("memory", level(nh.Memory, t.MemoryWarning, t.MemoryCritical), fmt.Sprintf("memory at %.0f %% %s", nh.Memory, of))
		raise("disk", level(nh.Disk, t.DiskWarning, t.DiskCritical), fmt.Sprintf("data volume %.0f %% full", nh.Disk))
	}

	// Pending writes now and in each of the last minutes.
	if n.pending > 0 && len(hist) >= t.PendingMinutes {
		durable := true
		for _, m := range hist[len(hist)-t.PendingMinutes:] {
			durable = durable && m.pending > 0
		}
		if durable {
			raise("pending", StatusWarning, fmt.Sprintf("%.0f write batches pending for %d minutes or more", n.pending, t.PendingMinutes))
		}
	}

	if median := medianLatency(hist, t.LatencyMinSearches); median > 0 && n.searchLatency > t.LatencyFloorMS && n.searchLatency > t.LatencyFactor*median {
		raise("latency", StatusWarning, fmt.Sprintf("search latency %.0f ms, over %g× its median of the last hour (%.1f ms)", n.searchLatency, t.LatencyFactor, median))
	}
	return nh
}

func medianLatency(hist []nodeMinute, minSearches float64) float64 {
	var vals []float64
	for _, m := range hist {
		if m.searches >= minSearches {
			vals = append(vals, m.latency)
		}
	}
	if len(vals) == 0 {
		return 0
	}
	sort.Float64s(vals)
	if len(vals)%2 == 1 {
		return vals[len(vals)/2]
	}
	return (vals[len(vals)/2-1] + vals[len(vals)/2]) / 2
}

// nodeName is the host of a node URL, as the UI names it.
func nodeName(url string) string {
	if h := nodeHost(url); h != "" {
		return h
	}
	return url
}

// indexingOps are the operations that write documents.
var indexingOps = []string{OpImport, OpAdd, OpUpdate, OpUpdateByFilter, OpDeleteDoc, OpDelete, OpWrite}

// readRates sets the rates of n from a node's sample of secs seconds: its requests per operation, as counted for the
// statistics.
func (n *nodeNow) readRates(s *NodeSample, secs float64) {
	n.rps, n.searchRPS, n.writeRPS = 0, 0, 0
	for op, count := range s.Ops {
		if op == OpMonitoring {
			continue
		}
		n.rps += count / secs
		if slices.Contains(indexingOps, op) {
			n.writeRPS += count / secs
		}
	}
	n.searchRPS = (s.Ops[OpSearch] + s.Ops[OpMultiSearch]) / secs
	n.searchLatency = searchLatency(s.Ops, averages(s.Lat, s.Ops))
	n.pending, n.overloaded = s.Pending, s.Overloaded/secs
}
