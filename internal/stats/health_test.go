package stats

import (
	"context"
	"strings"
	"testing"
)

func searching(state int, cpu string) *fakeNode {
	return &fakeNode{key: "admin", cpu: cpu, state: state, rps: map[string]float64{
		"GET /collections/products/documents/search": 2, "POST /collections/products/documents/import": 1, "GET /health": 5,
	}, lat: map[string]float64{"GET /collections/products/documents/search": 10}}
}

func health(t *testing.T, c *Collector) *Health {
	t.Helper()
	h, err := c.Health("prod")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHealthOfAHealthyCluster(t *testing.T) {
	c, _ := newTestCollector(t, searching(1, "40"), searching(4, "20"), searching(4, "30"))
	if h := health(t, c); h.Status != StatusUnknown {
		t.Errorf("before any reading: %s", h.Status)
	}
	c.sample(context.Background())

	h := health(t, c)
	if h.Status != StatusOK || h.Up != 3 || h.Total != 3 || h.Leader != c.clusters[0].Nodes[0] || len(h.Reasons) != 0 {
		t.Fatalf("health %+v", h)
	}
	// Searches and imports, monitoring left out; the cluster sums them.
	if h.RPS != 9 || h.SearchRPS != 6 || h.WriteRPS != 3 || h.SearchLatency != 10 {
		t.Errorf("rates %v %v %v %v", h.RPS, h.SearchRPS, h.WriteRPS, h.SearchLatency)
	}
	if h.CPU != 30 || h.CPUMax != 40 || h.Busiest != c.clusters[0].Nodes[0] {
		t.Errorf("cpu %v, busiest %v %s", h.CPU, h.CPUMax, h.Busiest)
	}
	// typesense_memory_active_bytes 100 of system_memory_total_bytes 1000, on every node.
	if h.Memory != 10 || h.Disk != 10 || len(h.Alerts) != 0 {
		t.Errorf("memory %v, disk %v, alerts %v", h.Memory, h.Disk, h.Alerts)
	}
	if n := h.Nodes[1]; n.Status != StatusOK || n.Role != "follower" || n.SearchRPS != 2 || n.CPU != 20 {
		t.Errorf("node %+v", n)
	}
}

func TestHealthIsTheWorstNode(t *testing.T) {
	busy := searching(4, "90")
	c, _ := newTestCollector(t, searching(1, "40"), busy, searching(4, "75"))
	c.sample(context.Background())

	h := health(t, c)
	if h.Status != StatusCritical || h.Nodes[1].Status != StatusCritical || h.Nodes[2].Status != StatusWarning {
		t.Fatalf("status %s, nodes %s %s", h.Status, h.Nodes[1].Status, h.Nodes[2].Status)
	}
	if h.Nodes[1].Alerts["cpu"] != StatusCritical || !strings.Contains(h.Reasons[0], "CPU of the machine at 90 %") {
		t.Errorf("alerts %v, reasons %v", h.Nodes[1].Alerts, h.Reasons)
	}
	// The average, 68 %, is under the warning.
	if h.CPU > 70 || h.Alerts["cpu"] != "" {
		t.Errorf("cluster cpu %v, alerts %v", h.CPU, h.Alerts)
	}
}

func TestHealthOfADownNode(t *testing.T) {
	down := searching(4, "20")
	down.down = true
	c, _ := newTestCollector(t, searching(1, "20"), down, searching(4, "20"))
	c.sample(context.Background())

	h := health(t, c)
	if h.Status != StatusCritical || h.Up != 2 || h.Nodes[1].Reachable || h.Nodes[1].Reasons[0] != "does not answer" {
		t.Fatalf("health %+v", h)
	}
	// Two of three still make a quorum: the reason is the node, not the cluster.
	if len(h.Reasons) != 1 || !strings.Contains(h.Reasons[0], "does not answer") {
		t.Errorf("reasons %v", h.Reasons)
	}
}

func TestHealthWithoutQuorumOrLeader(t *testing.T) {
	a, b := searching(4, "20"), searching(4, "20")
	b.down = true
	follower := searching(4, "20")
	follower.down = true
	c, _ := newTestCollector(t, a, b, follower)
	c.sample(context.Background())

	h := health(t, c)
	if h.Status != StatusCritical || !strings.HasPrefix(h.Reasons[0], "quorum lost: 1 of 3 nodes answer, 2 needed") {
		t.Fatalf("reasons %v", h.Reasons)
	}
	if !strings.HasPrefix(h.Reasons[1], "no leader") {
		t.Errorf("reasons %v", h.Reasons)
	}
}

func TestHealthOfDurablePendingWrites(t *testing.T) {
	writing := searching(1, "20")
	writing.pending = 4
	c, now := newTestCollector(t, writing)
	ctx := context.Background()
	c.sample(ctx)
	if h := health(t, c); h.Status != StatusOK {
		t.Errorf("pending a moment: %s %v", h.Status, h.Reasons)
	}
	// Three minutes in a row.
	for i := 0; i < 18; i++ {
		*now = now.Add(statsInterval)
		c.sample(ctx)
	}
	h := health(t, c)
	if h.Status != StatusWarning || h.Alerts["pending"] != StatusWarning || h.Pending != 4 {
		t.Errorf("pending for minutes: %s %v %v", h.Status, h.Alerts, h.Reasons)
	}
}

func TestHealthOfOverloadedNode(t *testing.T) {
	n := searching(1, "20")
	n.overloaded = 2
	c, _ := newTestCollector(t, n)
	c.sample(context.Background())
	if h := health(t, c); h.Status != StatusCritical || h.Overloaded != 2 || h.Alerts["overloaded"] != StatusCritical {
		t.Errorf("overloaded: %s %v %v", h.Status, h.Overloaded, h.Alerts)
	}
}

func TestLatencyAgainstItsMedian(t *testing.T) {
	hist := []nodeMinute{{searches: 100, latency: 8}, {searches: 100, latency: 10}, {searches: 100, latency: 12}, {searches: 2, latency: 500}}
	n := nodeNow{reachable: true, healthy: true, searchRPS: 5}
	for latency, want := range map[float64]string{15: StatusOK, 25: StatusWarning} {
		n.searchLatency = latency
		if got := evaluateNode("http://ts:8108", n, hist, DefaultThresholds); got.Status != want {
			t.Errorf("%v ms: %s %v", latency, got.Status, got.Reasons)
		}
	}
	// Over twice the median, but under the floor: 1 ms becoming 3 ms is no alert.
	quick := []nodeMinute{{searches: 100, latency: 1}}
	n.searchLatency = 3
	if got := evaluateNode("http://ts:8108", n, quick, DefaultThresholds); got.Status != StatusOK {
		t.Errorf("under the floor: %v", got.Reasons)
	}
}

func TestHealthWaitsForEveryNodeBeforeTheQuorum(t *testing.T) {
	c, _ := newTestCollector(t, searching(4, "20"), searching(1, "20"), searching(4, "20"))
	// Only the first node read: right after Galley starts.
	c.sampleNode(context.Background(), c.clusters[0], c.clusters[0].Nodes[0], true)

	h := health(t, c)
	for _, r := range h.Reasons {
		if strings.Contains(r, "quorum") || strings.Contains(r, "leader") {
			t.Errorf("reason before every node is read: %s", r)
		}
	}
	if h.Nodes[1].Status != StatusUnknown {
		t.Errorf("node not read: %s", h.Nodes[1].Status)
	}
}

func TestHealthForgetsWhatItCanNoLongerRead(t *testing.T) {
	n := searching(1, "95")
	c, now := newTestCollector(t, n)
	ctx := context.Background()
	c.sample(ctx)
	if h := health(t, c); h.Alerts["cpu"] != StatusCritical {
		t.Fatalf("cpu alert: %v", h.Alerts)
	}
	// /metrics.json now fails; the next metrics tick is three samples later.
	n.mu.Lock()
	n.noMetrics = true
	n.mu.Unlock()
	for i := 0; i < metricsEvery; i++ {
		*now = now.Add(statsInterval)
		c.sample(ctx)
	}
	if h := health(t, c); h.Alerts["cpu"] != "" || h.Nodes[0].CPU != 0 {
		t.Errorf("stale cpu alert: %v, cpu %v", h.Alerts, h.Nodes[0].CPU)
	}
}
