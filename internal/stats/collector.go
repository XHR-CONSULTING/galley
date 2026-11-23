package stats

import (
	"context"
	"encoding/json"
	"fmt"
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
	ticks   int
}

func NewCollector(store *Store, clusters []config.Cluster, retentionDays int, logger *slog.Logger) *Collector {
	return &Collector{
		store: store, clusters: clusters, retention: retentionDays, logger: logger, now: time.Now,
		client:  &http.Client{Timeout: 5 * time.Second},
		current: map[string]map[int64]*Bucket{}, last: map[string]time.Time{}, down: map[string]bool{},
		proxy: map[string]proxyState{},
	}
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
	RequestsPerSecond map[string]float64 `json:"requests_per_second"`
	LatencyMS         map[string]float64 `json:"latency_ms"`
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
	if sample != nil {
		b.merge(&Bucket{Nodes: map[string]*NodeSample{node: sample}})
	}
	if err != nil {
		return
	}

	dt := statsInterval
	if prev, ok := c.last[node]; ok {
		dt = min(now.Sub(prev), maxGap)
	}
	c.last[node] = now
	secs := dt.Seconds()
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
		b.Lat[op] += st.LatencyMS[endpoint] * n
	}
}

func (c *Collector) get(ctx context.Context, cl config.Cluster, node, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(node, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-TYPESENSE-API-KEY", cl.APIKey)
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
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
