package stats

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestQuantity(t *testing.T) {
	for s, want := range map[string]float64{
		"4m": 0.004, "1": 1, "1.5": 1.5, "250000n": 0.00025, "1472Mi": 1472 << 20, "2Gi": 2 << 30, "1507328Ki": 1507328 << 10,
		"8G": 8e9, "1e3": 1000,
	} {
		if got, err := quantity(s); err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", s, got, err, want)
		}
	}
	if _, err := quantity("lots"); err == nil {
		t.Error("lots: no error")
	}
}

func TestKubernetesReaderReadsTheContainerOfTheNodePod(t *testing.T) {
	var paths []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sa-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/apis/metrics.k8s.io/v1beta1/namespaces/typesense/pods/typesense-1":
			_, _ = w.Write([]byte(`{"containers":[{"name":"metrics-exporter","usage":{"cpu":"2m","memory":"4Mi"}},
				{"name":"typesense","usage":{"cpu":"350m","memory":"1472Mi"}}]}`))
		case "/api/v1/namespaces/typesense/pods/typesense-1":
			_, _ = w.Write([]byte(`{"spec":{"containers":[{"name":"typesense","resources":{"limits":{"memory":"8Gi"}}},
				{"name":"metrics-exporter","resources":{"limits":{"memory":"64Mi"}}}]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"pods not found"}`))
		}
	}))
	t.Cleanup(srv.Close)
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("sa-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	k := &kubernetesReader{api: srv.URL, namespace: "typesense", tokenFile: token, client: srv.Client()}

	u, err := k.read(context.Background(), "http://typesense-1.typesense-headless-svc.typesense.svc.cluster.local:8108")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(u.CPU-0.35) > 1e-9 || u.Mem != 1472<<20 || u.MemLimit != 8<<30 {
		t.Errorf("usage %+v", u)
	}
	if len(paths) != 2 {
		t.Errorf("paths %v", paths)
	}

	if _, err := k.read(context.Background(), "http://typesense-9.typesense-headless-svc:8108"); err == nil || !strings.Contains(err.Error(), "pods not found") {
		t.Errorf("unknown pod: %v", err)
	}
	k.container = "other"
	if _, err := k.read(context.Background(), "http://typesense-1.typesense-headless-svc:8108"); err == nil || !strings.Contains(err.Error(), `no container "other"`) {
		t.Errorf("unknown container: %v", err)
	}
}

// fakeDocker serves the Engine API of two containers, the CPU of the node one growing by half a core per reading.
type fakeDocker struct {
	mu    sync.Mutex
	reads int
}

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.URL.Path {
	case "/containers/json":
		_, _ = w.Write([]byte(`[{"Id":"other","NetworkSettings":{"Networks":{"dev":{"IPAddress":"172.18.0.2"}}}},
			{"Id":"node1","NetworkSettings":{"Networks":{"dev":{"IPAddress":"172.18.0.5"}}}}]`))
	case "/containers/node1/stats":
		if r.URL.Query().Get("one-shot") != "true" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		at := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC).Add(time.Duration(f.reads) * 30 * time.Second)
		usage := float64(f.reads) * 15e9 // 15 s of CPU every 30 s
		f.reads++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"read":         at,
			"cpu_stats":    map[string]any{"cpu_usage": map[string]any{"total_usage": usage}},
			"memory_stats": map[string]any{"usage": 900, "stats": map[string]any{"inactive_file": 100}},
		})
	case "/containers/node1/json":
		_, _ = w.Write([]byte(`{"HostConfig":{"Memory":2048}}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestDockerReaderFindsTheContainerByAddress(t *testing.T) {
	// Short: a Unix socket path has a length limit.
	dir, err := os.MkdirTemp("", "dk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(&fakeDocker{})
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)

	d := newDockerReader(socket)
	d.resolve = func(_ context.Context, host string) ([]string, error) {
		if host != "typesense-1" {
			return nil, errors.New("no such host")
		}
		return []string{"172.18.0.5"}, nil
	}
	ctx := context.Background()

	if _, err := d.read(ctx, "http://typesense-1:8108"); !errors.Is(err, errNoRate) {
		t.Fatalf("first reading: %v", err)
	}
	u, err := d.read(ctx, "http://typesense-1:8108")
	if err != nil {
		t.Fatal(err)
	}
	// Working set: usage less the inactive page cache.
	if u != (containerUsage{CPU: 0.5, Mem: 800, MemLimit: 2048}) {
		t.Errorf("usage %+v", u)
	}
	if _, err := d.read(ctx, "http://typesense-2:8108"); err == nil {
		t.Error("unknown host: no error")
	}
}

type fakeContainers struct{ usage containerUsage }

func (f fakeContainers) read(context.Context, string) (containerUsage, error) { return f.usage, nil }

func TestCollectorKeepsTheContainersOfTheNodes(t *testing.T) {
	c, now := newTestCollector(t, &fakeNode{key: "admin", cpu: "40"})
	c.containers["prod"] = fakeContainers{containerUsage{CPU: 0.25, Mem: 300, MemLimit: 1000}}
	ctx := context.Background()
	for i := 0; i < 6; i++ {
		c.sample(ctx)
		*now = now.Add(statsInterval)
	}

	res, err := c.Query("prod", now.Unix()-3600, now.Unix()+60, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	node := c.clusters[0].Nodes[0]
	var got *ContainerPoint
	for _, p := range res.Points {
		if n := p.Nodes[node]; n != nil && n.Container != nil {
			got = n.Container
		}
	}
	if got == nil || *got != (ContainerPoint{CPU: 0.25, Mem: 300, MemLimit: 1000}) {
		t.Errorf("container %+v", got)
	}
}
