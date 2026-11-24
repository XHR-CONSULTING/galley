package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FromEnv builds the configuration from environment variables, read through
// lookup (os.LookupEnv in production):
//
//	GALLEY_LISTEN                  listen address (default 127.0.0.1:8120)
//	GALLEY_SESSION_SECRET          at least 32 characters
//	GALLEY_SESSION_TTL             Go duration (default 12h)
//	GALLEY_DATA_DIR                directory of the collected statistics (default: none, statistics off)
//	GALLEY_STATS_RETENTION_DAYS    how long statistics are kept (default 90)
//	GALLEY_API_PASSTHROUGH         cluster id whose raw Typesense API is served under /api (default: none)
//	GALLEY_CLUSTERS                comma-separated cluster ids, e.g. "local,prod"
//	GALLEY_CLUSTER_<ID>_URL        Typesense URL
//	GALLEY_CLUSTER_<ID>_API_KEY    admin key
//	GALLEY_CLUSTER_<ID>_NAME       display name (default: the id)
//	GALLEY_CLUSTER_<ID>_ENV        dev, staging or prod (default dev)
//	GALLEY_CLUSTER_<ID>_READ_ONLY  true or false (default false)
//	GALLEY_CLUSTER_<ID>_NODES      comma-separated URLs of each node (default: URL alone)
//	GALLEY_CLUSTER_<ID>_SEARCH_PROXY  /metrics URL of the search proxy in front of the cluster (optional)
//	GALLEY_CLUSTER_<ID>_KUBERNETES_NAMESPACE  namespace of the Typesense pods, to read their containers' CPU and memory (optional)
//	GALLEY_CLUSTER_<ID>_KUBERNETES_CONTAINER  name of the Typesense container in those pods (default typesense)
//	GALLEY_CLUSTER_<ID>_DOCKER_SOCKET         Docker socket, to read the nodes' containers on a Docker host instead (optional)
//
// <ID> is the cluster id in upper case, with "-" replaced by "_".
func FromEnv(lookup func(string) (string, bool)) (*Config, error) {
	get := func(name string) string {
		v, _ := lookup(name)
		return strings.TrimSpace(v)
	}

	cfg := defaults()
	cfg.SessionSecret = get("GALLEY_SESSION_SECRET")
	cfg.DataDir = get("GALLEY_DATA_DIR")
	cfg.APIPassthrough = get("GALLEY_API_PASSTHROUGH")
	if v := get("GALLEY_STATS_RETENTION_DAYS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("GALLEY_STATS_RETENTION_DAYS: invalid number %q", v)
		}
		cfg.StatsRetentionDays = n
	}
	if v := get("GALLEY_LISTEN"); v != "" {
		cfg.Listen = v
	}
	if v := get("GALLEY_SESSION_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("GALLEY_SESSION_TTL: invalid duration %q", v)
		}
		cfg.SessionTTL = Duration{d}
	}

	for _, id := range strings.Split(get("GALLEY_CLUSTERS"), ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		prefix := "GALLEY_CLUSTER_" + strings.ToUpper(strings.ReplaceAll(id, "-", "_")) + "_"
		cl := Cluster{
			ID:          id,
			Name:        get(prefix + "NAME"),
			URL:         get(prefix + "URL"),
			APIKey:      get(prefix + "API_KEY"),
			Env:         get(prefix + "ENV"),
			SearchProxy: get(prefix + "SEARCH_PROXY"),

			KubernetesNamespace: get(prefix + "KUBERNETES_NAMESPACE"),
			KubernetesContainer: get(prefix + "KUBERNETES_CONTAINER"),
			DockerSocket:        get(prefix + "DOCKER_SOCKET"),
		}
		if cl.Name == "" {
			cl.Name = id
		}
		if cl.Env == "" {
			cl.Env = "dev"
		}
		if v := get(prefix + "READ_ONLY"); v != "" {
			ro, err := strconv.ParseBool(v)
			if err != nil {
				return nil, fmt.Errorf("%sREAD_ONLY: invalid boolean %q", prefix, v)
			}
			cl.ReadOnly = ro
		}
		for _, n := range strings.Split(get(prefix+"NODES"), ",") {
			if n = strings.TrimSpace(n); n != "" {
				cl.Nodes = append(cl.Nodes, n)
			}
		}
		cfg.Clusters = append(cfg.Clusters, cl)
	}

	return cfg, cfg.validate()
}
