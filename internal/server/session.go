package server

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/access"
)

// The session cookie carries the user's Typesense key, encrypted with a key
// derived from session_secret, so that sessions survive restarts and work
// across replicas without any server-side store.
type sessionData struct {
	Key     string `json:"k"`
	Expires int64  `json:"e"`
}

func newCipher(secret string) cipher.AEAD {
	sum := sha256.Sum256([]byte("galley-session:" + secret))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return aead
}

func (s *Server) seal(d sessionData) string {
	plain, _ := json.Marshal(d)
	nonce := make([]byte, s.aead.NonceSize())
	_, _ = rand.Read(nonce)
	return base64.RawURLEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, nil))
}

func (s *Server) open(value string) (sessionData, bool) {
	var d sessionData
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) < s.aead.NonceSize() {
		return d, false
	}
	plain, err := s.aead.Open(nil, raw[:s.aead.NonceSize()], raw[s.aead.NonceSize():], nil)
	if err != nil || json.Unmarshal(plain, &d) != nil || d.Key == "" {
		return d, false
	}
	return d, time.Now().Unix() < d.Expires
}

// grant is what one key may do on one cluster.
type grant struct {
	KeyID       int64
	Owner       access.Owner
	Actions     []string
	Collections []string
	ExpiresAt   int64
}

// resolution is what Galley found out about a key on every cluster.
type resolution struct {
	grants   map[string]*grant // cluster id -> grant, only where the key works
	problems map[string]string // cluster id -> why the key could not be used there
	// unchecked lists the clusters Galley could not check the key on (Typesense
	// unreachable, /keys failing): a grant found earlier is kept for them.
	unchecked map[string]bool
	at        time.Time
}

func (r *resolution) owner() access.Owner {
	var fallback *access.Owner
	// Sorted so that the owner is the same on every call.
	for _, id := range slices.Sorted(maps.Keys(r.grants)) {
		g := r.grants[id]
		if g.Owner.Kind != access.KindInstance {
			return g.Owner
		}
		fallback = &g.Owner
	}
	if fallback != nil {
		return *fallback
	}
	return access.Owner{Kind: access.KindUnknown}
}

// Probes let Galley check that a key is valid with a cheap read the key is
// allowed to make. Typesense answers 401 for an invalid key as well as for a
// valid key used outside its actions, so the probe must be one the key permits.
var probes = []struct{ action, path string }{
	{"collections:list", "/collections?limit=1&exclude_fields=fields"},
	{"debug:list", "/debug"},
	{"metrics.json:list", "/metrics.json"},
	{"stats.json:list", "/stats.json"},
	{"aliases:list", "/aliases"},
	{"keys:list", "/keys"},
	{"stopwords:list", "/stopwords"},
	{"presets:list", "/presets"},
	{"synonym_sets:list", "/synonym_sets"},
	{"curation_sets:list", "/curation_sets"},
}

type tsKey struct {
	ID          int64    `json:"id"`
	Description string   `json:"description"`
	Actions     []string `json:"actions"`
	Collections []string `json:"collections"`
	ValuePrefix string   `json:"value_prefix"`
	ExpiresAt   int64    `json:"expires_at"`
}

// How long a resolution is kept to fall back on while a cluster cannot be checked.
const resolutionKeep = time.Hour

var (
	// How long a key is trusted without checking it again.
	resolutionTTL = time.Minute
	// After a 401 from Typesense, a check younger than this is reused.
	recheckAfter = 5 * time.Second
)

type resolver struct {
	clusters []*cluster
	client   *http.Client
	mu       sync.Mutex
	cache    map[[32]byte]*resolution
}

func (rv *resolver) store(key string, r *resolution) {
	h := sha256.Sum256([]byte(key))
	rv.mu.Lock()
	defer rv.mu.Unlock()
	for k, v := range rv.cache {
		if time.Since(v.at) >= resolutionKeep {
			delete(rv.cache, k)
		}
	}
	rv.cache[h] = r
}

func (rv *resolver) forget(key string) {
	h := sha256.Sum256([]byte(key))
	rv.mu.Lock()
	defer rv.mu.Unlock()
	delete(rv.cache, h)
}

// get returns what a key may do: the cached resolution when it is younger than
// maxAge, a new one otherwise. Clusters that cannot be checked right now keep
// the grant of the previous resolution, so a Typesense hiccup ends no session.
func (rv *resolver) get(ctx context.Context, key string, maxAge time.Duration) *resolution {
	h := sha256.Sum256([]byte(key))
	rv.mu.Lock()
	prev := rv.cache[h]
	rv.mu.Unlock()
	if prev != nil && time.Since(prev.at) < maxAge {
		return prev
	}
	r := rv.resolve(ctx, key)
	if prev != nil {
		for id := range r.unchecked {
			if g := prev.grants[id]; g != nil {
				r.grants[id] = g
				delete(r.problems, id)
			}
		}
	}
	// A key no cluster could check is not cached as invalid: the next request tries again.
	if len(r.grants) > 0 || len(r.unchecked) == 0 {
		rv.store(key, r)
	}
	return r
}

func (rv *resolver) resolve(ctx context.Context, key string) *resolution {
	res := &resolution{grants: map[string]*grant{}, problems: map[string]string{}, unchecked: map[string]bool{}, at: time.Now()}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, c := range rv.clusters {
		wg.Go(func() {
			g, problem, unchecked := rv.resolveOn(ctx, c, key)
			mu.Lock()
			defer mu.Unlock()
			if g != nil {
				res.grants[c.ID] = g
			} else if problem != "" {
				res.problems[c.ID] = problem
			}
			if unchecked {
				res.unchecked[c.ID] = true
			}
		})
	}
	wg.Wait()
	return res
}

// resolveOn finds the key on one cluster. It returns no grant and no problem
// when the key simply does not exist there, and unchecked when Typesense could
// not tell.
func (rv *resolver) resolveOn(ctx context.Context, c *cluster, key string) (g *grant, problem string, unchecked bool) {
	if subtle.ConstantTimeCompare([]byte(key), []byte(c.APIKey)) == 1 {
		// Typesense numbers keys from 0, and does not list the instance key: -1
		// keeps it from matching a listed key.
		return &grant{KeyID: -1, Owner: access.Owner{Kind: access.KindInstance, Name: "instance key"}, Actions: []string{"*"}, Collections: []string{"*"}}, "", false
	}
	if len(key) < access.PrefixLength {
		return nil, "", false
	}

	var list struct {
		Keys []tsKey `json:"keys"`
	}
	if status, err := rv.call(ctx, c, c.APIKey, http.MethodGet, "/keys", nil, &list); err != nil || status != http.StatusOK {
		return nil, "Galley could not list the keys of this cluster with its configured api_key", true
	}

	var found []tsKey
	for _, k := range list.Keys {
		if k.ValuePrefix == key[:access.PrefixLength] {
			found = append(found, k)
		}
	}
	switch {
	case len(found) == 0:
		return nil, "", false
	case len(found) > 1:
		return nil, "several keys share this key's prefix: ask an admin to create a new key for you", false
	}
	k := found[0]
	if k.ExpiresAt > 0 && k.ExpiresAt < time.Now().Unix() {
		return nil, fmt.Sprintf("this key expired on %s", time.Unix(k.ExpiresAt, 0).UTC().Format("2006-01-02")), false
	}

	probe := ""
	for _, p := range probes {
		if access.Allows(k.Actions, p.action) {
			probe = p.path
			break
		}
	}
	if probe == "" {
		return nil, "this key has no read permission Galley can check it with, such as collections:list", false
	}
	status, err := rv.call(ctx, c, key, http.MethodGet, probe, nil, nil)
	switch {
	case err != nil:
		return nil, "Typesense is unreachable", true
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		// Same prefix, different key.
		return nil, "", false
	case status != http.StatusOK:
		return nil, fmt.Sprintf("Typesense answered %d when checking the key", status), true
	}

	return &grant{KeyID: k.ID, Owner: access.ParseDescription(k.Description), Actions: k.Actions, Collections: k.Collections, ExpiresAt: k.ExpiresAt}, "", false
}

// call sends one request to Typesense and decodes a JSON answer into out.
func (rv *resolver) call(ctx context.Context, c *cluster, key, method, path string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.URL, "/")+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-TYPESENSE-API-KEY", key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := rv.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if out != nil && resp.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, errors.New("invalid JSON from Typesense")
		}
	}
	if resp.StatusCode >= 300 && out != nil {
		var msg struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &msg)
		return resp.StatusCode, &tsError{status: resp.StatusCode, message: msg.Message}
	}
	return resp.StatusCode, nil
}

type tsError struct {
	status  int
	message string
}

func (e *tsError) Error() string {
	if e.message != "" {
		return e.message
	}
	return fmt.Sprintf("Typesense answered %d", e.status)
}
