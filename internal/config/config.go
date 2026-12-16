package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"time"
)

type Cluster struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	APIKey   string `json:"api_key"`
	Env      string `json:"env"`
	ReadOnly bool   `json:"read_only"`
	// Nodes are the URLs of each node of a multi-node cluster, for the per-node
	// view and the statistics. Empty means the cluster has one node: URL.
	Nodes []string `json:"nodes"`
	// SearchProxy is the Prometheus /metrics URL of the search proxy in front of
	// the cluster, if any. Every address its host resolves to is read, so a
	// headless service reaches each replica.
	SearchProxy string `json:"search_proxy"`
	// SearchProxyPrefix is the prefix of the proxy's metric names, search_proxy_ when empty. See
	// docs/search-proxy.md for the metrics Galley reads.
	SearchProxyPrefix string `json:"search_proxy_prefix"`
	// KubernetesNamespace is the namespace of the Typesense pods when Galley runs in the same Kubernetes cluster: it
	// reads the CPU and memory of each node's container from the metrics API, as kubectl top does. Typesense itself
	// only reports the CPU of the whole machine. Each node's pod is the first label of its host name.
	KubernetesNamespace string `json:"kubernetes_namespace"`
	// KubernetesContainer is the name of the Typesense container in those pods (default typesense).
	KubernetesContainer string `json:"kubernetes_container"`
	// Managed lists what an outside process (an indexer, a deploy job) rewrites on this cluster: synonyms, curations,
	// presets, stopwords, documents. Galley still lets people change them, but warns that the change will be overwritten
	// and offers to copy it instead, to put it where it is maintained.
	Managed []string `json:"managed"`
	// ManagedNote tells where the managed resources are maintained, shown with the warning.
	ManagedNote string `json:"managed_note"`
	// DockerSocket is the path of the Docker socket, to read the container of each node on a Docker host instead (local
	// development: the socket gives full control of Docker). The container is the one holding the node host's address.
	DockerSocket string `json:"docker_socket"`
}

// NodeURLs returns the URL of every node of the cluster.
func (c Cluster) NodeURLs() []string {
	if len(c.Nodes) == 0 {
		return []string{c.URL}
	}
	return c.Nodes
}

type Config struct {
	Listen        string    `json:"listen"`
	SessionSecret string    `json:"session_secret"`
	SessionTTL    Duration  `json:"session_ttl"`
	Clusters      []Cluster `json:"clusters"`
	// DataDir holds the statistics Galley collects. Empty disables them.
	DataDir string `json:"data_dir"`
	// StatsRetentionDays is how long statistics are kept.
	StatsRetentionDays int `json:"stats_retention_days"`
	// APIPassthrough is the id of the cluster whose raw Typesense API is served
	// under /api, for scripts and tools to reach it at Galley's address. Empty turns it off.
	APIPassthrough string `json:"api_passthrough"`
	// DisabledFeatures turns off optional features, see Features. Every feature is on by default.
	DisabledFeatures []string `json:"disabled_features"`
	// ActivityRetentionDays is how long the activity log (every write made through Galley) is kept.
	ActivityRetentionDays int `json:"activity_retention_days"`
}

// Features are the optional features, each on unless listed in DisabledFeatures.
var Features = []string{
	"activity",         // activity log of the writes made through Galley (needs data_dir)
	"analytics_fixes",  // add a synonym or pin results from a search without results
	"save_preset",      // save the parameters of the Search Lab as a preset
	"delete_by_filter", // delete the documents matching a filter
	"scoped_keys",      // generate a scoped search key in the browser
	"schema_from_file", // create a collection from a sample file
	"stemming",         // stemming dictionaries page
}

// ManagedResources are the values Cluster.Managed accepts.
var ManagedResources = []string{"synonyms", "curations", "presets", "stopwords", "documents"}

// Enabled tells whether an optional feature is on. The activity log also needs data_dir to keep its files.
func (c *Config) Enabled(feature string) bool {
	if feature == "activity" && c.DataDir == "" {
		return false
	}
	return !slices.Contains(c.DisabledFeatures, feature)
}

const defaultRetentionDays = 90

// Duration reads a Go duration string such as "12h" from JSON.
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q", s)
	}
	d.Duration = v
	return nil
}

var (
	idPattern  = regexp.MustCompile(`^[a-z0-9-]+$`)
	envPattern = regexp.MustCompile(`\$\{([A-Z0-9_]+)\}`)
	envs       = map[string]bool{"dev": true, "staging": true, "prod": true}
)

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var missing []string
	expanded := envPattern.ReplaceAllStringFunc(string(raw), func(m string) string {
		name := envPattern.FindStringSubmatch(m)[1]
		v, ok := os.LookupEnv(name)
		if !ok {
			missing = append(missing, name)
		}
		return v
	})
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing environment variables: %v", missing)
	}

	cfg := defaults()
	if err := json.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, cfg.validate()
}

func defaults() *Config {
	return &Config{Listen: "127.0.0.1:8120", SessionTTL: Duration{12 * time.Hour}, StatsRetentionDays: defaultRetentionDays, ActivityRetentionDays: defaultRetentionDays}
}

func (c *Config) validate() error {
	if len(c.Clusters) == 0 {
		return errors.New("at least one cluster is required")
	}
	if len(c.SessionSecret) < 32 {
		return errors.New("session_secret must be at least 32 characters")
	}
	if c.SessionTTL.Duration < time.Minute {
		return errors.New("session_ttl must be at least 1m")
	}
	if c.StatsRetentionDays < 1 {
		return errors.New("stats_retention_days must be at least 1")
	}
	if c.ActivityRetentionDays < 1 {
		return errors.New("activity_retention_days must be at least 1")
	}
	for _, f := range c.DisabledFeatures {
		if !slices.Contains(Features, f) {
			return fmt.Errorf("disabled_features: unknown feature %q, expected one of %v", f, Features)
		}
	}
	seen := map[string]bool{}
	for _, cl := range c.Clusters {
		if !idPattern.MatchString(cl.ID) || seen[cl.ID] {
			return fmt.Errorf("cluster id %q must be unique and match %s", cl.ID, idPattern)
		}
		seen[cl.ID] = true
		if !validURL(cl.URL) {
			return fmt.Errorf("cluster %s: invalid url %q", cl.ID, cl.URL)
		}
		for _, n := range cl.Nodes {
			if !validURL(n) {
				return fmt.Errorf("cluster %s: invalid node url %q", cl.ID, n)
			}
		}
		if cl.SearchProxy != "" && !validURL(cl.SearchProxy) {
			return fmt.Errorf("cluster %s: invalid search_proxy url %q", cl.ID, cl.SearchProxy)
		}
		if cl.KubernetesNamespace != "" && cl.DockerSocket != "" {
			return fmt.Errorf("cluster %s: kubernetes_namespace and docker_socket cannot both be set", cl.ID)
		}
		for _, m := range cl.Managed {
			if !slices.Contains(ManagedResources, m) {
				return fmt.Errorf("cluster %s: managed: unknown resource %q, expected one of %v", cl.ID, m, ManagedResources)
			}
		}
		if cl.APIKey == "" {
			return fmt.Errorf("cluster %s: api_key is required", cl.ID)
		}
		if !envs[cl.Env] {
			return fmt.Errorf("cluster %s: env must be dev, staging or prod", cl.ID)
		}
	}
	if c.APIPassthrough != "" && !seen[c.APIPassthrough] {
		return fmt.Errorf("api_passthrough: unknown cluster %q", c.APIPassthrough)
	}
	return nil
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
