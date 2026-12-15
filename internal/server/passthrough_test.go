package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/config"
)

func newPassthroughServer(t *testing.T, readOnly bool) (http.Handler, *fakeTypesense) {
	t.Helper()
	fake := &fakeTypesense{keys: map[string]*fakeKey{}}
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	cfg := &config.Config{
		SessionSecret:  strings.Repeat("s", 32),
		SessionTTL:     config.Duration{Duration: time.Hour},
		Clusters:       []config.Cluster{{ID: "staging", Name: "Staging", URL: ts.URL, APIKey: instanceKey, Env: "staging", ReadOnly: readOnly}},
		APIPassthrough: "staging",
	}
	ui := fstest.MapFS{"200.html": {Data: []byte("<html>spa</html>")}}
	return New(cfg, ui, slog.New(slog.NewTextHandler(io.Discard, nil)), "test", nil, nil), fake
}

func TestPassthroughForwardsTheCallersKeyWithoutThePrefix(t *testing.T) {
	h, fake := newPassthroughServer(t, false)
	fake.add(viewerKey, "ci", []string{"*"}, 0)

	rec := do(h, "POST", "/api/collections/products/documents/import?action=upsert", `{"id":"1"}`, map[string]string{"X-TYPESENSE-API-KEY": viewerKey, "Cookie": "galley_session=x"})
	if rec.Code != 200 {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	calls := fake.takeCalls()
	want := "POST /collections/products/documents/import?action=upsert key=" + viewerKey + " cookie="
	if len(calls) != 1 || calls[0] != want {
		t.Fatalf("calls %v, want %q", calls, want)
	}
}

func TestPassthroughLetsTypesenseRefuseAMissingKey(t *testing.T) {
	h, _ := newPassthroughServer(t, false)
	if rec := do(h, "GET", "/api/collections", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", rec.Code)
	}
}

func TestPassthroughKeepsGalleyRoutes(t *testing.T) {
	h, fake := newPassthroughServer(t, false)
	if rec := do(h, "GET", "/api/session", "", nil); rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatal("/api/session went to Typesense")
	}
	if calls := fake.takeCalls(); len(calls) != 0 {
		t.Fatalf("calls %v", calls)
	}
}

func TestPassthroughOnAReadOnlyClusterAllowsOnlyReads(t *testing.T) {
	h, fake := newPassthroughServer(t, true)
	fake.add(viewerKey, "ci", []string{"*"}, 0)
	key := map[string]string{"X-TYPESENSE-API-KEY": viewerKey}
	if rec := do(h, "POST", "/api/multi_search", `{}`, key); rec.Code != 200 {
		t.Fatalf("multi_search: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/api/collections/products", "", key); rec.Code != http.StatusForbidden {
		t.Fatalf("delete: %d, want 403", rec.Code)
	}
}

func TestNoPassthroughByDefault(t *testing.T) {
	h, fake := newTestServer(t, false)
	if rec := do(h, "GET", "/api/collections", "", map[string]string{"X-TYPESENSE-API-KEY": instanceKey}); rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	if calls := fake.takeCalls(); len(calls) != 0 {
		t.Fatalf("calls %v", calls)
	}
}
