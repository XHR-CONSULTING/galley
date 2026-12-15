package server

import (
	"bytes"
	"context"
	"crypto/cipher"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/access"
	"github.com/XHR-CONSULTING/galley/internal/activity"
	"github.com/XHR-CONSULTING/galley/internal/config"
	"github.com/XHR-CONSULTING/galley/internal/stats"
)

const (
	cookieName  = "galley_session"
	maxBodySize = 64 << 20
)

// loginFailDelay slows down each failed sign-in.
var loginFailDelay = 500 * time.Millisecond

type Server struct {
	cfg      *config.Config
	clusters map[string]*cluster
	logger   *slog.Logger
	version  string
	mux      *http.ServeMux
	aead     cipher.AEAD
	resolver *resolver
	client   *http.Client
	stats    *stats.Collector // nil when statistics are off
	activity *activity.Store  // nil when the activity log is off
	logins   *loginLimiter
}

type cluster struct {
	config.Cluster
	proxy *httputil.ReverseProxy
}

type clusterView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Env         string   `json:"env"`
	ReadOnly    bool     `json:"read_only"`
	KeyID       int64    `json:"key_id"`
	Role        string   `json:"role"`
	Actions     []string `json:"actions"`
	Collections []string `json:"collections"`
	ExpiresAt   int64    `json:"expires_at,omitempty"`
	// SearchProxy tells whether Galley reads the search proxy in front of the cluster.
	SearchProxy bool `json:"search_proxy"`
	// Managed lists what an outside process rewrites on this cluster, ManagedNote where it is maintained.
	Managed     []string `json:"managed"`
	ManagedNote string   `json:"managed_note,omitempty"`
}

// New builds the HTTP handler. collector may be nil: the statistics are then off. act may be nil: the activity log is
// then off, and the writes are only in the server logs.
func New(cfg *config.Config, ui fs.FS, logger *slog.Logger, version string, collector *stats.Collector, act *activity.Store) http.Handler {
	s := &Server{cfg: cfg, clusters: map[string]*cluster{}, logger: logger, version: version, mux: http.NewServeMux(), aead: newCipher(cfg.SessionSecret),
		client: &http.Client{Timeout: 10 * time.Second}, stats: collector, activity: act, logins: newLoginLimiter()}
	rv := &resolver{client: s.client, cache: map[[32]byte]*resolution{}}
	for _, c := range cfg.Clusters {
		cl := &cluster{Cluster: c}
		cl.proxy = newProxy(c, logger, rv)
		s.clusters[c.ID] = cl
		rv.clusters = append(rv.clusters, cl)
	}
	s.resolver = rv

	s.mux.HandleFunc("GET /api/session", s.session)
	s.mux.Handle("POST /api/login", sameOrigin(http.HandlerFunc(s.login)))
	s.mux.Handle("POST /api/logout", sameOrigin(http.HandlerFunc(s.logout)))
	s.mux.Handle("GET /api/clusters", s.authenticated(http.HandlerFunc(s.listClusters)))
	s.mux.Handle("POST /api/access/keys", s.authenticated(http.HandlerFunc(s.createKey)))
	s.mux.Handle("GET /api/clusters/{id}/nodes", s.authenticated(http.HandlerFunc(s.nodes)))
	s.mux.Handle("GET /api/clusters/{id}/stats", s.authenticated(http.HandlerFunc(s.statistics)))
	s.mux.Handle("GET /api/clusters/{id}/health", s.authenticated(http.HandlerFunc(s.health)))
	s.mux.Handle("GET /api/clusters/{id}/activity", s.authenticated(http.HandlerFunc(s.activityLog)))
	s.mux.Handle("/api/clusters/{id}/ts/", s.authenticated(http.HandlerFunc(s.forward)))
	if c := s.clusters[cfg.APIPassthrough]; c != nil {
		s.mux.Handle("/api/", newPassthrough(c.Cluster, logger))
	} else {
		s.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not found")
		})
	}
	s.mux.Handle("/", spa(ui))

	return securityHeaders(s.mux)
}

func newProxy(c config.Cluster, logger *slog.Logger, rv *resolver) *httputil.ReverseProxy {
	target, _ := url.Parse(strings.TrimRight(c.URL, "/"))
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			path := pr.In.Context().Value(pathKey{}).(string)
			pr.Out.URL.Scheme = target.Scheme
			pr.Out.URL.Host = target.Host
			pr.Out.URL.Path, _ = url.PathUnescape(target.Path + path)
			pr.Out.URL.RawPath = target.Path + path
			pr.Out.URL.RawQuery = withoutKeyParam(pr.In.URL.RawQuery)
			pr.Out.Host = target.Host
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Del("Authorization")
			pr.Out.Header.Del("X-Requested-With")
			pr.Out.Header.Set("X-TYPESENSE-API-KEY", userFrom(pr.In.Context()).key)
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			resp.Header.Del("Access-Control-Allow-Origin")
			if resp.StatusCode == http.StatusUnauthorized {
				// Typesense answers 401 both for a revoked key and for an action the
				// key does not allow. Check the key again to tell them apart: a
				// revoked key ends the session, a forbidden action does not.
				// A recent check is reused, so a loop of forbidden calls cannot
				// make Galley list the keys of every cluster each time.
				ctx := resp.Request.Context()
				if rv.get(ctx, userFrom(ctx).key, recheckAfter).grants[c.ID] == nil {
					replaceBody(resp, http.StatusUnauthorized, "Your API key is no longer valid on this cluster")
				} else {
					replaceBody(resp, http.StatusForbidden, "Your API key does not allow this action")
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			logger.Warn("typesense unreachable", "cluster", c.ID, "error", err)
			writeError(w, http.StatusBadGateway, "Typesense is unreachable")
		},
	}
}

func replaceBody(resp *http.Response, status int, message string) {
	body, _ := json.Marshal(map[string]string{"message": message})
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.StatusCode = status
	resp.Status = strconv.Itoa(status) + " " + http.StatusText(status)
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
	resp.Header.Set("Content-Type", "application/json")
}

// withoutKeyParam drops an x-typesense-api-key query parameter: Galley sends
// the session's key in the header, and the audit log names its owner.
func withoutKeyParam(raw string) string {
	if !strings.Contains(strings.ToLower(raw), "x-typesense-api-key") {
		return raw
	}
	q, _ := url.ParseQuery(raw)
	for name := range q {
		if strings.EqualFold(name, "x-typesense-api-key") {
			q.Del(name)
		}
	}
	return q.Encode()
}

type pathKey struct{}

func (s *Server) forward(w http.ResponseWriter, r *http.Request) {
	c, _, ok := s.clusterFor(w, r)
	if !ok {
		return
	}

	// Matched on the escaped path so that a document id containing "/" stays one segment.
	path := "/" + strings.TrimPrefix(r.URL.EscapedPath(), "/api/clusters/"+c.ID+"/ts/")
	// A dot segment, even hidden behind an encoded slash, is refused.
	for _, seg := range strings.Split(path, "/") {
		decoded, err := url.PathUnescape(seg)
		if err != nil || slices.Contains(strings.Split(decoded, "/"), "..") || slices.Contains(strings.Split(decoded, "/"), ".") {
			writeError(w, http.StatusBadRequest, "invalid path")
			return
		}
	}

	ru, allowed := match(r.Method, path)
	if !allowed {
		writeError(w, http.StatusForbidden, "this Typesense call is not allowed through Galley")
		return
	}
	if ru.feature != "" && !s.cfg.Enabled(ru.feature) {
		writeError(w, http.StatusForbidden, ru.feature+" is turned off (GALLEY_DISABLED_FEATURES)")
		return
	}
	if ru.check != nil {
		if reason := ru.check(r.URL.Query()); reason != "" {
			writeError(w, http.StatusForbidden, reason)
			return
		}
	}
	write := ru.write
	if write && c.ReadOnly {
		writeError(w, http.StatusForbidden, "this cluster is read-only")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	if write {
		var body []byte
		var truncated bool
		if s.activity != nil && !ru.noBody {
			body, truncated = peekBody(r, activity.BodyLimit)
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		c.proxy.ServeHTTP(rec, r.WithContext(contextWith(r, path)))
		s.record(r, c, r.Method, path, withoutKeyParam(r.URL.RawQuery), rec.status, time.Since(start), body, truncated)
		return
	}
	c.proxy.ServeHTTP(w, r.WithContext(contextWith(r, path)))
}

// clusterFor returns the cluster of the {id} path value, answering 404 when the
// user's key has no access to it.
func (s *Server) clusterFor(w http.ResponseWriter, r *http.Request) (*cluster, user, bool) {
	c, ok := s.clusters[r.PathValue("id")]
	u := userFrom(r.Context())
	if !ok || u.res.grants[c.ID] == nil {
		writeError(w, http.StatusNotFound, "unknown cluster")
		return nil, u, false
	}
	return c, u, true
}

func (s *Server) listClusters(w http.ResponseWriter, r *http.Request) {
	res := userFrom(r.Context()).res
	out := make([]clusterView, 0, len(res.grants))
	for _, c := range s.cfg.Clusters {
		g := res.grants[c.ID]
		if g == nil {
			continue
		}
		out = append(out, clusterView{
			ID: c.ID, Name: c.Name, Env: c.Env, ReadOnly: c.ReadOnly,
			KeyID: g.KeyID, Role: access.RoleOf(g.Owner.Kind, g.Actions), Actions: g.Actions, Collections: g.Collections, ExpiresAt: g.ExpiresAt,
			SearchProxy: c.SearchProxy != "" && s.stats != nil,
			Managed:     append([]string{}, c.Managed...), ManagedNote: c.ManagedNote,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	features := []string{}
	for _, f := range config.Features {
		if s.cfg.Enabled(f) {
			features = append(features, f)
		}
	}
	out := map[string]any{"authenticated": false, "version": s.version, "roles": access.Roles, "statistics": s.stats != nil, "features": features}
	if u, ok := s.user(r); ok {
		out["authenticated"] = true
		out["identity"] = u.res.owner()
		out["problems"] = u.res.problems
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	key := strings.TrimSpace(body.Key)

	// Each attempt lists the keys of every cluster with the admin key: bound them.
	if !s.logins.allow(r) {
		writeError(w, http.StatusTooManyRequests, "Too many failed sign-ins: wait a minute")
		return
	}
	if !s.logins.wait(r) {
		return
	}
	defer s.logins.done()
	res := s.resolver.resolve(r.Context(), key)
	if len(res.grants) == 0 {
		s.logins.failed(r)
		time.Sleep(loginFailDelay)
		s.logger.Warn("login failed", "remote", r.RemoteAddr, "problems", res.problems)
		message := "This key is not valid on any cluster"
		for _, c := range s.cfg.Clusters {
			if p := res.problems[c.ID]; p != "" {
				message = c.Name + ": " + p
				break
			}
		}
		writeError(w, http.StatusUnauthorized, message)
		return
	}
	s.resolver.store(key, res)

	expires := time.Now().Add(s.cfg.SessionTTL.Duration)
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    s.seal(sessionData{Key: key, Expires: expires.Unix()}),
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteStrictMode,
	})
	owner := res.owner()
	s.logger.Info("login", "remote", r.RemoteAddr, "who", owner.String(), "key_prefix", prefix(key))
	if s.activity != nil {
		for id := range res.grants {
			s.activity.Record(id, activity.Entry{T: time.Now().UnixMilli(), Who: owner.String(), KeyPrefix: prefix(key),
				Method: "LOGIN", Status: http.StatusOK, Remote: r.RemoteAddr})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "identity": owner})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if u, ok := s.user(r); ok {
		s.resolver.forget(u.key)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

type user struct {
	key string
	res *resolution
}

type userKey struct{}

func userFrom(ctx context.Context) user {
	u, _ := ctx.Value(userKey{}).(user)
	return u
}

// user reads the session cookie and returns the key and what it may do. A key
// that no longer works on any cluster ends the session.
func (s *Server) user(r *http.Request) (user, bool) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return user{}, false
	}
	d, ok := s.open(cookie.Value)
	if !ok {
		return user{}, false
	}
	res := s.resolver.get(r.Context(), d.Key, resolutionTTL)
	if len(res.grants) == 0 {
		return user{}, false
	}
	return user{key: d.Key, res: res}, true
}

// sameOrigin refuses writes without the X-Requested-With header: a cross-site
// form cannot set it, and a cross-site fetch that does needs a CORS preflight
// Galley never grants.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Header.Get("X-Requested-With") != "galley" {
			writeError(w, http.StatusForbidden, "missing X-Requested-With header")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authenticated(next http.Handler) http.Handler {
	return sameOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.user(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "not authenticated")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
	}))
}

// record writes the audit line of a write in the server logs, and in the activity log when it is on.
func (s *Server) record(r *http.Request, c *cluster, method, path, query string, status int, d time.Duration, body []byte, truncated bool) {
	u := userFrom(r.Context())
	who := u.res.owner().String()
	s.logger.Info("audit", "who", who, "key_prefix", prefix(u.key), "cluster", c.ID, "env", c.Env,
		"method", method, "path", path, "status", status, "duration_ms", d.Milliseconds(), "remote", r.RemoteAddr)
	if s.activity != nil {
		s.activity.Record(c.ID, activity.Entry{T: time.Now().Add(-d).UnixMilli(), Who: who, KeyPrefix: prefix(u.key), Method: method,
			Path: path, Query: query, Status: status, DurationMS: d.Milliseconds(), Body: string(body), Truncated: truncated, Remote: r.RemoteAddr})
	}
}

// peekBody returns the first limit bytes of the request body, and whether it is longer, leaving the body whole for the
// proxy.
func peekBody(r *http.Request, limit int) ([]byte, bool) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, false
	}
	head, err := io.ReadAll(io.LimitReader(r.Body, int64(limit)+1))
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(head), r.Body), r.Body}
	if err != nil {
		return nil, false
	}
	if len(head) > limit {
		return head[:limit], true
	}
	return head, false
}

func prefix(key string) string {
	if len(key) < access.PrefixLength {
		return ""
	}
	return key[:access.PrefixLength]
}

func spa(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" {
			if info, err := fs.Stat(ui, name); err == nil && !info.IsDir() {
				if strings.HasPrefix(name, "_app/immutable/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		page, err := fs.ReadFile(ui, "200.html")
		if err != nil {
			http.Error(w, "UI not built: run `make ui`", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(page)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"message": message})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

func contextWith(r *http.Request, path string) context.Context {
	return context.WithValue(r.Context(), pathKey{}, path)
}
