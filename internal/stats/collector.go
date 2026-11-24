package stats

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/config"
)

const (
	// Typesense averages /stats.json over ten seconds: reading it as often counts every request once.
	statsInterval = 10 * time.Second
	// /metrics.json measures the CPU over a short window and takes ~100 ms: every 30 seconds is enough.
	metricsEvery = 3
	// After a pause longer than this (Galley stopped, node down), the gap is not filled in.
	maxGap = 30 * time.Second
	// Typesense sometimes reports an absurd latency (seen: 10^14 ms on a monitoring endpoint), which would swamp every
	// average it enters: a latency past this is left out, its requests still counted.
	maxLatencyMS = 10 * 60 * 1000
)

// Collector reads every node of every cluster with the cluster's admin key and
// writes one bucket per minute to the store.
type Collector struct {
	store     *Store
	clusters  []config.Cluster
	retention int
	client    *http.Client
	logger    *slog.Logger
	now       func() time.Time

	mu      sync.Mutex
	current map[string]map[int64]*Bucket // cluster id -> minute -> bucket not written yet
	last    map[string]time.Time         // node URL -> time of its last /stats.json
	down    map[string]bool              // node URL -> unreachable at the last sample, to log changes only
	proxy   map[string]proxyState        // "<cluster> <target>" -> last reading of a search proxy replica
	// containers reads the container of each node, per cluster id; a cluster without a container source has none.
	containers     map[string]containerReader
	containerFails map[string]bool      // node URL -> its container could not be read at the last reading
	latest         map[string]*nodeNow  // node URL -> its latest reading, for Health
	hours          map[string]hourCache // cluster id -> its last hour, for Health
	ticks          int
}

func NewCollector(store *Store, clusters []config.Cluster, retentionDays int, logger *slog.Logger) *Collector {
	c := &Collector{
		store: store, clusters: clusters, retention: retentionDays, logger: logger, now: time.Now,
		client:  &http.Client{Timeout: 5 * time.Second},
		current: map[string]map[int64]*Bucket{}, last: map[string]time.Time{}, down: map[string]bool{},
		proxy: map[string]proxyState{}, containers: map[string]containerReader{}, containerFails: map[string]bool{},
		latest: map[string]*nodeNow{}, hours: map[string]hourCache{},
	}
	for _, cl := range clusters {
		r, err := newContainerReader(cl)
		if err != nil {
			// The statistics work without it: the charts show the CPU of the machine instead.
			logger.Error("statistics: cannot read the containers of the nodes", "cluster", cl.ID, "error", err)
			continue
		}
		if r != nil {
			c.containers[cl.ID] = r
		}
	}
	return c
}

// Run samples until ctx ends, then writes the bucket in progress.
func (c *Collector) Run(ctx context.Context) {
	c.prune()
	tick := time.NewTicker(statsInterval)
	defer tick.Stop()
	prune := time.NewTicker(time.Hour)
	defer prune.Stop()
	c.sample(ctx)
	for {
		select {
		case <-ctx.Done():
			c.flush(true)
			return
		case <-prune.C:
			c.prune()
		case <-tick.C:
			c.sample(ctx)
		}
	}
}

func (c *Collector) prune() {
	for _, cl := range c.clusters {
		if err := c.store.prune(cl.ID, c.retention, c.now()); err != nil {
			c.logger.Warn("statistics: prune failed", "cluster", cl.ID, "error", err)
		}
	}
}

// sample reads every node once and adds the result to the bucket of the current minute.
func (c *Collector) sample(ctx context.Context) {
	c.flush(false)
	c.mu.Lock()
	withMetrics := c.ticks%metricsEvery == 0
	c.ticks++
	c.mu.Unlock()

	var wg sync.WaitGroup
	for _, cl := range c.clusters {
		if cl.SearchProxy != "" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c.sampleProxy(ctx, cl)
			}()
		}
		for _, node := range cl.NodeURLs() {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c.sampleNode(ctx, cl, node, withMetrics)
			}()
		}
	}
	wg.Wait()
}

type statsJSON struct {
	RequestsPerSecond  map[string]float64 `json:"requests_per_second"`
	LatencyMS          map[string]float64 `json:"latency_ms"`
	PendingWrites      float64            `json:"pending_write_batches"`
	OverloadedRequests float64            `json:"overloaded_requests_per_second"`
}

func (c *Collector) sampleNode(ctx context.Context, cl config.Cluster, node string, withMetrics bool) {
	var st statsJSON
	err := c.get(ctx, cl, node, "/stats.json", &st)
	now := c.now()

	var sample *NodeSample
	if withMetrics && err == nil {
		var m map[string]string
		if merr := c.get(ctx, cl, node, "/metrics.json", &m); merr == nil {
			sample = &NodeSample{N: 1, Up: 1,
				CPU: num(m["system_cpu_active_percentage"]), Mem: num(m["typesense_memory_active_bytes"]), MemTotal: num(m["system_memory_total_bytes"]),
				Disk: num(m["system_disk_used_bytes"]), DiskTotal: num(m["system_disk_total_bytes"])}
		}
	}
	if withMetrics && sample == nil {
		sample = &NodeSample{N: 1}
	}
	if withMetrics {
		c.sampleContainer(ctx, cl, node, sample)
		// The Raft role: 1 leader, 4 follower.
		var debug struct {
			State int `json:"state"`
		}
		if err == nil && c.get(ctx, cl, node, "/debug", &debug) == nil {
			sample.RN = 1
			if debug.State == 1 {
				sample.Leader = 1
			}
		}
	}

	// /health tells a node that answers but is not ready, or lags behind the leader.
	var health struct {
		OK bool `json:"ok"`
	}
	healthy := err == nil && c.get(ctx, cl, node, "/health", &health) == nil && health.OK

	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if !c.down[node] {
			c.logger.Warn("statistics: node unreachable", "cluster", cl.ID, "node", node, "error", err)
		}
		c.down[node] = true
		delete(c.last, node)
	} else if c.down[node] {
		c.logger.Info("statistics: node reachable again", "cluster", cl.ID, "node", node)
		delete(c.down, node)
	}

	b := c.bucket(cl.ID, now)
	if err != nil {
		c.keepLatest(node, false, false, 0, nil)
		if sample != nil {
			b.merge(&Bucket{Nodes: map[string]*NodeSample{node: sample}})
		}
		return
	}
	if sample == nil {
		sample = &NodeSample{}
	}

	dt := statsInterval
	if prev, ok := c.last[node]; ok {
		dt = min(now.Sub(prev), maxGap)
	}
	c.last[node] = now
	secs := dt.Seconds()
	sample.Ops, sample.Lat = map[string]float64{}, map[string]float64{}
	sample.Pending = st.PendingWrites
	sample.Overloaded = st.OverloadedRequests * secs
	for endpoint, rps := range st.RequestsPerSecond {
		n := rps * secs
		if n <= 0 {
			continue
		}
		op, col := classify(endpoint)
		b.Ops[op] += n
		if col != "" {
			b.Cols[op+"|"+col] += n
		}
		sample.Ops[op] += n
		if l := st.LatencyMS[endpoint]; l >= 0 && l <= maxLatencyMS {
			b.Lat[op] += l * n
			sample.Lat[op] += l * n
		}
	}
	b.merge(&Bucket{Nodes: map[string]*NodeSample{node: sample}})
	c.keepLatest(node, true, healthy, secs, sample)
}

// keepLatest updates the latest reading of a node from its sample of secs seconds; the caller holds mu. The resources
// and the role, read every third sample, stay from the previous reading in between.
func (c *Collector) keepLatest(node string, reachable, healthy bool, secs float64, sample *NodeSample) {
	n := c.latest[node]
	if n == nil {
		n = &nodeNow{}
		c.latest[node] = n
	}
	n.reachable, n.healthy = reachable, healthy
	if !reachable {
		n.role = ""
		return
	}
	n.readRates(sample, secs)
	if sample.N == 0 {
		return
	}
	// A reading that failed forgets the previous one: Health must not alert on figures it can no longer read.
	n.metrics, n.container, n.role = sample.Up > 0, nil, ""
	if n.metrics {
		n.cpu, n.mem, n.memTotal, n.disk, n.diskTotal = sample.CPU, sample.Mem, sample.MemTotal, sample.Disk, sample.DiskTotal
	}
	if sample.CN > 0 {
		n.container = &containerUsage{CPU: sample.CCPU, Mem: sample.CMem, MemLimit: sample.CMemLimit}
	}
	if sample.RN > 0 {
		n.role = role(sample.RN, sample.Leader)
	}
}

// sampleContainer adds the reading of the node's container to sample, when the cluster has a container source.
func (c *Collector) sampleContainer(ctx context.Context, cl config.Cluster, node string, sample *NodeSample) {
	// Filled once by NewCollector: no lock.
	r := c.containers[cl.ID]
	if r == nil {
		return
	}
	u, err := r.read(ctx, node)

	c.mu.Lock()
	defer c.mu.Unlock()
	if errors.Is(err, errNoRate) {
		return
	}
	if err != nil {
		if !c.containerFails[node] {
			c.logger.Warn("statistics: cannot read the container of a node", "cluster", cl.ID, "node", node, "error", err)
		}
		c.containerFails[node] = true
		return
	}
	if c.containerFails[node] {
		c.logger.Info("statistics: container of a node read again", "cluster", cl.ID, "node", node)
		delete(c.containerFails, node)
	}
	sample.CN, sample.CCPU, sample.CMem, sample.CMemLimit = 1, u.CPU, u.Mem, u.MemLimit
}

func (c *Collector) get(ctx context.Context, cl config.Cluster, node, path string, out any) error {
	return getJSON(ctx, c.client, strings.TrimRight(node, "/")+path, http.Header{"X-Typesense-Api-Key": {cl.APIKey}}, out)
}

// nodeURLs returns the configured nodes of a cluster.
func (c *Collector) nodeURLs(cluster string) []string {
	for _, cl := range c.clusters {
		if cl.ID == cluster {
			return cl.NodeURLs()
		}
	}
	return nil
}

// bucket returns the bucket of the minute of now; the caller holds mu. A sample
// that straddles a minute keeps both buckets until flush writes the older one.
func (c *Collector) bucket(cluster string, now time.Time) *Bucket {
	t := now.Truncate(time.Minute).Unix()
	if c.current[cluster] == nil {
		c.current[cluster] = map[int64]*Bucket{}
	}
	b := c.current[cluster][t]
	if b == nil {
		b = newBucket(t)
		c.current[cluster][t] = b
	}
	return b
}

// flush writes the buckets of past minutes, or all of them when force is set.
func (c *Collector) flush(force bool) {
	minute := c.now().Truncate(time.Minute).Unix()
	done := map[string][]*Bucket{}
	c.mu.Lock()
	for id, byMinute := range c.current {
		for t, b := range byMinute {
			if force || t < minute {
				done[id] = append(done[id], b)
				delete(byMinute, t)
			}
		}
	}
	c.mu.Unlock()
	for id, bs := range done {
		for _, b := range bs {
			if err := c.store.append(id, b); err != nil {
				c.logger.Error("statistics: write failed", "cluster", id, "error", err)
			}
		}
	}
}

// each calls fn with every bucket of [from, to): the stored ones, then those not written yet.
func (c *Collector) each(cluster string, from, to int64, fn func(*Bucket)) error {
	if err := c.store.each(cluster, from, to, fn); err != nil {
		return err
	}
	var pending []*Bucket
	c.mu.Lock()
	for t, b := range c.current[cluster] {
		if t >= from && t < to {
			cp := &Bucket{T: t}
			cp.merge(b)
			pending = append(pending, cp)
		}
	}
	c.mu.Unlock()
	for _, b := range pending {
		fn(b)
	}
	return nil
}

func num(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}
