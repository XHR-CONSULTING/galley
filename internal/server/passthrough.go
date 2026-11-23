package server

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/XHR-CONSULTING/galley/internal/config"
)

// newPassthrough serves the raw Typesense API of a cluster under /api, so that
// scripts and tools can reach it at Galley's address. The caller
// sends its own Typesense key, which Typesense checks; Galley adds none, and
// these calls are not in the audit log.
func newPassthrough(c config.Cluster, logger *slog.Logger) http.Handler {
	target, _ := url.Parse(strings.TrimRight(c.URL, "/"))
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = target.Host
			pr.Out.Header.Del("Cookie")
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			logger.Warn("typesense unreachable", "cluster", c.ID, "error", err)
			writeError(w, http.StatusBadGateway, "Typesense is unreachable")
		},
	}
	return http.StripPrefix("/api", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.ReadOnly && r.Method != http.MethodGet && r.Method != http.MethodHead && r.URL.Path != "/multi_search" && !strings.HasSuffix(r.URL.Path, "/documents/search") {
			writeError(w, http.StatusForbidden, "this cluster is read-only")
			return
		}
		proxy.ServeHTTP(w, r)
	}))
}
