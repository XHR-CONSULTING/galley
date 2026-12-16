package stats

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/config"
)

// fakeProxy serves the /metrics of a search proxy whose counters the test moves.
type fakeProxy struct {
	mu   sync.Mutex
	ok   float64 // GET /search/products 200
	bad  float64 // GET /search/products 502
	fast float64 // requests answered within 10 ms; the others take 30 ms
	down bool
}

func (f *fakeProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	n := f.ok + f.bad
	fmt.Fprintf(w, `# HELP search_proxy_requests_total Requests answered by the proxy.
# TYPE search_proxy_requests_total counter
search_proxy_requests_total{code="200",endpoint="products",method="GET"} %v
search_proxy_requests_total{code="502",endpoint="products",method="GET"} %v
search_proxy_request_duration_seconds_bucket{endpoint="products",le="0.005"} 0
search_proxy_request_duration_seconds_bucket{endpoint="products",le="0.01"} %v
search_proxy_request_duration_seconds_bucket{endpoint="products",le="0.05"} %v
search_proxy_request_duration_seconds_bucket{endpoint="products",le="+Inf"} %v
search_proxy_request_duration_seconds_sum{endpoint="products"} 1
search_proxy_request_duration_seconds_count{endpoint="products"} %v
search_proxy_typesense_requests_total{operation="search",result="ok"} %v
search_proxy_typesense_requests_total{operation="search",result="unreachable"} %v
search_proxy_typesense_request_duration_seconds_bucket{operation="search",le="0.01"} %v
search_proxy_typesense_request_duration_seconds_bucket{operation="search",le="+Inf"} %v
search_proxy_no_hits_total{endpoint="products"} 2
search_proxy_stale_presets_total 0
go_goroutines 12
`, f.ok, f.bad, f.fast, n, n, n, f.ok, f.bad, n, n)
}

func (f *fakeProxy) add(ok, bad, fast float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ok += ok
	f.bad += bad
	f.fast += fast
}

func newProxyCollector(t *testing.T, proxy *fakeProxy) (*Collector, *time.Time) {
	t.Helper()
	srv := httptest.NewServer(proxy)
	t.Cleanup(srv.Close)
	node := httptest.NewServer(&fakeNode{key: "admin", cpu: "1"})
	t.Cleanup(node.Close)
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	clusters := []config.Cluster{{ID: "prod", URL: node.URL, APIKey: "admin", SearchProxy: srv.URL + "/metrics"}}
	c := NewCollector(store, clusters, 90, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Date(2026, 11, 22, 10, 0, 5, 0, time.UTC)
	c.now = func() time.Time { return now }
	return c, &now
}

func queryDay(t *testing.T, c *Collector) *Result {
	t.Helper()
	from := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC).Unix()
	res, err := c.Query("prod", from, from+24*3600, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestProxyCountersBecomeRequestsPerMinute(t *testing.T) {
	proxy := &fakeProxy{ok: 1000, fast: 1000}
	c, now := newProxyCollector(t, proxy)
	ctx := context.Background()

	// The first reading is the starting point: what the proxy counted before Galley read it is not counted.
	c.sample(ctx)
	for i := 0; i < 5; i++ {
		*now = now.Add(statsInterval)
		proxy.add(8, 2, 5) // 10 requests: 5 within 10 ms, 5 within 50 ms
		c.sample(ctx)
	}
	*now = now.Add(time.Minute)
	c.sample(ctx) // flushes the minute

	res := queryDay(t, c)
	if res.Proxy == nil {
		t.Fatal("no proxy statistics")
	}
	got := map[string]float64{}
	for _, r := range res.Proxy.Requests {
		got[strings.Join(r.Keys, " ")] = r.Count
	}
	if got["products GET 200"] != 40 || got["products GET 502"] != 10 {
		t.Errorf("requests: %v", got)
	}
	ts := map[string]float64{}
	for _, r := range res.Proxy.Typesense {
		ts[strings.Join(r.Keys, " ")] = r.Count
	}
	if ts["search ok"] != 40 || ts["search unreachable"] != 10 {
		t.Errorf("typesense: %v", ts)
	}
	// No-hits did not move: nothing counted.
	if res.Proxy.NoHits != 0 {
		t.Errorf("no hits: %v", res.Proxy.NoHits)
	}
	// Half the requests within 10 ms: the median is 10 ms, the 95th percentile between 10 and 50 ms.
	if res.Proxy.P50 == nil || math.Abs(*res.Proxy.P50-10) > 0.01 {
		t.Errorf("p50: %v", res.Proxy.P50)
	}
	if res.Proxy.P95 == nil || math.Abs(*res.Proxy.P95-46) > 0.01 {
		t.Errorf("p95: %v", ptr(res.Proxy.P95))
	}

	var point *ProxyPoint
	for i, p := range res.Proxy.Points {
		if p.T == time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC).Unix() {
			point = &res.Proxy.Points[i]
		}
	}
	if point == nil || point.Codes["2xx"] != 40 || point.Codes["5xx"] != 10 || point.Typesense["unreachable"] != 10 {
		t.Fatalf("point: %+v", point)
	}
	if point.Replicas == nil || *point.Replicas != 1 {
		t.Errorf("replicas: %v", ptr(point.Replicas))
	}
}

func TestProxyRestartCountsFromZero(t *testing.T) {
	proxy := &fakeProxy{ok: 500}
	c, now := newProxyCollector(t, proxy)
	ctx := context.Background()
	c.sample(ctx)

	// The replica restarts: its counters start again from zero, then count 3 requests.
	proxy.mu.Lock()
	proxy.ok, proxy.fast = 3, 3
	proxy.mu.Unlock()
	*now = now.Add(statsInterval)
	c.sample(ctx)

	res := queryDay(t, c)
	if res.Proxy == nil || len(res.Proxy.Requests) != 1 || res.Proxy.Requests[0].Count != 3 {
		t.Fatalf("requests after a restart: %+v", res.Proxy)
	}
}

func TestProxyDownCountsNoReplica(t *testing.T) {
	proxy := &fakeProxy{down: true}
	c, _ := newProxyCollector(t, proxy)
	c.sample(context.Background())

	res := queryDay(t, c)
	if res.Proxy == nil {
		t.Fatal("a proxy that does not answer still shows, with no replica")
	}
	for _, p := range res.Proxy.Points {
		if p.Replicas != nil && *p.Replicas != 0 {
			t.Errorf("replicas: %v", *p.Replicas)
		}
	}
}

func TestNoProxyNoProxyStatistics(t *testing.T) {
	c, _ := newTestCollector(t, &fakeNode{key: "admin", cpu: "1"})
	c.sample(context.Background())
	if res := queryDay(t, c); res.Proxy != nil {
		t.Errorf("proxy statistics without a proxy: %+v", res.Proxy)
	}
}

func TestProxyMetricsPrefix(t *testing.T) {
	const metrics = `search_proxy_requests_total{code="200",endpoint="products",method="GET"} 5
edge_requests_total{code="200",endpoint="products",method="GET"} 7
edge_no_hits_total 2
edge_unknown_total 9
`
	for prefix, want := range map[string]map[string]float64{
		DefaultProxyPrefix: {"req|products|GET|200": 5},
		"edge_":            {"req|products|GET|200": 7, "nohits": 2},
	} {
		got, err := parseProxyMetrics(strings.NewReader(metrics), prefix)
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(got, want) {
			t.Errorf("prefix %q: got %v, want %v", prefix, got, want)
		}
	}
}

func TestParseSample(t *testing.T) {
	name, labels, value, err := parseSample(`search_proxy_requests_total{endpoint="a\"b",method="GET", code="200"} 12.5 1700000000`)
	if err != nil || name != "search_proxy_requests_total" || value != 12.5 || labels["endpoint"] != `a"b` || labels["code"] != "200" {
		t.Errorf("%s %v %v %v", name, labels, value, err)
	}
	if _, _, v, err := parseSample(`search_proxy_stale_presets_total 3`); err != nil || v != 3 {
		t.Errorf("without labels: %v %v", v, err)
	}
	for _, bad := range []string{`search_proxy_x{a="b} 1`, `search_proxy_x`, `search_proxy_x{a="b"} abc`} {
		if _, _, _, err := parseSample(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestQuantile(t *testing.T) {
	inf := math.Inf(1)
	h := []histBucket{{0.01, 0}, {0.05, 100}, {inf, 100}}
	if q := quantile(0.5, h); q == nil || math.Abs(*q-30) > 1e-9 {
		t.Errorf("median within 10-50 ms: %v", ptr(q))
	}
	if q := quantile(0.99, []histBucket{{0.1, 0}, {inf, 10}}); q == nil || *q != 100 {
		t.Errorf("beyond the last bound: %v", ptr(q))
	}
	if q := quantile(0.5, []histBucket{{0.1, 0}, {inf, 0}}); q != nil {
		t.Errorf("without observations: %v", *q)
	}
}

func ptr(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}
