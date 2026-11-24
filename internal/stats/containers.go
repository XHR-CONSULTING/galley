package stats

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/config"
)

// Typesense reports the CPU of the whole machine, shared with every other process or pod on it. The container of each
// node gives its own CPU, and the memory its limit is checked against (the working set, page cache left out).

// containerUsage is one reading of the container of a node.
type containerUsage struct {
	CPU      float64 // cores in use
	Mem      float64 // working set, in bytes
	MemLimit float64 // memory limit in bytes, 0 when there is none
}

type containerReader interface {
	read(ctx context.Context, node string) (containerUsage, error)
}

// errNoRate is the first reading of a Docker container: its CPU is a total since it started, a rate takes two readings.
var errNoRate = errors.New("first reading, no CPU rate yet")

// newContainerReader returns the reader a cluster is configured with, nil when it has none.
func newContainerReader(cl config.Cluster) (containerReader, error) {
	switch {
	case cl.KubernetesNamespace != "":
		return newKubernetesReader(cl.KubernetesNamespace, cl.KubernetesContainer)
	case cl.DockerSocket != "":
		return newDockerReader(cl.DockerSocket), nil
	}
	return nil, nil
}

// The host name of a node, without its port.
func nodeHost(node string) string {
	u, err := url.Parse(node)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func getJSON(ctx context.Context, client *http.Client, target string, header http.Header, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var body struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return fmt.Errorf("%s: HTTP %d %s", req.URL.Path, resp.StatusCode, body.Message)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// --- Kubernetes: the metrics API of metrics-server, what kubectl top reads.

const serviceAccountDir = "/var/run/secrets/kubernetes.io/serviceaccount"

type kubernetesReader struct {
	api       string
	namespace string
	container string
	tokenFile string
	client    *http.Client

	mu     sync.Mutex
	limits map[string]podLimit // pod -> its memory limit, read again every limitTTL
}

// A pod's limit only changes when it is recreated: its spec is read again every few minutes, not at each reading.
const limitTTL = 5 * time.Minute

type podLimit struct {
	memory float64
	read   time.Time
}

// newKubernetesReader reaches the API server of the cluster Galley runs in, with the token of its service account.
func newKubernetesReader(namespace, container string) (*kubernetesReader, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("kubernetes_namespace is set but Galley does not run in Kubernetes (no KUBERNETES_SERVICE_HOST)")
	}
	ca, err := os.ReadFile(serviceAccountDir + "/ca.crt")
	if err != nil {
		return nil, fmt.Errorf("service account: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("service account: no certificate in ca.crt")
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	return &kubernetesReader{
		api: "https://" + net.JoinHostPort(host, port), namespace: namespace, container: container,
		tokenFile: serviceAccountDir + "/token", client: client,
	}, nil
}

func (k *kubernetesReader) get(ctx context.Context, path string, out any) error {
	// Read each time: Kubernetes rotates the token of the service account.
	token, err := os.ReadFile(k.tokenFile)
	if err != nil {
		return fmt.Errorf("service account: %w", err)
	}
	return getJSON(ctx, k.client, k.api+path, http.Header{"Authorization": {"Bearer " + strings.TrimSpace(string(token))}}, out)
}

func (k *kubernetesReader) read(ctx context.Context, node string) (containerUsage, error) {
	// typesense-0.typesense-headless-svc.typesense.svc.cluster.local: the pod typesense-0.
	pod, _, _ := strings.Cut(nodeHost(node), ".")
	if pod == "" {
		return containerUsage{}, fmt.Errorf("no pod name in %s", node)
	}
	container := k.container
	if container == "" {
		container = "typesense"
	}
	base := "/namespaces/" + url.PathEscape(k.namespace) + "/pods/" + url.PathEscape(pod)

	var metrics struct {
		Containers []struct {
			Name  string            `json:"name"`
			Usage map[string]string `json:"usage"`
		} `json:"containers"`
	}
	if err := k.get(ctx, "/apis/metrics.k8s.io/v1beta1"+base, &metrics); err != nil {
		return containerUsage{}, err
	}
	var usage map[string]string
	for _, c := range metrics.Containers {
		if c.Name == container {
			usage = c.Usage
		}
	}
	if usage == nil {
		return containerUsage{}, fmt.Errorf("no container %q in the metrics of pod %s", container, pod)
	}
	var u containerUsage
	var err error
	if u.CPU, err = quantity(usage["cpu"]); err != nil {
		return containerUsage{}, fmt.Errorf("pod %s cpu: %w", pod, err)
	}
	if u.Mem, err = quantity(usage["memory"]); err != nil {
		return containerUsage{}, fmt.Errorf("pod %s memory: %w", pod, err)
	}
	if u.MemLimit, err = k.memoryLimit(ctx, base, pod, container); err != nil {
		return containerUsage{}, err
	}
	return u, nil
}

// memoryLimit is the memory limit of the container in the pod's spec, 0 without one.
func (k *kubernetesReader) memoryLimit(ctx context.Context, base, pod, container string) (float64, error) {
	k.mu.Lock()
	cached, ok := k.limits[pod]
	k.mu.Unlock()
	if ok && time.Since(cached.read) < limitTTL {
		return cached.memory, nil
	}
	var spec struct {
		Spec struct {
			Containers []struct {
				Name      string `json:"name"`
				Resources struct {
					Limits map[string]string `json:"limits"`
				} `json:"resources"`
			} `json:"containers"`
		} `json:"spec"`
	}
	if err := k.get(ctx, "/api/v1"+base, &spec); err != nil {
		return 0, err
	}
	limit := 0.0
	for _, c := range spec.Spec.Containers {
		if c.Name == container && c.Resources.Limits["memory"] != "" {
			v, err := quantity(c.Resources.Limits["memory"])
			if err != nil {
				return 0, fmt.Errorf("pod %s memory limit: %w", pod, err)
			}
			limit = v
		}
	}
	k.mu.Lock()
	if k.limits == nil {
		k.limits = map[string]podLimit{}
	}
	k.limits[pod] = podLimit{memory: limit, read: time.Now()}
	k.mu.Unlock()
	return limit, nil
}

// quantity reads a Kubernetes quantity such as 250m, 1472Mi or 2Gi.
func quantity(s string) (float64, error) {
	suffixes := []struct {
		suffix string
		factor float64
	}{
		{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40}, {"Pi", 1 << 50}, {"Ei", 1 << 60},
		{"n", 1e-9}, {"u", 1e-6}, {"m", 1e-3}, {"k", 1e3}, {"M", 1e6}, {"G", 1e9}, {"T", 1e12}, {"P", 1e15}, {"E", 1e18},
	}
	for _, x := range suffixes {
		if v, ok := strings.CutSuffix(s, x.suffix); ok {
			n, err := strconv.ParseFloat(v, 64)
			return n * x.factor, err
		}
	}
	return strconv.ParseFloat(s, 64)
}

// --- Docker: the Engine API on its socket, for a local cluster run with Compose.

type dockerReader struct {
	client  *http.Client
	resolve func(ctx context.Context, host string) ([]string, error)

	mu         sync.Mutex
	prev       map[string]cpuReading    // container id -> previous reading
	containers map[string]nodeContainer // node host -> its container, found again when it stops answering
}

type nodeContainer struct {
	id       string
	memLimit float64 // 0: no limit
	found    time.Time
}

type cpuReading struct {
	usage float64 // nanoseconds of CPU since the container started
	at    time.Time
}

func newDockerReader(socket string) *dockerReader {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}}
	return &dockerReader{
		client:     &http.Client{Timeout: 5 * time.Second, Transport: transport},
		resolve:    net.DefaultResolver.LookupHost,
		prev:       map[string]cpuReading{},
		containers: map[string]nodeContainer{},
	}
}

func (d *dockerReader) get(ctx context.Context, path string, out any) error {
	return getJSON(ctx, d.client, "http://docker"+path, nil, out)
}

func (d *dockerReader) read(ctx context.Context, node string) (containerUsage, error) {
	host := nodeHost(node)
	d.mu.Lock()
	c, ok := d.containers[host]
	d.mu.Unlock()
	// Looked for again now and then too: its limit can change in place (docker update).
	if !ok || time.Since(c.found) > limitTTL {
		var err error
		if c, err = d.find(ctx, host); err != nil {
			return containerUsage{}, err
		}
		d.mu.Lock()
		d.containers[host] = c
		d.mu.Unlock()
	}
	u, err := d.usage(ctx, c)
	if err != nil && !errors.Is(err, errNoRate) {
		// Stopped or recreated, maybe: look for it again next time.
		d.mu.Lock()
		delete(d.containers, host)
		delete(d.prev, c.id)
		d.mu.Unlock()
	}
	return u, err
}

// find returns the container of a node: the one holding the address its host name resolves to.
func (d *dockerReader) find(ctx context.Context, host string) (nodeContainer, error) {
	addrs, err := d.resolve(ctx, host)
	if err != nil {
		return nodeContainer{}, err
	}
	var containers []struct {
		ID              string `json:"Id"`
		NetworkSettings struct {
			Networks map[string]struct {
				IPAddress string `json:"IPAddress"`
			} `json:"Networks"`
		} `json:"NetworkSettings"`
	}
	if err := d.get(ctx, "/containers/json", &containers); err != nil {
		return nodeContainer{}, err
	}
	for _, c := range containers {
		for _, n := range c.NetworkSettings.Networks {
			if n.IPAddress != "" && slices.Contains(addrs, n.IPAddress) {
				var inspect struct {
					HostConfig struct {
						Memory float64 `json:"Memory"` // 0: no limit
					} `json:"HostConfig"`
				}
				if err := d.get(ctx, "/containers/"+c.ID+"/json", &inspect); err != nil {
					return nodeContainer{}, err
				}
				return nodeContainer{id: c.ID, memLimit: inspect.HostConfig.Memory, found: time.Now()}, nil
			}
		}
	}
	return nodeContainer{}, fmt.Errorf("no container has the address of %s (%v)", host, addrs)
}

// usage reads the CPU and memory of a container.
func (d *dockerReader) usage(ctx context.Context, c nodeContainer) (containerUsage, error) {
	var stats struct {
		Read     time.Time `json:"read"`
		CPUStats struct {
			CPUUsage struct {
				TotalUsage float64 `json:"total_usage"`
			} `json:"cpu_usage"`
		} `json:"cpu_stats"`
		MemoryStats struct {
			Usage float64            `json:"usage"`
			Stats map[string]float64 `json:"stats"`
		} `json:"memory_stats"`
	}
	if err := d.get(ctx, "/containers/"+c.id+"/stats?stream=false&one-shot=true", &stats); err != nil {
		return containerUsage{}, err
	}
	// A stopped container still answers, with no reading time.
	if stats.Read.IsZero() {
		return containerUsage{}, fmt.Errorf("container %.12s is not running", c.id)
	}
	// The working set, as Kubernetes counts it: the page cache the kernel can drop is left out (cgroup v2, then v1).
	inactive := stats.MemoryStats.Stats["inactive_file"]
	if v, ok := stats.MemoryStats.Stats["total_inactive_file"]; ok {
		inactive = v
	}
	u := containerUsage{Mem: max(stats.MemoryStats.Usage-inactive, 0), MemLimit: c.memLimit}

	now := cpuReading{usage: stats.CPUStats.CPUUsage.TotalUsage, at: stats.Read}
	d.mu.Lock()
	prev, ok := d.prev[c.id]
	d.prev[c.id] = now
	d.mu.Unlock()
	elapsed := now.at.Sub(prev.at)
	if !ok || elapsed <= 0 || now.usage < prev.usage {
		return containerUsage{}, errNoRate
	}
	u.CPU = (now.usage - prev.usage) / float64(elapsed.Nanoseconds())
	return u, nil
}
