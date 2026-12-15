package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/activity"
	"github.com/XHR-CONSULTING/galley/internal/config"
)

// newActivityServer is newTestServer with the activity log on. bodies returns the request bodies Typesense received.
func newActivityServer(t *testing.T, cfgFn func(*config.Config)) (http.Handler, *fakeTypesense, func() []string) {
	t.Helper()
	fake := &fakeTypesense{keys: map[string]*fakeKey{}}
	var mu sync.Mutex
	var bodies []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(b))
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	cfg := &config.Config{
		SessionSecret: strings.Repeat("s", 32),
		SessionTTL:    config.Duration{Duration: time.Hour},
		Clusters:      []config.Cluster{{ID: "local", Name: "Local", URL: ts.URL, APIKey: instanceKey, Env: "dev"}},
		DataDir:       t.TempDir(),
	}
	if cfgFn != nil {
		cfgFn(cfg)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := activity.NewStore(cfg.DataDir, 30, logger)
	if err != nil {
		t.Fatal(err)
	}
	h := New(cfg, fstest.MapFS{}, logger, "test", nil, store)
	return h, fake, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, bodies...)
	}
}

func TestActivityRecordsWritesWithTheirBody(t *testing.T) {
	h, _, bodies := newActivityServer(t, nil)
	auth := login(t, h, instanceKey)

	body := `{"items":[{"id":"coop","synonyms":["coop","co-op"]}]}`
	if rec := do(h, "PUT", "/api/clusters/local/ts/synonym_sets/catalog", body, auth); rec.Code != 200 {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	// The body still reaches Typesense whole after Galley kept its start.
	if got := bodies(); got[len(got)-1] != body {
		t.Fatalf("Typesense received %q", got[len(got)-1])
	}
	big := `{"value":{"q":"` + strings.Repeat("x", activity.BodyLimit) + `"}}`
	do(h, "PUT", "/api/clusters/local/ts/presets/big", big, auth)
	if got := bodies(); got[len(got)-1] != big {
		t.Fatal("a body longer than the kept part did not reach Typesense whole")
	}
	// Reads are not recorded.
	do(h, "GET", "/api/clusters/local/ts/collections", "", auth)

	rec := do(h, "GET", "/api/clusters/local/activity", "", auth)
	var res activity.Result
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != 200 {
		t.Fatalf("activity: %d %s", rec.Code, rec.Body)
	}
	var methods []string
	for _, e := range res.Entries {
		methods = append(methods, e.Method+" "+e.Path)
	}
	if strings.Join(methods, ",") != "PUT /presets/big,PUT /synonym_sets/catalog,LOGIN " {
		t.Fatalf("entries: %v", methods)
	}
	if e := res.Entries[1]; e.Body != body || e.Truncated || e.Who != "instance:Local" && !strings.HasPrefix(e.Who, "instance") {
		t.Errorf("synonym entry: %+v", e)
	}
	if e := res.Entries[0]; len(e.Body) != activity.BodyLimit || !e.Truncated {
		t.Errorf("big entry: %d bytes, truncated=%v", len(e.Body), e.Truncated)
	}
	if rec := do(h, "GET", "/api/clusters/local/activity?method=LOGIN", "", auth); !strings.Contains(rec.Body.String(), `"LOGIN"`) || strings.Contains(rec.Body.String(), `"PUT"`) {
		t.Errorf("method filter: %s", rec.Body)
	}
}

func TestActivityNeedsTheMonitoringRight(t *testing.T) {
	h, fake, _ := newActivityServer(t, nil)
	fake.add(viewerKey, "galley:user:carol@example.com", []string{"collections:list", "documents:search"}, 0)
	auth := login(t, h, viewerKey)
	if rec := do(h, "GET", "/api/clusters/local/activity", "", auth); rec.Code != http.StatusForbidden {
		t.Errorf("without stats.json:list: %d %s", rec.Code, rec.Body)
	}
}

func TestDeleteByFilter(t *testing.T) {
	h, fake, _ := newActivityServer(t, nil)
	auth := login(t, h, instanceKey)
	fake.takeCalls()

	for name, target := range map[string]string{
		"no filter": "/api/clusters/local/ts/collections/products/documents",
		"empty":     "/api/clusters/local/ts/collections/products/documents?filter_by=+",
		"truncate":  "/api/clusters/local/ts/collections/products/documents?filter_by=a:1&truncate=true",
	} {
		if rec := do(h, "DELETE", target, "", auth); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if calls := fake.takeCalls(); len(calls) != 0 {
		t.Fatalf("refused deletes reached Typesense: %v", calls)
	}
	if rec := do(h, "DELETE", "/api/clusters/local/ts/collections/products/documents?filter_by=published%3Afalse", "", auth); rec.Code != 200 {
		t.Fatalf("with a filter: %d %s", rec.Code, rec.Body)
	}

	off, _, _ := newActivityServer(t, func(c *config.Config) { c.DisabledFeatures = []string{"delete_by_filter"} })
	if rec := do(off, "DELETE", "/api/clusters/local/ts/collections/products/documents?filter_by=a:1", "", login(t, off, instanceKey)); rec.Code != http.StatusForbidden {
		t.Errorf("feature off: %d", rec.Code)
	}
}

func TestSessionListsFeaturesAndClustersTheirManagedResources(t *testing.T) {
	h, _, _ := newActivityServer(t, func(c *config.Config) {
		c.DisabledFeatures = []string{"scoped_keys"}
		c.Clusters[0].Managed = []string{"synonyms", "presets"}
		c.Clusters[0].ManagedNote = "Rebuilt by the indexer"
	})
	auth := login(t, h, instanceKey)
	var session struct {
		Features []string `json:"features"`
	}
	_ = json.Unmarshal(do(h, "GET", "/api/session", "", auth).Body.Bytes(), &session)
	if strings.Join(session.Features, ",") != "activity,analytics_fixes,save_preset,delete_by_filter,schema_from_file,stemming" {
		t.Errorf("features: %v", session.Features)
	}
	var list []clusterView
	_ = json.Unmarshal(do(h, "GET", "/api/clusters", "", auth).Body.Bytes(), &list)
	if strings.Join(list[0].Managed, ",") != "synonyms,presets" || list[0].ManagedNote != "Rebuilt by the indexer" {
		t.Errorf("cluster: %+v", list[0])
	}

	// Without the activity log, the feature is not announced.
	plain, _ := newTestServer(t, false)
	_ = json.Unmarshal(do(plain, "GET", "/api/session", "", login(t, plain, instanceKey)).Body.Bytes(), &session)
	if strings.Contains(strings.Join(session.Features, ","), "activity") {
		t.Errorf("features without data dir: %v", session.Features)
	}
}

func TestStemmingCanBeTurnedOff(t *testing.T) {
	off, _, _ := newActivityServer(t, func(c *config.Config) { c.DisabledFeatures = []string{"stemming"} })
	auth := login(t, off, instanceKey)
	if rec := do(off, "GET", "/api/clusters/local/ts/stemming/dictionaries", "", auth); rec.Code != http.StatusForbidden {
		t.Errorf("list with stemming off: %d", rec.Code)
	}
	on, _, _ := newActivityServer(t, nil)
	if rec := do(on, "POST", "/api/clusters/local/ts/stemming/dictionaries/import?id=plurals", `{"word":"mice","root":"mouse"}`, login(t, on, instanceKey)); rec.Code != 200 {
		t.Errorf("import with stemming on: %d %s", rec.Code, rec.Body)
	}
}

func TestActivityNeverKeepsAKeyValue(t *testing.T) {
	h, _, _ := newActivityServer(t, nil)
	auth := login(t, h, instanceKey)
	do(h, "POST", "/api/clusters/local/ts/keys", `{"value":"super-secret-value","description":"x","actions":["documents:search"],"collections":["*"]}`, auth)
	rec := do(h, "GET", "/api/clusters/local/activity", "", auth)
	if !strings.Contains(rec.Body.String(), `"/keys"`) || strings.Contains(rec.Body.String(), "super-secret-value") {
		t.Fatalf("activity: %s", rec.Body)
	}
}
