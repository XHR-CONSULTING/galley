package config

import (
	"strings"
	"testing"
	"time"
)

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	}
}

const secret = "0123456789abcdef0123456789abcdef"

func TestFromEnv(t *testing.T) {
	cfg, err := FromEnv(lookupFrom(map[string]string{
		"GALLEY_LISTEN":                               "0.0.0.0:9000",
		"GALLEY_SESSION_SECRET":                       secret,
		"GALLEY_SESSION_TTL":                          "2h",
		"GALLEY_CLUSTERS":                             "local, prod-eu",
		"GALLEY_CLUSTER_LOCAL_URL":                    "http://typesense:8108",
		"GALLEY_CLUSTER_LOCAL_API_KEY":                "local-key",
		"GALLEY_CLUSTER_PROD_EU_URL":                  "https://ts.example.com",
		"GALLEY_CLUSTER_PROD_EU_API_KEY":              "prod-key",
		"GALLEY_CLUSTER_PROD_EU_NAME":                 "Production EU",
		"GALLEY_CLUSTER_PROD_EU_ENV":                  "prod",
		"GALLEY_CLUSTER_PROD_EU_READ_ONLY":            "true",
		"GALLEY_CLUSTER_PROD_EU_NODES":                "http://ts-0:8108, http://ts-1:8108",
		"GALLEY_CLUSTER_PROD_EU_SEARCH_PROXY":         "http://search-proxy-metrics:9090/metrics",
		"GALLEY_CLUSTER_PROD_EU_SEARCH_PROXY_PREFIX":  "edge_",
		"GALLEY_CLUSTER_PROD_EU_KUBERNETES_NAMESPACE": "typesense",
		"GALLEY_CLUSTER_LOCAL_DOCKER_SOCKET":          "/var/run/docker.sock",
		"GALLEY_DATA_DIR":                             "/data",
		"GALLEY_STATS_RETENTION_DAYS":                 "30",
		"GALLEY_API_PASSTHROUGH":                      "prod-eu",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIPassthrough != "prod-eu" {
		t.Fatalf("api passthrough: %q", cfg.APIPassthrough)
	}
	if cfg.Listen != "0.0.0.0:9000" || cfg.SessionTTL.Duration != 2*time.Hour {
		t.Fatalf("listen/ttl: %+v", cfg)
	}
	if cfg.DataDir != "/data" || cfg.StatsRetentionDays != 30 {
		t.Fatalf("stats: %+v", cfg)
	}
	if len(cfg.Clusters) != 2 {
		t.Fatalf("clusters: %+v", cfg.Clusters)
	}
	local := cfg.Clusters[0]
	if local.ID != "local" || local.Name != "local" || local.Env != "dev" || local.ReadOnly || local.APIKey != "local-key" {
		t.Errorf("local defaults: %+v", local)
	}
	prod := cfg.Clusters[1]
	if prod.ID != "prod-eu" || prod.Name != "Production EU" || prod.Env != "prod" || !prod.ReadOnly || prod.URL != "https://ts.example.com" {
		t.Errorf("prod: %+v", prod)
	}
	if got := prod.NodeURLs(); len(got) != 2 || got[1] != "http://ts-1:8108" {
		t.Errorf("prod nodes: %v", got)
	}
	if prod.SearchProxy != "http://search-proxy-metrics:9090/metrics" || local.SearchProxy != "" || prod.SearchProxyPrefix != "edge_" {
		t.Errorf("search proxy: %q, %q, prefix %q", prod.SearchProxy, local.SearchProxy, prod.SearchProxyPrefix)
	}
	if prod.KubernetesNamespace != "typesense" || prod.DockerSocket != "" || local.DockerSocket != "/var/run/docker.sock" {
		t.Errorf("containers: %+v, %+v", prod, local)
	}
	if got := local.NodeURLs(); len(got) != 1 || got[0] != "http://typesense:8108" {
		t.Errorf("local nodes default to the url: %v", got)
	}
}

func TestFromEnvDefaults(t *testing.T) {
	cfg, err := FromEnv(lookupFrom(map[string]string{
		"GALLEY_SESSION_SECRET":        secret,
		"GALLEY_CLUSTERS":              "local",
		"GALLEY_CLUSTER_LOCAL_URL":     "http://localhost:8108",
		"GALLEY_CLUSTER_LOCAL_API_KEY": "k",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:8120" || cfg.SessionTTL.Duration != 12*time.Hour || cfg.DataDir != "" || cfg.StatsRetentionDays != 90 {
		t.Errorf("defaults: %+v", cfg)
	}
}

func TestFromEnvErrors(t *testing.T) {
	base := map[string]string{
		"GALLEY_SESSION_SECRET":        secret,
		"GALLEY_CLUSTERS":              "local",
		"GALLEY_CLUSTER_LOCAL_URL":     "http://localhost:8108",
		"GALLEY_CLUSTER_LOCAL_API_KEY": "k",
	}
	cases := map[string]struct {
		set  map[string]string
		want string
	}{
		"no clusters":           {map[string]string{"GALLEY_CLUSTERS": ""}, "at least one cluster"},
		"short secret":          {map[string]string{"GALLEY_SESSION_SECRET": "short"}, "session_secret"},
		"bad ttl":               {map[string]string{"GALLEY_SESSION_TTL": "soon"}, "GALLEY_SESSION_TTL"},
		"missing url":           {map[string]string{"GALLEY_CLUSTER_LOCAL_URL": ""}, "invalid url"},
		"missing key":           {map[string]string{"GALLEY_CLUSTER_LOCAL_API_KEY": ""}, "api_key is required"},
		"bad read_only":         {map[string]string{"GALLEY_CLUSTER_LOCAL_READ_ONLY": "maybe"}, "READ_ONLY"},
		"bad env":               {map[string]string{"GALLEY_CLUSTER_LOCAL_ENV": "qa"}, "env must be"},
		"bad node":              {map[string]string{"GALLEY_CLUSTER_LOCAL_NODES": "ts-0:8108"}, "invalid node url"},
		"bad proxy":             {map[string]string{"GALLEY_CLUSTER_LOCAL_SEARCH_PROXY": "search-proxy:9090"}, "invalid search_proxy url"},
		"two container sources": {map[string]string{"GALLEY_CLUSTER_LOCAL_KUBERNETES_NAMESPACE": "typesense", "GALLEY_CLUSTER_LOCAL_DOCKER_SOCKET": "/var/run/docker.sock"}, "cannot both be set"},
		"bad retention":         {map[string]string{"GALLEY_STATS_RETENTION_DAYS": "0"}, "stats_retention_days"},
		"bad passthrough":       {map[string]string{"GALLEY_API_PASSTHROUGH": "prod"}, "api_passthrough"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := map[string]string{}
			for k, v := range base {
				env[k] = v
			}
			for k, v := range tc.set {
				env[k] = v
			}
			_, err := FromEnv(lookupFrom(env))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestFeaturesAndManaged(t *testing.T) {
	env := map[string]string{
		"GALLEY_SESSION_SECRET":             strings.Repeat("s", 32),
		"GALLEY_CLUSTERS":                   "local",
		"GALLEY_CLUSTER_LOCAL_URL":          "http://localhost:8108",
		"GALLEY_CLUSTER_LOCAL_API_KEY":      "k",
		"GALLEY_DISABLED_FEATURES":          "stemming, scoped_keys",
		"GALLEY_ACTIVITY_RETENTION_DAYS":    "30",
		"GALLEY_CLUSTER_LOCAL_MANAGED":      "synonyms,presets",
		"GALLEY_CLUSTER_LOCAL_MANAGED_NOTE": "Rebuilt by the indexer",
	}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	cfg, err := FromEnv(lookup)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled("stemming") || cfg.Enabled("scoped_keys") || !cfg.Enabled("analytics_fixes") || cfg.ActivityRetentionDays != 30 {
		t.Errorf("features: %v, retention %d", cfg.DisabledFeatures, cfg.ActivityRetentionDays)
	}
	// The activity log keeps its files in the data directory.
	if cfg.Enabled("activity") {
		t.Error("activity without a data directory")
	}
	cfg.DataDir = t.TempDir()
	if !cfg.Enabled("activity") {
		t.Error("activity with a data directory")
	}
	if c := cfg.Clusters[0]; strings.Join(c.Managed, ",") != "synonyms,presets" || c.ManagedNote != "Rebuilt by the indexer" {
		t.Errorf("cluster: %+v", c)
	}

	env["GALLEY_DISABLED_FEATURES"] = "nope"
	if _, err := FromEnv(lookup); err == nil || !strings.Contains(err.Error(), "unknown feature") {
		t.Errorf("unknown feature: %v", err)
	}
	env["GALLEY_DISABLED_FEATURES"] = ""
	env["GALLEY_CLUSTER_LOCAL_MANAGED"] = "aliases"
	if _, err := FromEnv(lookup); err == nil || !strings.Contains(err.Error(), "unknown resource") {
		t.Errorf("unknown managed resource: %v", err)
	}
}
