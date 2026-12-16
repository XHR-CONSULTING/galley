package stats

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/config"
)

// A search proxy in front of a cluster serves Prometheus counters on /metrics,
// named as docs/search-proxy.md describes. Galley reads every replica at each sample and keeps what each
// counter grew by, so a minute holds the requests of that minute.
//
// Keys of ProxyBucket.C, the deltas of the minute summed over the replicas:
//
//	req|<endpoint>|<method>|<code>   requests answered
//	dur|<le>                         requests answered within le seconds (cumulative histogram)
//	ts|<operation>|<result>          calls to Typesense
//	tsdur|<operation>|<le>           calls to Typesense within le seconds (cumulative histogram)
//	nohits                           searches without hits
//	stale                            presets kept because Typesense could not refresh them
const (
	// DefaultProxyPrefix starts the proxy's metric names unless the cluster sets search_proxy_prefix.
	DefaultProxyPrefix = "search_proxy_"
	// A replica not seen for this long is forgotten: its next reading starts again from scratch.
	proxyForget = 5 * time.Minute
)

// ProxyBucket sums one minute of the search proxy of a cluster.
type ProxyBucket struct {
	C map[string]float64 `json:"c,omitempty"`
	// Up sums the replicas that answered at each sample, Samples counts the samples: Up/Samples replicas on average.
	Up      float64 `json:"up"`
	Samples float64 `json:"samples"`
}

func (p *ProxyBucket) merge(o *ProxyBucket) {
	addAll(&p.C, o.C)
	p.Up += o.Up
	p.Samples += o.Samples
}

// proxyKey maps a sample of the proxy to a key of ProxyBucket.C, or "" for the samples Galley does not keep.
func proxyKey(prefix, name string, labels map[string]string) string {
	name, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return ""
	}
	switch name {
	case "requests_total":
		return "req|" + labels["endpoint"] + "|" + labels["method"] + "|" + labels["code"]
	case "request_duration_seconds_bucket":
		return "dur|" + labels["le"]
	case "typesense_requests_total":
		return "ts|" + labels["operation"] + "|" + labels["result"]
	case "typesense_request_duration_seconds_bucket":
		return "tsdur|" + labels["operation"] + "|" + labels["le"]
	case "no_hits_total":
		return "nohits"
	case "stale_presets_total":
		return "stale"
	}
	return ""
}

// parseProxyMetrics reads the Prometheus text format and sums the samples Galley keeps by key.
func parseProxyMetrics(r io.Reader, prefix string) (map[string]float64, error) {
	out := map[string]float64{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || !strings.HasPrefix(line, prefix) {
			continue
		}
		name, labels, value, err := parseSample(line)
		if err != nil {
			return nil, err
		}
		if key := proxyKey(prefix, name, labels); key != "" && !math.IsNaN(value) {
			out[key] += value
		}
	}
	return out, sc.Err()
}

// parseSample reads `name{a="x",b="y"} value [timestamp]`.
func parseSample(line string) (name string, labels map[string]string, value float64, err error) {
	labels = map[string]string{}
	rest := line
	if i := strings.IndexAny(line, "{ "); i < 0 {
		return "", nil, 0, fmt.Errorf("metrics: no value in %q", line)
	} else {
		name, rest = line[:i], line[i:]
	}
	if strings.HasPrefix(rest, "{") {
		rest = rest[1:]
		for {
			rest = strings.TrimLeft(rest, " ,")
			if strings.HasPrefix(rest, "}") {
				rest = rest[1:]
				break
			}
			eq := strings.Index(rest, "=\"")
			if eq < 0 {
				return "", nil, 0, fmt.Errorf("metrics: bad labels in %q", line)
			}
			key := strings.TrimSpace(rest[:eq])
			rest = rest[eq+2:]
			var v strings.Builder
			closed := false
			for i := 0; i < len(rest); i++ {
				switch c := rest[i]; {
				case c == '\\' && i+1 < len(rest):
					i++
					if rest[i] == 'n' {
						v.WriteByte('\n')
					} else {
						v.WriteByte(rest[i])
					}
				case c == '"':
					rest, closed = rest[i+1:], true
				default:
					v.WriteByte(c)
				}
				if closed {
					break
				}
			}
			if !closed {
				return "", nil, 0, fmt.Errorf("metrics: unterminated label in %q", line)
			}
			labels[key] = v.String()
		}
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, 0, fmt.Errorf("metrics: no value in %q", line)
	}
	value, err = strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return "", nil, 0, fmt.Errorf("metrics: bad value in %q", line)
	}
	return name, labels, value, nil
}

func proxyPrefix(cl config.Cluster) string {
	if cl.SearchProxyPrefix != "" {
		return cl.SearchProxyPrefix
	}
	return DefaultProxyPrefix
}

// proxyTargets returns one /metrics URL per address the host of raw resolves to.
func proxyTargets(ctx context.Context, raw string) ([]string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	host, port := u.Hostname(), u.Port()
	if net.ParseIP(host) != nil {
		return []string{raw}, nil
	}
	addrs, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		return nil, err
	}
	sort.Strings(addrs)
	targets := make([]string, 0, len(addrs))
	for _, a := range addrs {
		t := *u
		t.Host = a
		if port != "" {
			t.Host = net.JoinHostPort(a, port)
		} else if strings.Contains(a, ":") {
			t.Host = "[" + a + "]"
		}
		targets = append(targets, t.String())
	}
	return targets, nil
}

// proxyState is the last reading of each replica, to turn counters into deltas.
type proxyState struct {
	values map[string]float64
	seen   time.Time
}

// sampleProxy reads every replica of the cluster's search proxy and adds what
// their counters grew by since the last sample to the bucket of the minute.
func (c *Collector) sampleProxy(ctx context.Context, cl config.Cluster) {
	targets, err := proxyTargets(ctx, cl.SearchProxy)
	readings := make([]map[string]float64, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			readings[i], _ = c.readProxy(ctx, t, proxyPrefix(cl))
		}()
	}
	wg.Wait()
	now := c.now()

	c.mu.Lock()
	defer c.mu.Unlock()
	down := err != nil
	up := 0
	delta := map[string]float64{}
	for i, values := range readings {
		if values == nil {
			continue
		}
		up++
		key := cl.ID + " " + targets[i]
		if prev, ok := c.proxy[key]; ok {
			for k, v := range values {
				d := v - prev.values[k]
				if d < 0 { // the replica restarted: its counters started again from zero
					d = v
				}
				delta[k] += d
			}
		}
		c.proxy[key] = proxyState{values: values, seen: now}
	}
	for key, s := range c.proxy {
		if strings.HasPrefix(key, cl.ID+" ") && now.Sub(s.seen) > proxyForget {
			delete(c.proxy, key)
		}
	}
	down = down || up == 0
	if down != c.down["proxy "+cl.ID] {
		if down {
			c.logger.Warn("statistics: search proxy unreachable", "cluster", cl.ID, "url", cl.SearchProxy, "error", err)
		} else {
			c.logger.Info("statistics: search proxy reachable", "cluster", cl.ID, "replicas", up)
		}
	}
	if down {
		c.down["proxy "+cl.ID] = true
	} else {
		delete(c.down, "proxy "+cl.ID)
	}

	dropZeros(delta)

	b := c.bucket(cl.ID, now)
	if b.Proxy == nil {
		b.Proxy = &ProxyBucket{}
	}
	b.Proxy.merge(&ProxyBucket{C: delta, Up: float64(up), Samples: 1})
}

// dropZeros removes the counters that did not grow, except the buckets of a
// histogram that has observations: the quantiles interpolate from the highest
// bucket below the rank, so it must stay even at zero.
func dropZeros(delta map[string]float64) {
	for k, v := range delta {
		if v != 0 {
			continue
		}
		if i := strings.LastIndex(k, "|"); i > 0 && (strings.HasPrefix(k, "dur|") || strings.HasPrefix(k, "tsdur|")) && delta[k[:i+1]+"+Inf"] > 0 {
			continue
		}
		delete(delta, k)
	}
}

func (c *Collector) readProxy(ctx context.Context, target, prefix string) (map[string]float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", target, resp.StatusCode)
	}
	return parseProxyMetrics(io.LimitReader(resp.Body, 4<<20), prefix)
}

// ProxyResult is the search proxy over a range, from the same buckets as the cluster statistics.
type ProxyResult struct {
	Points []ProxyPoint `json:"points"`
	// Requests and Typesense are the totals over the range, the largest first.
	Requests  []ProxyCount `json:"requests"`
	Typesense []ProxyCount `json:"typesense"`
	NoHits    float64      `json:"no_hits"`
	Stale     float64      `json:"stale"`
	// Quantiles over the whole range, in ms; null without requests.
	P50          *float64            `json:"p50"`
	P95          *float64            `json:"p95"`
	TypesenseP95 map[string]*float64 `json:"typesense_p95"`
}

type ProxyCount struct {
	// Endpoint, method and code of a request, or operation and result of a call to Typesense.
	Keys  []string `json:"keys"`
	Count float64  `json:"count"`
}

type ProxyPoint struct {
	T int64 `json:"t"`
	// Codes counts the requests by status class: 2xx, 3xx, 4xx, 5xx.
	Codes map[string]float64 `json:"codes"`
	// Typesense counts the calls to Typesense by result.
	Typesense    map[string]float64  `json:"typesense"`
	NoHits       float64             `json:"no_hits"`
	Stale        float64             `json:"stale"`
	P50          *float64            `json:"p50"`
	P95          *float64            `json:"p95"`
	TypesenseP95 map[string]*float64 `json:"typesense_p95"`
	// Replicas is the average number of replicas that answered, null when Galley did not read the proxy.
	Replicas *float64 `json:"replicas"`
}

func proxyPoint(t int64, p *ProxyBucket) ProxyPoint {
	pt := ProxyPoint{T: t, Codes: map[string]float64{}, Typesense: map[string]float64{}, TypesenseP95: map[string]*float64{}}
	if p == nil {
		return pt
	}
	if p.Samples > 0 {
		r := p.Up / p.Samples
		pt.Replicas = &r
	}
	for k, v := range p.C {
		parts := strings.Split(k, "|")
		switch parts[0] {
		case "req":
			if len(parts) == 4 && len(parts[3]) == 3 {
				pt.Codes[parts[3][:1]+"xx"] += v
			}
		case "ts":
			if len(parts) == 3 {
				pt.Typesense[parts[2]] += v
			}
		case "nohits":
			pt.NoHits += v
		case "stale":
			pt.Stale += v
		}
	}
	pt.P50 = quantile(0.5, histogram(p.C, "dur|"))
	pt.P95 = quantile(0.95, histogram(p.C, "dur|"))
	for _, op := range typesenseOps(p.C) {
		pt.TypesenseP95[op] = quantile(0.95, histogram(p.C, "tsdur|"+op+"|"))
	}
	return pt
}

func proxyResult(points []ProxyPoint, total *ProxyBucket) *ProxyResult {
	res := &ProxyResult{Points: points, TypesenseP95: map[string]*float64{}}
	for k, v := range total.C {
		parts := strings.Split(k, "|")
		switch parts[0] {
		case "req":
			res.Requests = append(res.Requests, ProxyCount{Keys: parts[1:], Count: v})
		case "ts":
			res.Typesense = append(res.Typesense, ProxyCount{Keys: parts[1:], Count: v})
		case "nohits":
			res.NoHits += v
		case "stale":
			res.Stale += v
		}
	}
	for _, list := range [][]ProxyCount{res.Requests, res.Typesense} {
		sort.Slice(list, func(i, j int) bool {
			if list[i].Count != list[j].Count {
				return list[i].Count > list[j].Count
			}
			return strings.Join(list[i].Keys, "|") < strings.Join(list[j].Keys, "|")
		})
	}
	res.P50 = quantile(0.5, histogram(total.C, "dur|"))
	res.P95 = quantile(0.95, histogram(total.C, "dur|"))
	for _, op := range typesenseOps(total.C) {
		res.TypesenseP95[op] = quantile(0.95, histogram(total.C, "tsdur|"+op+"|"))
	}
	return res
}

func typesenseOps(c map[string]float64) []string {
	seen := map[string]bool{}
	for k := range c {
		if rest, ok := strings.CutPrefix(k, "tsdur|"); ok {
			if op, _, ok := strings.Cut(rest, "|"); ok {
				seen[op] = true
			}
		}
	}
	ops := make([]string, 0, len(seen))
	for op := range seen {
		ops = append(ops, op)
	}
	sort.Strings(ops)
	return ops
}

type histBucket struct{ le, count float64 }

// histogram returns the cumulative buckets of the keys "<prefix><le>", by le.
func histogram(c map[string]float64, prefix string) []histBucket {
	var h []histBucket
	for k, v := range c {
		rest, ok := strings.CutPrefix(k, prefix)
		if !ok || strings.Contains(rest, "|") {
			continue
		}
		le, err := strconv.ParseFloat(rest, 64)
		if err != nil {
			continue
		}
		h = append(h, histBucket{le, v})
	}
	sort.Slice(h, func(i, j int) bool { return h[i].le < h[j].le })
	return h
}

// quantile estimates the q-quantile of a cumulative histogram in ms, as
// Prometheus's histogram_quantile does: linearly within the bucket it falls in.
// It returns nil without observations.
func quantile(q float64, h []histBucket) *float64 {
	if len(h) == 0 || !math.IsInf(h[len(h)-1].le, 1) || h[len(h)-1].count <= 0 {
		return nil
	}
	rank := q * h[len(h)-1].count
	lower, below := 0.0, 0.0
	for _, b := range h {
		if b.count >= rank {
			var v float64
			if math.IsInf(b.le, 1) {
				v = lower // beyond the last bound: the best estimate is that bound
			} else if b.count == below {
				v = b.le
			} else {
				v = lower + (b.le-lower)*(rank-below)/(b.count-below)
			}
			ms := v * 1000
			return &ms
		}
		lower, below = b.le, b.count
	}
	return nil
}
