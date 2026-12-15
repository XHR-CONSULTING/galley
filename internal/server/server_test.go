package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/access"
	"github.com/XHR-CONSULTING/galley/internal/config"
	"github.com/XHR-CONSULTING/galley/internal/stats"
)

const instanceKey = "instanceKeyValue0000000000000000"

// fakeTypesense answers the few endpoints Galley uses and checks keys and their
// actions the way Typesense does: 401 for an unknown key or a forbidden action.
type fakeTypesense struct {
	mu     sync.Mutex
	keys   map[string]*fakeKey // value -> key
	nextID int64
	calls  []string
	down   bool // answer 503 to everything, like a node restarting
}

type fakeKey struct {
	ID          int64    `json:"id"`
	Description string   `json:"description"`
	Actions     []string `json:"actions"`
	Collections []string `json:"collections"`
	ValuePrefix string   `json:"value_prefix"`
	ExpiresAt   int64    `json:"expires_at"`
	value       string
}

func (f *fakeTypesense) add(value, description string, actions []string, expiresAt int64) *fakeKey {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	k := &fakeKey{ID: f.nextID, Description: description, Actions: actions, Collections: []string{"*"}, ValuePrefix: value[:4], ExpiresAt: expiresAt, value: value}
	f.keys[value] = k
	return k
}

func (f *fakeTypesense) remove(value string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.keys, value)
}

func actionFor(method, path string) string {
	switch {
	case path == "/keys" && method == "GET":
		return "keys:list"
	case path == "/keys" && method == "POST":
		return "keys:create"
	case strings.HasPrefix(path, "/keys/") && method == "DELETE":
		return "keys:delete"
	case path == "/collections" && method == "GET":
		return "collections:list"
	case strings.HasPrefix(path, "/collections/") && strings.Contains(path, "/documents/search"):
		return "documents:search"
	case strings.HasPrefix(path, "/collections/") && method == "DELETE" && strings.Count(path, "/") == 2:
		return "collections:delete"
	case strings.Contains(path, "/documents/") && method == "DELETE":
		return "documents:delete"
	case path == "/multi_search":
		return "documents:search"
	case path == "/health":
		return ""
	}
	return "collections:get"
}

func (f *fakeTypesense) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value := r.Header.Get("X-TYPESENSE-API-KEY")
	f.calls = append(f.calls, r.Method+" "+r.URL.RequestURI()+" key="+value+" cookie="+r.Header.Get("Cookie"))
	if f.down {
		http.Error(w, `{"message":"Not Ready or Lagging"}`, 503)
		return
	}

	actions := []string{"*"}
	if value != instanceKey {
		k, ok := f.keys[value]
		if !ok || (k.ExpiresAt > 0 && k.ExpiresAt < time.Now().Unix()) {
			http.Error(w, `{"message":"Forbidden - a valid x-typesense-api-key header must be sent."}`, 401)
			return
		}
		actions = k.Actions
	}
	if a := actionFor(r.Method, r.URL.Path); a != "" && !access.Allows(actions, a) {
		http.Error(w, `{"message":"Forbidden - a valid x-typesense-api-key header must be sent."}`, 401)
		return
	}

	switch {
	case r.URL.Path == "/keys" && r.Method == "GET":
		list := []*fakeKey{}
		for _, k := range f.keys {
			list = append(list, k)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": list})
	case r.URL.Path == "/keys" && r.Method == "POST":
		var body struct {
			Value       string   `json:"value"`
			Description string   `json:"description"`
			Actions     []string `json:"actions"`
			Collections []string `json:"collections"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.nextID++
		k := &fakeKey{ID: f.nextID, Description: body.Description, Actions: body.Actions, Collections: body.Collections, ValuePrefix: body.Value[:4], value: body.Value}
		f.keys[body.Value] = k
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": k.ID, "value": body.Value})
	case strings.HasPrefix(r.URL.Path, "/keys/") && r.Method == "DELETE":
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/keys/"), 10, 64)
		for v, k := range f.keys {
			if k.ID == id {
				delete(f.keys, v)
			}
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	case r.URL.Path == "/metrics.json":
		_, _ = io.WriteString(w, `{"system_cpu_active_percentage":"12.5","system_cpu1_active_percentage":"25.00"}`)
	case r.URL.Path == "/debug":
		_, _ = io.WriteString(w, `{"state":1,"version":"30.2"}`)
	default:
		_, _ = io.WriteString(w, `{"ok":true}`)
	}
}

func (f *fakeTypesense) takeCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.calls
	f.calls = nil
	return out
}

func newTestServer(t *testing.T, readOnly bool) (http.Handler, *fakeTypesense) {
	t.Helper()
	fake := &fakeTypesense{keys: map[string]*fakeKey{}}
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	cfg := &config.Config{
		SessionSecret: strings.Repeat("s", 32),
		SessionTTL:    config.Duration{Duration: time.Hour},
		Clusters:      []config.Cluster{{ID: "local", Name: "Local", URL: ts.URL, APIKey: instanceKey, Env: "dev", ReadOnly: readOnly}},
	}
	ui := fstest.MapFS{"200.html": {Data: []byte("<html>spa</html>")}}
	return New(cfg, ui, slog.New(slog.NewTextHandler(io.Discard, nil)), "test", nil, nil), fake
}

func do(h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// login signs in with a key and returns the headers of an authenticated write.
func login(t *testing.T, h http.Handler, key string) map[string]string {
	t.Helper()
	rec := do(h, "POST", "/api/login", fmt.Sprintf(`{"key":%q}`, key), xrw)
	cookies := rec.Result().Cookies()
	if rec.Code != 200 || len(cookies) != 1 {
		t.Fatalf("login with %s: %d %s", key[:4], rec.Code, rec.Body)
	}
	return map[string]string{"Cookie": cookies[0].Name + "=" + cookies[0].Value, "X-Requested-With": "galley"}
}

const viewerKey = "viewKeyValue00000000000000000000"

// xrw is the header the UI sends with every write.
var xrw = map[string]string{"X-Requested-With": "galley"}

func TestLoginNeedsTheUIHeader(t *testing.T) {
	h, _ := newTestServer(t, false)
	// A cross-site form cannot set the header: it must not replace the session.
	rec := do(h, "POST", "/api/login", fmt.Sprintf(`{"key":%q}`, instanceKey), map[string]string{"Content-Type": "text/plain"})
	if rec.Code != http.StatusForbidden || len(rec.Result().Cookies()) != 0 {
		t.Errorf("login without header: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/logout", "", nil); rec.Code != http.StatusForbidden {
		t.Errorf("logout without header: %d", rec.Code)
	}
}

func TestLoginIsRateLimited(t *testing.T) {
	loginFailDelay = 0
	t.Cleanup(func() { loginFailDelay = 500 * time.Millisecond })
	h, _ := newTestServer(t, false)
	for i := range maxFailedLogins {
		if rec := do(h, "POST", "/api/login", `{"key":"nope"}`, xrw); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	if rec := do(h, "POST", "/api/login", fmt.Sprintf(`{"key":%q}`, instanceKey), xrw); rec.Code != http.StatusTooManyRequests {
		t.Errorf("after %d failures: %d %s", maxFailedLogins, rec.Code, rec.Body)
	}
}

func TestProxyDropsKeyInQueryAndHiddenDotSegments(t *testing.T) {
	if got := withoutKeyParam("q=a&X-TYPESENSE-API-KEY=other&per_page=1"); strings.Contains(strings.ToLower(got), "api-key") || !strings.Contains(got, "per_page=1") {
		t.Errorf("query: %s", got)
	}
	if got := withoutKeyParam("filter_by=a%3A%3D1"); got != "filter_by=a%3A%3D1" {
		t.Errorf("untouched query changed: %s", got)
	}
	h, _ := newTestServer(t, false)
	auth := login(t, h, instanceKey)
	rec := do(h, "GET", "/api/clusters/local/ts/collections/x/documents/..%2F..%2Fkeys", "", auth)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("encoded dot segments: %d %s", rec.Code, rec.Body)
	}
}

func TestLoginRejectsUnknownKey(t *testing.T) {
	h, _ := newTestServer(t, false)
	rec := do(h, "POST", "/api/login", `{"key":"nope-not-a-key"}`, xrw)
	if rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/clusters", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("clusters without session: %d", rec.Code)
	}
}

func TestInstanceKeySignsInAsAdmin(t *testing.T) {
	h, fake := newTestServer(t, false)
	auth := login(t, h, instanceKey)

	rec := do(h, "GET", "/api/session", "", auth)
	var session struct {
		Authenticated bool         `json:"authenticated"`
		Identity      access.Owner `json:"identity"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &session)
	if !session.Authenticated || session.Identity.Kind != access.KindInstance {
		t.Fatalf("session: %s", rec.Body)
	}

	rec = do(h, "GET", "/api/clusters", "", auth)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"role":"admin"`) || !strings.Contains(rec.Body.String(), `"key_id":-1`) || strings.Contains(rec.Body.String(), instanceKey) {
		t.Fatalf("clusters: %d %s", rec.Code, rec.Body)
	}
	fake.takeCalls()
}

func TestForwardUsesTheUsersOwnKey(t *testing.T) {
	h, fake := newTestServer(t, false)
	fake.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
	auth := login(t, h, viewerKey)
	fake.takeCalls()

	rec := do(h, "GET", "/api/clusters/local/ts/collections/products/documents/search?q=dune", "", map[string]string{"Cookie": auth["Cookie"]})
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	want := "GET /collections/products/documents/search?q=dune key=" + viewerKey + " cookie="
	if calls := fake.takeCalls(); len(calls) != 1 || calls[0] != want {
		t.Fatalf("got %v, want %q", calls, want)
	}

	rec = do(h, "GET", "/api/session", "", auth)
	if !strings.Contains(rec.Body.String(), `"name":"alice@example.com"`) {
		t.Fatalf("identity: %s", rec.Body)
	}
}

func TestForbiddenActionIsA403AndKeepsTheSession(t *testing.T) {
	h, fake := newTestServer(t, false)
	fake.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
	auth := login(t, h, viewerKey)

	rec := do(h, "DELETE", "/api/clusters/local/ts/collections/products", "", auth)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "does not allow") {
		t.Fatalf("delete as viewer: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/clusters", "", auth); rec.Code != 200 {
		t.Fatalf("session lost after a forbidden action: %d", rec.Code)
	}
}

func TestRevokedKeyEndsTheSession(t *testing.T) {
	h, fake := newTestServer(t, false)
	fake.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
	auth := login(t, h, viewerKey)
	fake.remove(viewerKey)
	// As if the sign-in were more than recheckAfter ago.
	recheckAfter = 0
	t.Cleanup(func() { recheckAfter = 5 * time.Second })

	// The cached resolution still says the key works, but Typesense answers
	// 401: Galley checks the key again and finds it gone.
	if rec := do(h, "GET", "/api/clusters/local/ts/collections/products/documents/search?q=a", "", auth); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked key, first call: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/clusters", "", auth); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked key still signed in: %d", rec.Code)
	}
}

func TestTypesenseHiccupKeepsTheSession(t *testing.T) {
	h, fake := newTestServer(t, false)
	fake.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
	auth := login(t, h, viewerKey)
	resolutionTTL = 0 // every request checks the key again
	t.Cleanup(func() { resolutionTTL = time.Minute })

	fake.mu.Lock()
	fake.down = true
	fake.mu.Unlock()
	// The proxied 503 goes back as is; checking the key fails, but the grant found at sign-in stays.
	if rec := do(h, "GET", "/api/clusters/local/ts/collections", "", auth); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("while down: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/clusters", "", auth); rec.Code != http.StatusOK {
		t.Errorf("signed out by a hiccup: %d %s", rec.Code, rec.Body)
	}
}

func TestLoginProblems(t *testing.T) {
	cases := map[string]struct {
		setup func(f *fakeTypesense)
		want  string
	}{
		"ambiguous prefix": {func(f *fakeTypesense) {
			f.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
			f.add("viewOtherValue000000000000000000", "galley:user:bob@example.com", access.Roles[0].Actions, 0)
		}, "several keys share"},
		"expired": {func(f *fakeTypesense) {
			f.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, time.Now().Add(-time.Hour).Unix())
		}, "expired"},
		"no checkable permission": {func(f *fakeTypesense) {
			f.add(viewerKey, "galley:app:front", []string{"documents:search"}, 0)
		}, "no read permission"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h, fake := newTestServer(t, false)
			c.setup(fake)
			rec := do(h, "POST", "/api/login", fmt.Sprintf(`{"key":%q}`, viewerKey), xrw)
			if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), c.want) {
				t.Fatalf("got %d %s, want %q", rec.Code, rec.Body, c.want)
			}
		})
	}
}

func TestSamePrefixWrongKeyIsRejected(t *testing.T) {
	h, fake := newTestServer(t, false)
	fake.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
	rec := do(h, "POST", "/api/login", `{"key":"viewXXXXXXXXXXXXXXXXXXXXXXXXXXXX"}`, xrw)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("key with a known prefix but a wrong value signed in: %d", rec.Code)
	}
}

func TestTamperedCookieIsRejected(t *testing.T) {
	h, _ := newTestServer(t, false)
	auth := login(t, h, instanceKey)
	name, value, _ := strings.Cut(auth["Cookie"], "=")
	tampered := value[:len(value)-2] + "AA"
	if rec := do(h, "GET", "/api/clusters", "", map[string]string{"Cookie": name + "=" + tampered}); rec.Code != 401 {
		t.Fatalf("tampered cookie accepted: %d", rec.Code)
	}
}

func TestForwardKeepsEncodedDocumentID(t *testing.T) {
	h, fake := newTestServer(t, false)
	auth := login(t, h, instanceKey)
	fake.takeCalls()
	rec := do(h, "DELETE", "/api/clusters/local/ts/collections/products/documents/a%2Fb", "", auth)
	want := "DELETE /collections/products/documents/a%2Fb key=" + instanceKey + " cookie="
	if calls := fake.takeCalls(); rec.Code != 200 || len(calls) != 1 || calls[0] != want {
		t.Fatalf("status %d, got %v, want %q", rec.Code, calls, want)
	}
}

func TestForwardRejects(t *testing.T) {
	h, fake := newTestServer(t, true)
	auth := login(t, h, instanceKey)
	cookieOnly := map[string]string{"Cookie": auth["Cookie"]}
	fake.takeCalls()
	cases := map[string]struct {
		method, target string
		headers        map[string]string
	}{
		"unlisted endpoint":         {"POST", "/api/clusters/local/ts/operations/snapshot", auth},
		"write on read-only":        {"DELETE", "/api/clusters/local/ts/collections/products", auth},
		"encoded dot segment":       {"GET", "/api/clusters/local/ts/collections/%2E%2E/keys", cookieOnly},
		"unknown cluster":           {"GET", "/api/clusters/nope/ts/health", cookieOnly},
		"write without csrf header": {"POST", "/api/clusters/local/ts/multi_search", cookieOnly},
		"no session":                {"GET", "/api/clusters/local/ts/health", nil},
	}
	for name, c := range cases {
		if rec := do(h, c.method, c.target, "", c.headers); rec.Code < 400 {
			t.Errorf("%s: status %d", name, rec.Code)
		}
	}
	if calls := fake.takeCalls(); len(calls) != 0 {
		t.Fatalf("typesense was called: %v", calls)
	}
}

func TestReadOnlyAllowsSearch(t *testing.T) {
	h, fake := newTestServer(t, true)
	auth := login(t, h, instanceKey)
	fake.takeCalls()
	rec := do(h, "POST", "/api/clusters/local/ts/multi_search", "", auth)
	if calls := fake.takeCalls(); rec.Code != 200 || len(calls) != 1 {
		t.Fatalf("multi_search on read-only: %d %v", rec.Code, calls)
	}
}

func TestCreateKeyThenSignInWithIt(t *testing.T) {
	h, fake := newTestServer(t, false)
	auth := login(t, h, instanceKey)

	body := `{"kind":"user","name":"Bob@Example.com","clusters":[{"id":"local","role":"editor"}]}`
	rec := do(h, "POST", "/api/access/keys", body, auth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Value       string `json:"value"`
		Description string `json:"description"`
		Keys        []struct {
			Role string `json:"role"`
		} `json:"keys"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Value) != 32 || out.Description != "galley:user:bob@example.com" || len(out.Keys) != 1 || out.Keys[0].Role != "editor" {
		t.Fatalf("created: %s", rec.Body)
	}
	if out.Value[:4] == instanceKey[:4] {
		t.Fatalf("new key reuses the instance key prefix")
	}

	bob := login(t, h, out.Value)
	rec = do(h, "GET", "/api/clusters", "", bob)
	if !strings.Contains(rec.Body.String(), `"role":"editor"`) {
		t.Fatalf("bob's clusters: %s", rec.Body)
	}
	_ = fake
}

func TestCreateKeyIsDecidedByTypesense(t *testing.T) {
	h, fake := newTestServer(t, false)
	fake.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
	auth := login(t, h, viewerKey)

	rec := do(h, "POST", "/api/access/keys", `{"kind":"user","name":"eve@example.com","clusters":[{"id":"local","role":"admin"}]}`, auth)
	if rec.Code < 400 {
		t.Fatalf("a viewer created a key: %d %s", rec.Code, rec.Body)
	}
	for _, k := range fake.keys {
		if strings.Contains(k.Description, "eve") {
			t.Fatalf("key created anyway")
		}
	}
}

func TestCreateKeyValidation(t *testing.T) {
	h, _ := newTestServer(t, true)
	auth := login(t, h, instanceKey)
	cases := map[string]string{
		"bad email":        `{"kind":"user","name":"bob","clusters":[{"id":"local","role":"viewer"}]}`,
		"app role on user": `{"kind":"user","name":"bob@example.com","clusters":[{"id":"local","role":"search"}]}`,
		"no cluster":       `{"kind":"user","name":"bob@example.com","clusters":[]}`,
		"read-only":        `{"kind":"user","name":"bob@example.com","clusters":[{"id":"local","role":"viewer"}]}`,
		"past expiry":      `{"kind":"user","name":"bob@example.com","expires_at":1,"clusters":[{"id":"local","role":"viewer"}]}`,
	}
	for name, body := range cases {
		if rec := do(h, "POST", "/api/access/keys", body, auth); rec.Code < 400 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestSPAFallback(t *testing.T) {
	h, _ := newTestServer(t, false)
	rec := do(h, "GET", "/c/local/collections", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "spa") {
		t.Fatalf("fallback: %d %s", rec.Code, rec.Body)
	}
}

func TestNodesReadsEveryNodeWithTheUsersKey(t *testing.T) {
	fake := &fakeTypesense{keys: map[string]*fakeKey{}}
	a, b := httptest.NewServer(fake), httptest.NewServer(fake)
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)
	cfg := &config.Config{
		SessionSecret: strings.Repeat("s", 32),
		SessionTTL:    config.Duration{Duration: time.Hour},
		Clusters:      []config.Cluster{{ID: "prod", Name: "Prod", URL: a.URL, APIKey: instanceKey, Env: "prod", Nodes: []string{a.URL, b.URL, "http://127.0.0.1:1"}}},
	}
	h := New(cfg, fstest.MapFS{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "test", nil, nil)
	fake.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
	auth := login(t, h, viewerKey)
	fake.takeCalls()

	rec := do(h, "GET", "/api/clusters/prod/nodes", "", map[string]string{"Cookie": auth["Cookie"]})
	var nodes []nodeView
	if err := json.Unmarshal(rec.Body.Bytes(), &nodes); err != nil || rec.Code != 200 || len(nodes) != 3 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !nodes[0].Healthy || nodes[0].Error != "" || *nodes[0].State != 1 || nodes[0].Metrics["system_cpu1_active_percentage"] != "25.00" || nodes[1].Name != strings.TrimPrefix(b.URL, "http://") {
		t.Errorf("nodes: %+v", nodes[:2])
	}
	if nodes[2].Healthy || nodes[2].Error != "unreachable" {
		t.Errorf("down node: %+v", nodes[2])
	}
	calls := fake.takeCalls()
	if len(calls) != 8 {
		t.Errorf("calls: %v", calls)
	}
	for _, c := range calls {
		if !strings.Contains(c, "key="+viewerKey) {
			t.Errorf("not the user's key: %s", c)
		}
	}
}

func TestStatisticsAccess(t *testing.T) {
	h, fake := newTestServer(t, false)
	fake.add(viewerKey, "galley:user:alice@example.com", access.Roles[0].Actions, 0)
	fake.add("searchOnlyKeyValue00000000000000", "galley:app:docs", []string{"collections:list"}, 0)

	auth := login(t, h, viewerKey)
	rec := do(h, "GET", "/api/clusters/local/stats?from=0&to=3600", "", map[string]string{"Cookie": auth["Cookie"]})
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "GALLEY_DATA_DIR") {
		t.Errorf("statistics off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/session", "", auth); !strings.Contains(rec.Body.String(), `"statistics":false`) {
		t.Errorf("session: %s", rec.Body)
	}

	other := login(t, h, "searchOnlyKeyValue00000000000000")
	rec = do(h, "GET", "/api/clusters/local/stats?from=0&to=3600", "", map[string]string{"Cookie": other["Cookie"]})
	if rec.Code != http.StatusForbidden {
		t.Errorf("without stats.json:list: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/clusters/local/health", "", map[string]string{"Cookie": auth["Cookie"]}); rec.Code != http.StatusNotFound {
		t.Errorf("health, statistics off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/clusters/local/health", "", map[string]string{"Cookie": other["Cookie"]}); rec.Code != http.StatusForbidden {
		t.Errorf("health without stats.json:list: %d %s", rec.Code, rec.Body)
	}
}

func TestStatisticsValidatesTheRange(t *testing.T) {
	fake := &fakeTypesense{keys: map[string]*fakeKey{}}
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)
	cfg := &config.Config{
		SessionSecret: strings.Repeat("s", 32),
		SessionTTL:    config.Duration{Duration: time.Hour},
		Clusters:      []config.Cluster{{ID: "local", Name: "Local", URL: ts.URL, APIKey: instanceKey, Env: "dev"}},
	}
	store, err := stats.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := New(cfg, fstest.MapFS{}, logger, "test", stats.NewCollector(store, cfg.Clusters, 90, logger), nil)
	auth := map[string]string{"Cookie": login(t, h, instanceKey)["Cookie"]}

	now := time.Now().Unix()
	for target, want := range map[string]int{
		fmt.Sprintf("from=%d&to=%d&tz=Europe/Paris", now-3600, now): http.StatusOK,
		fmt.Sprintf("from=%d&to=%d", now-3600, now):                 http.StatusOK,
		fmt.Sprintf("from=%d&to=%d&tz=Mars/Base", now-3600, now):    http.StatusBadRequest,
		"from=9223372036854772207&to=9223372036854775807":           http.StatusBadRequest,
		"from=-7200&to=-3600":                                       http.StatusBadRequest,
		fmt.Sprintf("from=%d&to=%d", now-500*86400, now):            http.StatusBadRequest,
	} {
		if rec := do(h, "GET", "/api/clusters/local/stats?"+target, "", auth); rec.Code != want {
			t.Errorf("%s: %d %s", target, rec.Code, rec.Body)
		}
	}
	if rec := do(h, "GET", "/api/clusters/local/health", "", auth); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"unknown"`) {
		t.Errorf("health before any reading: %d %s", rec.Code, rec.Body)
	}
}
