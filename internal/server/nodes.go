package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/access"
)

// nodeView is the live state of one node, read with the user's own key.
type nodeView struct {
	URL     string            `json:"url"`
	Name    string            `json:"name"`
	Healthy bool              `json:"healthy"`
	Error   string            `json:"error,omitempty"`
	State   *int              `json:"state,omitempty"` // Raft: 1 leader, 4 follower
	Version string            `json:"version,omitempty"`
	Metrics map[string]string `json:"metrics,omitempty"`
	Stats   json.RawMessage   `json:"stats,omitempty"`
}

// nodes reads /health, /debug, /metrics.json and /stats.json on every node of
// the cluster. Typesense checks the user's key on each node, as for any call.
func (s *Server) nodes(w http.ResponseWriter, r *http.Request) {
	c, u, ok := s.clusterFor(w, r)
	if !ok {
		return
	}

	urls := c.NodeURLs()
	out := make([]nodeView, len(urls))
	var wg sync.WaitGroup
	for i, node := range urls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = s.readNode(r.Context(), node, u.key)
		}()
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) readNode(ctx context.Context, node, key string) nodeView {
	v := nodeView{URL: node, Name: node}
	if u, err := url.Parse(node); err == nil {
		v.Name = u.Host
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var health struct {
		OK bool `json:"ok"`
	}
	var debug struct {
		State   int    `json:"state"`
		Version string `json:"version"`
	}
	var stats json.RawMessage
	calls := []struct {
		path string
		out  any
	}{{"/health", &health}, {"/debug", &debug}, {"/metrics.json", &v.Metrics}, {"/stats.json", &stats}}

	errs := make([]error, len(calls))
	var wg sync.WaitGroup
	for i, call := range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = s.nodeGet(ctx, node, call.path, key, call.out)
		}()
	}
	wg.Wait()

	v.Healthy = errs[0] == nil && health.OK
	if errs[1] == nil {
		v.State, v.Version = &debug.State, debug.Version
	}
	if errs[3] == nil {
		v.Stats = stats
	}
	for _, err := range errs {
		if err != nil {
			v.Error = err.Error()
			break
		}
	}
	return v
}

func (s *Server) nodeGet(ctx context.Context, node, path, key string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(node, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-TYPESENSE-API-KEY", key)
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("unreachable")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%s: your API key does not allow it", path)
	case resp.StatusCode != http.StatusOK:
		// /health answers 503 with {"ok":false} on an unhealthy node; other
		// error bodies are not what out expects.
		if path == "/health" {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		return fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

const maxStatsRange = 400 * 24 * 3600

// statsCluster returns the cluster of a statistics request, or writes why it cannot be read.
func (s *Server) statsCluster(w http.ResponseWriter, r *http.Request) (*cluster, bool) {
	return s.monitorCluster(w, r, s.stats != nil, "the statistics", "Statistics are off: set GALLEY_DATA_DIR to collect them")
}

// monitorCluster returns the cluster of a request for what Galley collected about it (statistics, activity), or writes
// why it cannot be read: the data is read with the admin key, so only keys that could read /stats.json themselves see it.
func (s *Server) monitorCluster(w http.ResponseWriter, r *http.Request, on bool, what, off string) (*cluster, bool) {
	c, u, ok := s.clusterFor(w, r)
	if !ok {
		return nil, false
	}
	if !access.Allows(u.res.grants[c.ID].Actions, "stats.json:list") {
		writeError(w, http.StatusForbidden, "Your API key does not allow reading "+what)
		return nil, false
	}
	if !on {
		writeError(w, http.StatusNotFound, off)
		return nil, false
	}
	return c, true
}

// statistics returns the statistics Galley collected for the cluster over
// ?from=&to= (Unix seconds), aligned on the viewer's ?tz= (an IANA zone, UTC if empty).
func (s *Server) statistics(w http.ResponseWriter, r *http.Request) {
	c, ok := s.statsCluster(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	from, err1 := strconv.ParseInt(q.Get("from"), 10, 64)
	to, err2 := strconv.ParseInt(q.Get("to"), 10, 64)
	loc, err3 := time.LoadLocation(q.Get("tz"))
	// Bounded on both ends: huge values would overflow the step arithmetic.
	if err1 != nil || err2 != nil || err3 != nil || from < 0 || to <= from || to-from > maxStatsRange || to > time.Now().Unix()+24*3600 {
		writeError(w, http.StatusBadRequest, "from and to must be Unix seconds, at most 400 days apart, and tz a time zone such as Europe/Paris")
		return
	}
	res, err := s.stats.Query(c.ID, from, to, loc)
	if err != nil {
		s.logger.Error("statistics: read failed", "cluster", c.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "Cannot read the statistics")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// health returns the status of each node and of the cluster, from what Galley collects for the statistics.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	c, ok := s.statsCluster(w, r)
	if !ok {
		return
	}
	h, err := s.stats.Health(c.ID)
	if err != nil {
		s.logger.Error("health: read failed", "cluster", c.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "Cannot read the health of the cluster")
		return
	}
	writeJSON(w, http.StatusOK, h)
}
