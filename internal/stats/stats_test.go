package stats

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/config"
)

func TestClassify(t *testing.T) {
	cases := map[string][2]string{
		"GET /collections/products/documents/search":  {OpSearch, "products"},
		"POST /multi_search":                          {OpMultiSearch, ""},
		"POST /collections/products/documents/import": {OpImport, "products"},
		"POST /collections/products/documents":        {OpAdd, "products"},
		"PATCH /collections/products/documents":       {OpUpdateByFilter, "products"},
		"PATCH /collections/products/documents/42":    {OpUpdate, "products"},
		"DELETE /collections/products/documents/42":   {OpDeleteDoc, "products"},
		"DELETE /collections/products/documents":      {OpDelete, "products"},
		"GET /collections/products/documents/42":      {OpGet, "products"},
		"GET /collections/products/documents/export":  {OpExport, "products"},
		"GET /collections":                            {OpCollection, ""},
		"PATCH /collections/products":                 {OpCollection, "products"},
		"GET /aliases":                                {OpConfig, ""},
		"PUT /synonym_sets/brands":                    {OpConfig, ""},
		"GET /metrics.json":                           {OpMonitoring, ""},
		"GET /health":                                 {OpMonitoring, ""},
		"garbage":                                     {OpOther, ""},
	}
	for endpoint, want := range cases {
		op, col := classify(endpoint)
		if op != want[0] || col != want[1] {
			t.Errorf("%s: got %s %q, want %s %q", endpoint, op, col, want[0], want[1])
		}
	}
}

// fakeNode serves /stats.json and /metrics.json, or fails when down.
type fakeNode struct {
	mu    sync.Mutex
	rps   map[string]float64
	lat   map[string]float64
	cpu   string
	state int // Raft state of /debug: 1 leader, 4 follower
	// pending_write_batches and overloaded_requests_per_second of /stats.json.
	pending, overloaded float64
	noMetrics           bool // /metrics.json fails
	down                bool
	key                 string
	calls               int
}

func (f *fakeNode) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.down || r.Header.Get("X-TYPESENSE-API-KEY") != f.key {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	switch r.URL.Path {
	case "/stats.json":
		_ = json.NewEncoder(w).Encode(map[string]any{"requests_per_second": f.rps, "latency_ms": f.lat,
			"pending_write_batches": f.pending, "overloaded_requests_per_second": f.overloaded})
	case "/health":
		_, _ = w.Write([]byte(`{"ok":true}`))
	case "/debug":
		_ = json.NewEncoder(w).Encode(map[string]any{"state": f.state, "version": "30.2"})
	case "/metrics.json":
		if f.noMetrics {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"system_cpu_active_percentage": f.cpu, "typesense_memory_active_bytes": "100", "system_memory_total_bytes": "1000",
			"system_disk_used_bytes": "10", "system_disk_total_bytes": "100",
		})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newTestCollector(t *testing.T, nodes ...*fakeNode) (*Collector, *time.Time) {
	t.Helper()
	var urls []string
	for _, n := range nodes {
		srv := httptest.NewServer(n)
		t.Cleanup(srv.Close)
		urls = append(urls, srv.URL)
	}
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	clusters := []config.Cluster{{ID: "prod", URL: urls[0], APIKey: "admin", Nodes: urls}}
	c := NewCollector(store, clusters, 90, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Date(2026, 11, 22, 10, 0, 5, 0, time.UTC)
	c.now = func() time.Time { return now }
	return c, &now
}

func TestCollectorCountsAndAggregates(t *testing.T) {
	a := &fakeNode{key: "admin", cpu: "40", rps: map[string]float64{
		"GET /collections/products/documents/search": 2, "POST /collections/products/documents/import": 0.5, "GET /metrics.json": 0.1,
	}, lat: map[string]float64{"GET /collections/products/documents/search": 10}}
	b := &fakeNode{key: "admin", cpu: "20", rps: map[string]float64{
		"POST /multi_search": 1,
	}, lat: map[string]float64{"POST /multi_search": 40}}
	c, now := newTestCollector(t, a, b)
	ctx := context.Background()

	// Six samples ten seconds apart: one minute.
	for i := 0; i < 6; i++ {
		c.sample(ctx)
		*now = now.Add(statsInterval)
	}
	// The next minute flushes the first one to disk.
	c.sample(ctx)

	from := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC).Unix()
	res, err := c.Query("prod", from, from+24*3600, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if res.Step != 5*60 || len(res.Points) != 288 {
		t.Fatalf("step %d, %d points", res.Step, len(res.Points))
	}
	// 7 samples of 10 s: node a 2/s searches, node b 1/s multi-search.
	if got := res.Totals[OpSearch]; got != 7*10*2 {
		t.Errorf("searches: %v", got)
	}
	if got := res.Totals[OpMultiSearch]; got != 7*10*1 {
		t.Errorf("multi-searches: %v", got)
	}
	if got := res.Totals[OpImport]; got != 7*10*0.5 {
		t.Errorf("imports: %v", got)
	}
	if res.Latency[OpSearch] != 10 || res.Latency[OpMultiSearch] != 40 {
		t.Errorf("latency: %v", res.Latency)
	}
	if len(res.Collections) == 0 || res.Collections[0] != (CollectionCount{OpSearch, "products", 140}) {
		t.Errorf("collections: %+v", res.Collections)
	}
	if len(res.Nodes) != 2 {
		t.Fatalf("nodes: %v", res.Nodes)
	}
	p := res.Points[120] // 10:00
	if p.Ops[OpSearch] == 0 || p.Nodes[c.clusters[0].Nodes[0]].CPU != 40 || p.Nodes[c.clusters[0].Nodes[0]].Uptime != 1 {
		t.Errorf("point at 10:00: %+v %+v", p.Ops, p.Nodes)
	}

	// The minute in progress is part of the result too, and stored on shutdown.
	files, _ := filepath.Glob(filepath.Join(c.store.dir, "prod", "*.jsonl"))
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	c.flush(true)
	again, _ := c.Query("prod", from, from+24*3600, time.UTC)
	if again.Totals[OpSearch] != res.Totals[OpSearch] {
		t.Errorf("after flush: %v, before: %v", again.Totals[OpSearch], res.Totals[OpSearch])
	}
}

func TestCollectorNodeDown(t *testing.T) {
	a := &fakeNode{key: "admin", cpu: "10", rps: map[string]float64{"POST /multi_search": 1}}
	c, now := newTestCollector(t, a)
	ctx := context.Background()

	c.sample(ctx)
	a.down = true
	*now = now.Add(statsInterval)
	c.sample(ctx)
	*now = now.Add(statsInterval)
	c.sample(ctx)
	a.down = false
	// Back after a long pause: the gap is not filled with made-up requests.
	*now = now.Add(5 * time.Minute)
	c.sample(ctx)

	res, err := c.Query("prod", now.Add(-time.Hour).Unix(), now.Add(time.Minute).Unix(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Totals[OpMultiSearch]; got != 10+10 {
		t.Errorf("multi-searches: %v", got)
	}
	// The node was down on no metrics sample: the down samples only show as missing requests.
	if len(res.Nodes) != 1 {
		t.Errorf("nodes: %v", res.Nodes)
	}
}

func TestQueryAlignsDaysOnViewerTimezone(t *testing.T) {
	c, _ := newTestCollector(t, &fakeNode{key: "admin"})
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, paris)
	for i := 0; i < 3; i++ {
		b := newBucket(day.Add(time.Duration(i)*24*time.Hour + 30*time.Minute).Unix())
		b.Ops[OpSearch] = float64(i + 1)
		if err := c.store.append("prod", b); err != nil {
			t.Fatal(err)
		}
	}
	res, err := c.Query("prod", day.Unix(), day.AddDate(0, 0, 30).Unix(), paris)
	if err != nil {
		t.Fatal(err)
	}
	if res.Step != 3*3600 {
		// 30 days fit in 240 points of 3 hours.
		t.Fatalf("step %d", res.Step)
	}
	if res.Points[0].T != day.Unix() || res.Points[0].Ops[OpSearch] != 1 || res.Points[8].Ops[OpSearch] != 2 {
		t.Errorf("first points: %+v %+v", res.Points[0], res.Points[8])
	}
	if res.Since != time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("since: %v", time.Unix(res.Since, 0).UTC())
	}
}

func TestQueryDaysFollowDaylightSaving(t *testing.T) {
	c, _ := newTestCollector(t, &fakeNode{key: "admin"})
	paris, _ := time.LoadLocation("Europe/Paris")
	from := time.Date(2026, 9, 1, 0, 0, 0, 0, paris)
	res, err := c.Query("prod", from.Unix(), from.AddDate(0, 4, 0).Unix(), paris)
	if err != nil {
		t.Fatal(err)
	}
	if res.Step != 24*3600 || len(res.Points) != 122 {
		t.Fatalf("step %d, %d points", res.Step, len(res.Points))
	}
	for _, p := range res.Points {
		if l := time.Unix(p.T, 0).In(paris); l.Hour() != 0 || l.Minute() != 0 {
			t.Fatalf("point at %v, not midnight in Paris", l)
		}
	}
}

func TestPrune(t *testing.T) {
	c, now := newTestCollector(t, &fakeNode{key: "admin"})
	for _, d := range []int{0, 89, 90, 200} {
		if err := c.store.append("prod", newBucket(now.AddDate(0, 0, -d).Unix())); err != nil {
			t.Fatal(err)
		}
	}
	c.prune()
	files, _ := os.ReadDir(filepath.Join(c.store.dir, "prod"))
	if len(files) != 2 {
		var names []string
		for _, f := range files {
			names = append(names, f.Name())
		}
		t.Errorf("kept %v, want today and 89 days ago", names)
	}
}

func TestPickStep(t *testing.T) {
	for span, want := range map[int64]int64{3600: 60, 24 * 3600: 300, 7 * 24 * 3600: 3600, 90 * 24 * 3600: 6 * 3600, 400 * 24 * 3600: 24 * 3600} {
		if got := pickStep(span); got != want {
			t.Errorf("span %d: got %d, want %d", span, got, want)
		}
	}
}

func TestQueryLeavesOutNodesNoLongerConfigured(t *testing.T) {
	c, now := newTestCollector(t, &fakeNode{key: "admin"}, &fakeNode{key: "admin"})
	urls := c.clusters[0].Nodes
	b := newBucket(now.Unix())
	// The single node the cluster had before, then the configured ones in the reverse order.
	b.Nodes = map[string]*NodeSample{
		"http://typesense:8108": {N: 1, Up: 1, CPU: 5},
		urls[1]:                 {N: 1, Up: 1, CPU: 20},
		urls[0]:                 {N: 1, Up: 1, CPU: 40},
	}
	if err := c.store.append("prod", b); err != nil {
		t.Fatal(err)
	}

	res, err := c.Query("prod", now.Unix()-3600, now.Unix()+60, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Nodes, urls) {
		t.Errorf("nodes %v, expected the configured ones in their order %v", res.Nodes, urls)
	}
	for _, p := range res.Points {
		if _, ok := p.Nodes["http://typesense:8108"]; ok {
			t.Errorf("point %d has the removed node", p.T)
		}
	}
}

func TestQueryKeepsEachNodeApart(t *testing.T) {
	leader := &fakeNode{key: "admin", cpu: "40", state: 1, pending: 3, rps: map[string]float64{
		"GET /collections/products/documents/search": 2, "POST /collections/products/documents/import": 1,
	}, lat: map[string]float64{"GET /collections/products/documents/search": 10}}
	follower := &fakeNode{key: "admin", cpu: "20", state: 4, overloaded: 0.5, rps: map[string]float64{
		"GET /collections/products/documents/search": 1,
	}, lat: map[string]float64{"GET /collections/products/documents/search": 40}}
	c, now := newTestCollector(t, leader, follower)
	ctx := context.Background()
	start := now.Truncate(time.Minute).Unix()
	for i := 0; i < 6; i++ {
		c.sample(ctx)
		*now = now.Add(statsInterval)
	}

	res, err := c.Query("prod", start, start+60, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	urls := c.clusters[0].Nodes
	p := res.Points[0]
	a, b := p.Nodes[urls[0]], p.Nodes[urls[1]]
	if a == nil || b == nil {
		t.Fatalf("nodes %+v", p.Nodes)
	}
	// Six samples of ten seconds.
	if a.Ops[OpSearch] != 120 || a.Ops[OpImport] != 60 || b.Ops[OpSearch] != 60 || b.Ops[OpImport] != 0 {
		t.Errorf("ops %v %v", a.Ops, b.Ops)
	}
	if p.Ops[OpSearch] != 180 {
		t.Errorf("cluster searches %v", p.Ops[OpSearch])
	}
	if a.Latency[OpSearch] != 10 || b.Latency[OpSearch] != 40 || p.Latency[OpSearch] != 20 {
		t.Errorf("latency %v %v, cluster %v", a.Latency, b.Latency, p.Latency)
	}
	if a.Pending != 3 || b.Pending != 0 || a.Overloaded != 0 || b.Overloaded != 30 {
		t.Errorf("pending %v %v, overloaded %v %v", a.Pending, b.Pending, a.Overloaded, b.Overloaded)
	}
	if a.Role != "leader" || b.Role != "follower" {
		t.Errorf("roles %q %q", a.Role, b.Role)
	}
}

func TestAbsurdLatencyIsLeftOut(t *testing.T) {
	c, now := newTestCollector(t, &fakeNode{key: "admin", rps: map[string]float64{
		"GET /collections/products/documents/search": 1, "GET /health": 1,
	}, lat: map[string]float64{"GET /collections/products/documents/search": 10, "GET /health": 1.2e14}})
	start := now.Truncate(time.Minute).Unix()
	c.sample(context.Background())

	res, err := c.Query("prod", start, start+60, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if res.Totals[OpMonitoring] != 10 || res.Latency[OpMonitoring] != 0 || res.Latency[OpSearch] != 10 {
		t.Errorf("totals %v, latency %v", res.Totals, res.Latency)
	}
}
