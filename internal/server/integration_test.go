//go:build integration

// Integration tests: Galley's real HTTP handler in front of a real Typesense.
//
// They catch what the fake Typesense of the other tests cannot: an API that
// changed between Typesense versions, an allowlist entry that no longer matches
// a real path, and permissions as Typesense really enforces them.
//
// Run them with `make test-integration`, which starts a throwaway Typesense, or
// against your own instance:
//
//	TYPESENSE_URL=http://localhost:8108 TYPESENSE_API_KEY=<admin key> go test -tags integration ./internal/server/
//
// Every test creates its own collections, keys and settings under random names
// and deletes them when it ends, so the suite can share an instance with other
// data and runs in any order. Use a test instance all the same.
package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/activity"
	"github.com/XHR-CONSULTING/galley/internal/config"
)

const itCluster = "it"

// typesenseEnv returns the Typesense the tests run against, and skips the test when none is set.
func typesenseEnv(t *testing.T) (url, key string) {
	t.Helper()
	url, key = strings.TrimRight(os.Getenv("TYPESENSE_URL"), "/"), os.Getenv("TYPESENSE_API_KEY")
	if url == "" || key == "" {
		t.Skip("set TYPESENSE_URL and TYPESENSE_API_KEY (an admin key) to run the integration tests")
	}
	return url, key
}

// newIntegrationServer builds Galley with one cluster, the real Typesense, and the activity log on.
func newIntegrationServer(t *testing.T, readOnly bool) http.Handler {
	t.Helper()
	url, key := typesenseEnv(t)
	cfg := &config.Config{
		SessionSecret: strings.Repeat("s", 32),
		SessionTTL:    config.Duration{Duration: time.Hour},
		Clusters:      []config.Cluster{{ID: itCluster, Name: "Integration", URL: url, APIKey: key, Env: "dev", ReadOnly: readOnly}},
		DataDir:       t.TempDir(),
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := activity.NewStore(cfg.DataDir, 30, logger)
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, fstest.MapFS{}, logger, "test", nil, store)
}

// unique returns a name no other test run uses.
func unique(kind string) string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return "galley_it_" + kind + "_" + hex.EncodeToString(b)
}

// admin calls Typesense directly with the admin key, to set up and clean up behind Galley's back.
func admin(t *testing.T, method, path, body string) (int, string) {
	t.Helper()
	url, key := typesenseEnv(t)
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-TYPESENSE-API-KEY", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// cleanup deletes a resource with the admin key when the test ends. Not found is fine: the test may have deleted it
// (Typesense answers 400 "Rule not found" for an analytics rule, 404 for the rest).
func cleanup(t *testing.T, path string) {
	t.Helper()
	t.Cleanup(func() {
		status, body := admin(t, "DELETE", path, "")
		if status != 200 && status != 404 && !strings.Contains(strings.ToLower(body), "not found") {
			t.Errorf("cleanup of %s: %d %s", path, status, body)
		}
	})
}

// ts is the Galley URL of a Typesense path.
func ts(path string) string { return "/api/clusters/" + itCluster + "/ts" + path }

func with(auth map[string]string, extra map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range auth {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// expect fails the test when the answer's status is not the one wanted, and returns its body.
func expect(t *testing.T, h http.Handler, method, target, body string, headers map[string]string, status int) string {
	t.Helper()
	rec := do(h, method, target, body, headers)
	if rec.Code != status {
		t.Fatalf("%s %s: got %d, want %d: %s", method, target, rec.Code, status, rec.Body)
	}
	return rec.Body.String()
}

// createCollection creates a books collection through Galley and deletes it when the test ends.
func createCollection(t *testing.T, h http.Handler, auth map[string]string) string {
	t.Helper()
	name := unique("books")
	cleanup(t, "/collections/"+name)
	schema := fmt.Sprintf(`{"name":%q,"fields":[{"name":"title","type":"string"},{"name":"author","type":"string","facet":true},{"name":"year","type":"int32"}],"default_sorting_field":"year"}`, name)
	expect(t, h, "POST", ts("/collections"), schema, auth, http.StatusCreated)
	return name
}

const books = `{"id":"1","title":"Dune","author":"Frank Herbert","year":1965}
{"id":"2","title":"Foundation","author":"Isaac Asimov","year":1951}
{"id":"3","title":"Hyperion","author":"Dan Simmons","year":1989}
{"id":"sci/fi","title":"Neuromancer","author":"William Gibson","year":1984}`

// importBooks imports the books as JSONL through Galley, the way the Import dialog does.
func importBooks(t *testing.T, h http.Handler, auth map[string]string, collection string) {
	t.Helper()
	body := expect(t, h, "POST", ts("/collections/"+collection+"/documents/import?action=create"), books,
		with(auth, map[string]string{"Content-Type": "text/plain"}), http.StatusOK)
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) != 4 {
		t.Fatalf("import answered %d lines: %s", len(lines), body)
	}
	for _, l := range lines {
		if !strings.Contains(l, `"success":true`) {
			t.Fatalf("import line failed: %s", l)
		}
	}
}

// createKey creates a key through Galley's Access page and revokes it when the test ends.
func createKey(t *testing.T, h http.Handler, auth map[string]string, kind, name, role string) (value string, id int64) {
	t.Helper()
	body := fmt.Sprintf(`{"kind":%q,"name":%q,"clusters":[{"id":%q,"role":%q}]}`, kind, name, itCluster, role)
	raw := expect(t, h, "POST", "/api/access/keys", body, auth, http.StatusCreated)
	var out struct {
		Value       string `json:"value"`
		Description string `json:"description"`
		Keys        []struct {
			ID   int64  `json:"id"`
			Role string `json:"role"`
		} `json:"keys"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || len(out.Keys) != 1 {
		t.Fatalf("created key: %s", raw)
	}
	cleanup(t, "/keys/"+strconv.FormatInt(out.Keys[0].ID, 10))
	if out.Keys[0].Role != role {
		t.Errorf("created key has role %q, want %q", out.Keys[0].Role, role)
	}
	return out.Value, out.Keys[0].ID
}

func searchHits(t *testing.T, body string) []string {
	t.Helper()
	var res struct {
		Found int `json:"found"`
		Hits  []struct {
			Document struct {
				ID string `json:"id"`
			} `json:"document"`
		} `json:"hits"`
	}
	if err := json.Unmarshal([]byte(body), &res); err != nil {
		t.Fatalf("search answer: %v: %s", err, body)
	}
	var ids []string
	for _, h := range res.Hits {
		ids = append(ids, h.Document.ID)
	}
	return ids
}

func TestIntegrationAdminKeySignsInAsInstance(t *testing.T) {
	h := newIntegrationServer(t, false)
	auth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))

	body := expect(t, h, "GET", "/api/session", "", auth, http.StatusOK)
	if !strings.Contains(body, `"authenticated":true`) || !strings.Contains(body, `"kind":"instance"`) {
		t.Errorf("session: %s", body)
	}
	body = expect(t, h, "GET", "/api/clusters", "", auth, http.StatusOK)
	if !strings.Contains(body, `"role":"admin"`) || strings.Contains(body, os.Getenv("TYPESENSE_API_KEY")) {
		t.Errorf("clusters: %s", body)
	}
}

func TestIntegrationPersonKeyCreatedThroughGalley(t *testing.T) {
	h := newIntegrationServer(t, false)
	adminAuth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	email := unique("alice") + "@Example.com"
	value, id := createKey(t, h, adminAuth, "user", email, "viewer")

	// Typesense keeps the owner in the description, lowercased, and only the prefix of the value.
	status, raw := admin(t, "GET", "/keys/"+strconv.FormatInt(id, 10), "")
	var k tsKey
	if status != 200 || json.Unmarshal([]byte(raw), &k) != nil {
		t.Fatalf("key in Typesense: %d %s", status, raw)
	}
	if k.Description != "galley:user:"+strings.ToLower(email) || k.ValuePrefix != value[:4] || strings.Contains(raw, value) {
		t.Errorf("key in Typesense: %s", raw)
	}

	alice := login(t, h, value)
	body := expect(t, h, "GET", "/api/session", "", alice, http.StatusOK)
	if !strings.Contains(body, `"kind":"user"`) || !strings.Contains(body, strings.ToLower(email)) {
		t.Errorf("alice's session: %s", body)
	}
	body = expect(t, h, "GET", "/api/clusters", "", alice, http.StatusOK)
	if !strings.Contains(body, `"role":"viewer"`) || !strings.Contains(body, fmt.Sprintf(`"key_id":%d`, id)) {
		t.Errorf("alice's clusters: %s", body)
	}
	// The Overview reads every node with the person's own key.
	body = expect(t, h, "GET", "/api/clusters/"+itCluster+"/nodes", "", alice, http.StatusOK)
	var nodes []nodeView
	if err := json.Unmarshal([]byte(body), &nodes); err != nil || len(nodes) != 1 || !nodes[0].Healthy || nodes[0].Version == "" || nodes[0].Error != "" {
		t.Errorf("nodes: %s", body)
	}
}

func TestIntegrationViewerReadsButCannotWrite(t *testing.T) {
	h := newIntegrationServer(t, false)
	adminAuth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	coll := createCollection(t, h, adminAuth)
	importBooks(t, h, adminAuth, coll)
	value, _ := createKey(t, h, adminAuth, "user", unique("viewer")+"@example.com", "viewer")
	viewer := login(t, h, value)
	read := map[string]string{"Cookie": viewer["Cookie"]}

	body := expect(t, h, "GET", ts("/collections/"+coll+"/documents/search?q=dune&query_by=title"), "", read, http.StatusOK)
	if ids := searchHits(t, body); len(ids) != 1 || ids[0] != "1" {
		t.Errorf("search: %v", ids)
	}
	expect(t, h, "GET", ts("/collections/"+coll+"/documents/1"), "", read, http.StatusOK)
	expect(t, h, "GET", ts("/collections/"+coll+"/documents/export"), "", read, http.StatusOK)

	// Galley lets these through (they are on the allowlist): Typesense refuses them, and Galley says so as a 403.
	refused := []struct{ method, path, body string }{
		{"DELETE", "/collections/" + coll + "/documents/1", ""},
		{"POST", "/collections/" + coll + "/documents", `{"id":"9","title":"Solaris","author":"Stanislaw Lem","year":1961}`},
		{"PATCH", "/collections/" + coll + "/documents/1", `{"year":1966}`},
		{"DELETE", "/collections/" + coll, ""},
		{"GET", "/keys", ""},
	}
	for _, c := range refused {
		body := expect(t, h, c.method, ts(c.path), c.body, viewer, http.StatusForbidden)
		if !strings.Contains(body, "does not allow") {
			t.Errorf("%s %s: %s", c.method, c.path, body)
		}
	}
	// Refusals do not end the session, and nothing changed.
	expect(t, h, "GET", "/api/clusters", "", viewer, http.StatusOK)
	if status, raw := admin(t, "GET", "/collections/"+coll+"/documents/1", ""); status != 200 || !strings.Contains(raw, `"year":1965`) {
		t.Errorf("document after refused writes: %d %s", status, raw)
	}
	// A viewer cannot create keys either: Typesense decides, with the viewer's own key.
	rec := do(h, "POST", "/api/access/keys", `{"kind":"user","name":"mallory@example.com","clusters":[{"id":"it","role":"admin"}]}`, viewer)
	if rec.Code < 400 {
		t.Errorf("viewer created a key: %d %s", rec.Code, rec.Body)
	}
}

func TestIntegrationEditorWritesDocuments(t *testing.T) {
	h := newIntegrationServer(t, false)
	adminAuth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	coll := createCollection(t, h, adminAuth)
	email := unique("editor") + "@example.com"
	value, _ := createKey(t, h, adminAuth, "user", email, "editor")
	editor := login(t, h, value)

	importBooks(t, h, editor, coll)
	expect(t, h, "POST", ts("/collections/"+coll+"/documents"), `{"id":"9","title":"Solaris","author":"Stanislaw Lem","year":1961}`, editor, http.StatusCreated)
	expect(t, h, "PATCH", ts("/collections/"+coll+"/documents/1"), `{"year":1966}`, editor, http.StatusOK)
	// A document id holding a "/" stays one path segment, all the way to Typesense.
	body := expect(t, h, "GET", ts("/collections/"+coll+"/documents/sci%2Ffi"), "", editor, http.StatusOK)
	if !strings.Contains(body, "Neuromancer") {
		t.Errorf("document sci/fi: %s", body)
	}
	expect(t, h, "DELETE", ts("/collections/"+coll+"/documents/sci%2Ffi"), "", editor, http.StatusOK)
	expect(t, h, "DELETE", ts("/collections/"+coll+"/documents/9"), "", editor, http.StatusOK)

	// An editor cannot drop the collection.
	expect(t, h, "DELETE", ts("/collections/"+coll), "", editor, http.StatusForbidden)

	status, raw := admin(t, "GET", "/collections/"+coll, "")
	if status != 200 || !strings.Contains(raw, `"num_documents":3`) {
		t.Errorf("collection after the editor's writes: %d %s", status, raw)
	}
	if _, raw := admin(t, "GET", "/collections/"+coll+"/documents/1", ""); !strings.Contains(raw, `"year":1966`) {
		t.Errorf("patched document: %s", raw)
	}

	// Every write is in the activity log, under the editor's name, without the imported documents.
	body = expect(t, h, "GET", "/api/clusters/"+itCluster+"/activity?limit=50", "", adminAuth, http.StatusOK)
	var res activity.Result
	if err := json.Unmarshal([]byte(body), &res); err != nil {
		t.Fatalf("activity: %v: %s", err, body)
	}
	var mine []string
	for _, e := range res.Entries {
		if e.Who == "user:"+email {
			mine = append(mine, fmt.Sprintf("%s %s %d", e.Method, e.Path, e.Status))
			if e.Path == "/collections/"+coll+"/documents/import" && e.Body != "" {
				t.Errorf("the import's documents are in the activity log: %q", e.Body)
			}
		}
	}
	want := []string{
		"DELETE /collections/" + coll + " 403",
		"DELETE /collections/" + coll + "/documents/9 200",
		"DELETE /collections/" + coll + "/documents/sci%2Ffi 200",
		"PATCH /collections/" + coll + "/documents/1 200",
		"POST /collections/" + coll + "/documents 201",
		"POST /collections/" + coll + "/documents/import 200",
		"LOGIN  200",
	}
	// Sorted: two writes in the same millisecond may come in either order.
	slices.Sort(mine)
	slices.Sort(want)
	if strings.Join(mine, "\n") != strings.Join(want, "\n") {
		t.Errorf("activity of the editor:\n%s\nwant:\n%s", strings.Join(mine, "\n"), strings.Join(want, "\n"))
	}
}

func TestIntegrationCuratorTunesRelevanceButNotDocuments(t *testing.T) {
	h := newIntegrationServer(t, false)
	adminAuth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	coll := createCollection(t, h, adminAuth)
	value, _ := createKey(t, h, adminAuth, "user", unique("curator")+"@example.com", "curator")
	curator := login(t, h, value)

	set := unique("syn")
	cleanup(t, "/synonym_sets/"+set)
	expect(t, h, "PUT", ts("/synonym_sets/"+set), `{"items":[{"id":"scifi","synonyms":["sci-fi","science fiction"]}]}`, curator, http.StatusOK)
	preset := unique("preset")
	cleanup(t, "/presets/"+preset)
	expect(t, h, "PUT", ts("/presets/"+preset), `{"value":{"q":"*","query_by":"title"}}`, curator, http.StatusOK)

	expect(t, h, "POST", ts("/collections/"+coll+"/documents"), `{"id":"9","title":"Solaris","author":"Stanislaw Lem","year":1961}`, curator, http.StatusForbidden)
	expect(t, h, "PUT", ts("/aliases/"+unique("alias")), `{"collection_name":"`+coll+`"}`, curator, http.StatusForbidden)
}

func TestIntegrationCollectionImportAndSearch(t *testing.T) {
	h := newIntegrationServer(t, false)
	auth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	coll := createCollection(t, h, auth)
	importBooks(t, h, auth, coll)

	body := expect(t, h, "GET", ts("/collections/"+coll), "", auth, http.StatusOK)
	if !strings.Contains(body, `"num_documents":4`) {
		t.Errorf("collection: %s", body)
	}
	body = expect(t, h, "GET", ts("/collections/"+coll+"/documents/search?q=asimov&query_by=title,author"), "", auth, http.StatusOK)
	if ids := searchHits(t, body); len(ids) != 1 || ids[0] != "2" {
		t.Errorf("search: %v", ids)
	}
	body = expect(t, h, "GET", ts("/collections/"+coll+"/documents/search?q=*&filter_by=year:>1980&sort_by=year:asc"), "", auth, http.StatusOK)
	if ids := searchHits(t, body); strings.Join(ids, ",") != "sci/fi,3" {
		t.Errorf("filtered search: %v", ids)
	}
	ms := fmt.Sprintf(`{"searches":[{"collection":%q,"q":"dune","query_by":"title"},{"collection":%q,"q":"*","facet_by":"author"}]}`, coll, coll)
	body = expect(t, h, "POST", ts("/multi_search"), ms, auth, http.StatusOK)
	var multi struct {
		Results []struct {
			Found  int   `json:"found"`
			Facets []any `json:"facet_counts"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(body), &multi); err != nil || len(multi.Results) != 2 || multi.Results[0].Found != 1 || len(multi.Results[1].Facets) != 1 {
		t.Errorf("multi_search: %s", body)
	}
	body = expect(t, h, "GET", ts("/collections/"+coll+"/documents/export"), "", auth, http.StatusOK)
	if n := len(strings.Split(strings.TrimSpace(body), "\n")); n != 4 {
		t.Errorf("export: %d lines", n)
	}
	expect(t, h, "PATCH", ts("/collections/"+coll), `{"fields":[{"name":"pages","type":"int32","optional":true}]}`, auth, http.StatusOK)

	// Deleting documents needs a filter: a truncate goes through deleting the collection.
	expect(t, h, "DELETE", ts("/collections/"+coll+"/documents"), "", auth, http.StatusForbidden)
	expect(t, h, "DELETE", ts("/collections/"+coll+"/documents?truncate=true"), "", auth, http.StatusForbidden)
	body = expect(t, h, "DELETE", ts("/collections/"+coll+"/documents?filter_by=year:<1960"), "", auth, http.StatusOK)
	if !strings.Contains(body, `"num_deleted":1`) {
		t.Errorf("delete by filter: %s", body)
	}

	expect(t, h, "DELETE", ts("/collections/"+coll), "", auth, http.StatusOK)
	if status, _ := admin(t, "GET", "/collections/"+coll, ""); status != 404 {
		t.Errorf("collection still there after delete: %d", status)
	}
}

func TestIntegrationAliasSwitch(t *testing.T) {
	h := newIntegrationServer(t, false)
	adminAuth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	v1, v2 := createCollection(t, h, adminAuth), createCollection(t, h, adminAuth)
	expect(t, h, "POST", ts("/collections/"+v1+"/documents"), `{"id":"1","title":"Old edition","author":"A","year":1990}`, adminAuth, http.StatusCreated)
	expect(t, h, "POST", ts("/collections/"+v2+"/documents"), `{"id":"1","title":"New edition","author":"A","year":2020}`, adminAuth, http.StatusCreated)

	// An editor switches the alias, as after a reindex.
	value, _ := createKey(t, h, adminAuth, "user", unique("editor")+"@example.com", "editor")
	editor := login(t, h, value)
	alias := unique("alias")
	cleanup(t, "/aliases/"+alias)

	search := ts("/collections/" + alias + "/documents/search?q=*")
	expect(t, h, "PUT", ts("/aliases/"+alias), `{"collection_name":"`+v1+`"}`, editor, http.StatusOK)
	if body := expect(t, h, "GET", search, "", editor, http.StatusOK); !strings.Contains(body, "Old edition") {
		t.Errorf("search through the alias before the switch: %s", body)
	}
	expect(t, h, "PUT", ts("/aliases/"+alias), `{"collection_name":"`+v2+`"}`, editor, http.StatusOK)
	if body := expect(t, h, "GET", search, "", editor, http.StatusOK); !strings.Contains(body, "New edition") {
		t.Errorf("search through the alias after the switch: %s", body)
	}
	if body := expect(t, h, "GET", ts("/aliases/"+alias), "", editor, http.StatusOK); !strings.Contains(body, `"collection_name":"`+v2+`"`) {
		t.Errorf("alias: %s", body)
	}
	// The editor role has aliases:upsert, not aliases:delete.
	expect(t, h, "DELETE", ts("/aliases/"+alias), "", editor, http.StatusForbidden)
	expect(t, h, "DELETE", ts("/aliases/"+alias), "", adminAuth, http.StatusOK)
}

func TestIntegrationReadOnlyClusterRefusesWritesEvenToTheAdminKey(t *testing.T) {
	// The collection is created behind Galley's back: the cluster is read-only for Galley.
	coll := unique("books")
	typesenseEnv(t)
	cleanup(t, "/collections/"+coll)
	if status, body := admin(t, "POST", "/collections", `{"name":"`+coll+`","fields":[{"name":"title","type":"string"}]}`); status != 201 {
		t.Fatalf("create collection: %d %s", status, body)
	}
	if status, body := admin(t, "POST", "/collections/"+coll+"/documents", `{"id":"1","title":"Dune"}`); status != 201 {
		t.Fatalf("create document: %d %s", status, body)
	}

	h := newIntegrationServer(t, true)
	auth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	body := expect(t, h, "GET", "/api/clusters", "", auth, http.StatusOK)
	if !strings.Contains(body, `"read_only":true`) {
		t.Errorf("clusters: %s", body)
	}
	// Reads, multi_search included, go through.
	if body := expect(t, h, "GET", ts("/collections/"+coll+"/documents/search?q=dune&query_by=title"), "", auth, http.StatusOK); len(searchHits(t, body)) != 1 {
		t.Errorf("search: %s", body)
	}
	expect(t, h, "POST", ts("/multi_search"), `{"searches":[{"collection":"`+coll+`","q":"*"}]}`, auth, http.StatusOK)

	for _, c := range []struct{ method, path, body string }{
		{"POST", "/collections/" + coll + "/documents", `{"id":"2","title":"Foundation"}`},
		{"DELETE", "/collections/" + coll + "/documents/1", ""},
		{"DELETE", "/collections/" + coll, ""},
		{"PUT", "/aliases/" + unique("alias"), `{"collection_name":"` + coll + `"}`},
	} {
		if body := expect(t, h, c.method, ts(c.path), c.body, auth, http.StatusForbidden); !strings.Contains(body, "read-only") {
			t.Errorf("%s %s: %s", c.method, c.path, body)
		}
	}
	expect(t, h, "POST", "/api/access/keys", `{"kind":"user","name":"bob@example.com","clusters":[{"id":"it","role":"viewer"}]}`, auth, http.StatusForbidden)

	if status, raw := admin(t, "GET", "/collections/"+coll, ""); status != 200 || !strings.Contains(raw, `"num_documents":1`) {
		t.Errorf("collection after refused writes: %d %s", status, raw)
	}
}

func TestIntegrationRevokedKeyEndsTheSession(t *testing.T) {
	h := newIntegrationServer(t, false)
	adminAuth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	coll := createCollection(t, h, adminAuth)
	value, id := createKey(t, h, adminAuth, "user", unique("leaver")+"@example.com", "viewer")
	viewer := login(t, h, value)
	search := ts("/collections/" + coll + "/documents/search?q=*")
	expect(t, h, "GET", search, "", viewer, http.StatusOK)

	// Revoked from the Access page, which deletes the key with the admin's own key.
	expect(t, h, "DELETE", ts("/keys/"+strconv.FormatInt(id, 10)), "", adminAuth, http.StatusOK)

	// As if the sign-in were more than recheckAfter ago: the next 401 makes Galley check the key again.
	recheckAfter = 0
	t.Cleanup(func() { recheckAfter = 5 * time.Second })
	if body := expect(t, h, "GET", search, "", viewer, http.StatusUnauthorized); !strings.Contains(body, "no longer valid") {
		t.Errorf("search with a revoked key: %s", body)
	}
	expect(t, h, "GET", "/api/clusters", "", viewer, http.StatusUnauthorized)
	if rec := do(h, "POST", "/api/login", fmt.Sprintf(`{"key":%q}`, value), xrw); rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) != 0 {
		t.Errorf("sign-in with a revoked key: %d %s", rec.Code, rec.Body)
	}
}

func TestIntegrationApplicationKeys(t *testing.T) {
	h := newIntegrationServer(t, false)
	adminAuth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	coll := createCollection(t, h, adminAuth)

	// Application keys only hold documents actions: none of them is a read Galley can check a key with, so they
	// are for applications, not for signing in to Galley.
	indexer, _ := createKey(t, h, adminAuth, "app", unique("indexer"), "indexing")
	search, _ := createKey(t, h, adminAuth, "app", unique("front"), "search")
	for _, key := range []string{indexer, search} {
		rec := do(h, "POST", "/api/login", fmt.Sprintf(`{"key":%q}`, key), xrw)
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "no read permission") {
			t.Errorf("sign-in with an application key: %d %s", rec.Code, rec.Body)
		}
	}

	// The key itself works against Typesense, as it would in the application.
	url, _ := typesenseEnv(t)
	req, _ := http.NewRequest("GET", url+"/collections/"+coll+"/documents/search?q=*", nil)
	req.Header.Set("X-TYPESENSE-API-KEY", search)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("search with the search-only key: %d", resp.StatusCode)
	}
}

// Every route of the allowlist must match a real Typesense path that answers.
// A Typesense upgrade that moves or renames an endpoint fails here.
func TestIntegrationAllowlistMatchesRealEndpoints(t *testing.T) {
	h := newIntegrationServer(t, false)
	auth := login(t, h, os.Getenv("TYPESENSE_API_KEY"))
	coll := createCollection(t, h, auth)
	importBooks(t, h, auth, coll)
	popular := unique("popular")
	cleanup(t, "/collections/"+popular)
	expect(t, h, "POST", ts("/collections"), `{"name":"`+popular+`","fields":[{"name":"q","type":"string"},{"name":"count","type":"int32"}]}`, auth, http.StatusCreated)

	alias, syn, cur, preset, stop, rule, dict := unique("alias"), unique("syn"), unique("cur"), unique("preset"), unique("stop"), unique("rule"), unique("dict")
	for _, p := range []string{"/aliases/" + alias, "/synonym_sets/" + syn, "/curation_sets/" + cur, "/presets/" + preset, "/stopwords/" + stop, "/analytics/rules/" + rule, "/stemming/dictionaries/" + dict} {
		cleanup(t, p)
	}
	ruleBody := func(limit int) string {
		return fmt.Sprintf(`{"name":%q,"type":"popular_queries","collection":%q,"event_type":"search","params":{"destination_collection":%q,"limit":%d}}`, rule, coll, popular, limit)
	}
	_, keyID := createKey(t, h, auth, "user", unique("someone")+"@example.com", "viewer")

	steps := []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/health", "", 200},
		{"GET", "/debug", "", 200},
		{"GET", "/metrics.json", "", 200},
		{"GET", "/stats.json", "", 200},
		{"GET", "/collections", "", 200},
		{"GET", "/collections/" + coll, "", 200},
		{"GET", "/collections/" + coll + "/documents/1", "", 200},

		{"PUT", "/aliases/" + alias, `{"collection_name":"` + coll + `"}`, 200},
		{"GET", "/aliases", "", 200},
		{"GET", "/aliases/" + alias, "", 200},

		{"PUT", "/synonym_sets/" + syn, `{"items":[{"id":"scifi","synonyms":["sci-fi","science fiction"]}]}`, 200},
		{"GET", "/synonym_sets", "", 200},
		{"GET", "/synonym_sets/" + syn, "", 200},
		{"GET", "/synonym_sets/" + syn + "/items", "", 200},
		{"GET", "/synonym_sets/" + syn + "/items/scifi", "", 200},
		{"PUT", "/synonym_sets/" + syn + "/items/cyber", `{"synonyms":["cyberpunk","cyber punk"]}`, 200},
		{"DELETE", "/synonym_sets/" + syn + "/items/cyber", "", 200},

		{"PUT", "/curation_sets/" + cur, `{"items":[{"id":"pin-dune","rule":{"query":"dune","match":"exact"},"includes":[{"id":"1","position":1}]}]}`, 200},
		{"GET", "/curation_sets", "", 200},
		{"GET", "/curation_sets/" + cur, "", 200},
		{"GET", "/curation_sets/" + cur + "/items", "", 200},
		{"GET", "/curation_sets/" + cur + "/items/pin-dune", "", 200},

		{"PUT", "/presets/" + preset, `{"value":{"q":"*","query_by":"title"}}`, 200},
		{"GET", "/presets", "", 200},
		{"GET", "/presets/" + preset, "", 200},

		{"PUT", "/stopwords/" + stop, `{"stopwords":["the","a"],"locale":"en"}`, 200},
		{"GET", "/stopwords", "", 200},
		{"GET", "/stopwords/" + stop, "", 200},

		{"POST", "/analytics/rules", ruleBody(100), 200},
		{"PUT", "/analytics/rules/" + rule, ruleBody(50), 200},
		{"GET", "/analytics/rules", "", 200},
		{"GET", "/analytics/rules/" + rule, "", 200},
		{"GET", "/analytics/status", "", 200},
		{"POST", "/analytics/flush", "", 200},

		{"POST", "/stemming/dictionaries/import?id=" + dict, `{"word":"people","root":"person"}`, 200},
		{"GET", "/stemming/dictionaries", "", 200},
		{"GET", "/stemming/dictionaries/" + dict, "", 200},

		{"GET", "/keys", "", 200},
		{"GET", "/keys/" + strconv.FormatInt(keyID, 10), "", 200},

		{"DELETE", "/stemming/dictionaries/" + dict, "", 200},
		{"DELETE", "/analytics/rules/" + rule, "", 200},
		{"DELETE", "/stopwords/" + stop, "", 200},
		{"DELETE", "/presets/" + preset, "", 200},
		{"DELETE", "/curation_sets/" + cur, "", 200},
		{"DELETE", "/synonym_sets/" + syn, "", 200},
		{"DELETE", "/aliases/" + alias, "", 200},
		{"DELETE", "/keys/" + strconv.FormatInt(keyID, 10), "", 200},
	}
	for _, s := range steps {
		rec := do(h, s.method, ts(s.path), s.body, auth)
		if rec.Code != s.status {
			t.Errorf("%s %s: got %d, want %d: %s", s.method, s.path, rec.Code, s.status, rec.Body)
		}
	}

	// And what is not on the allowlist never reaches Typesense, even with the admin key.
	for _, c := range []struct{ method, path string }{
		{"POST", "/operations/snapshot?snapshot_path=/tmp/x"},
		{"POST", "/operations/vote"},
		{"GET", "/conversations/models"},
		{"POST", "/collections/" + coll + "/documents/search"},
	} {
		if body := expect(t, h, c.method, ts(c.path), "", auth, http.StatusForbidden); !strings.Contains(body, "not allowed through Galley") {
			t.Errorf("%s %s: %s", c.method, c.path, body)
		}
	}
}
