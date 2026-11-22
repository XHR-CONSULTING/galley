package server

import (
	"net/http"
	"regexp"
	"strings"
)

type rule struct {
	method  string
	pattern *regexp.Regexp
	write   bool
}

func r(method, path string, write bool) rule {
	p := strings.ReplaceAll(path, "{}", `[^/]+`)
	p = strings.ReplaceAll(p, "{*}", `.+`)
	return rule{method, regexp.MustCompile("^" + p + "$"), write}
}

var rules = []rule{
	r(http.MethodGet, "/health", false),
	r(http.MethodGet, "/debug", false),
	r(http.MethodGet, "/metrics.json", false),
	r(http.MethodGet, "/stats.json", false),

	r(http.MethodGet, "/collections", false),
	r(http.MethodGet, "/collections/{}", false),
	r(http.MethodGet, "/collections/{}/documents/search", false),
	r(http.MethodGet, "/collections/{}/documents/export", false),
	r(http.MethodGet, "/collections/{}/documents/{}", false),
	r(http.MethodPost, "/multi_search", false),
	r(http.MethodGet, "/aliases", false),
	r(http.MethodGet, "/aliases/{}", false),
	r(http.MethodGet, "/synonym_sets", false),
	r(http.MethodGet, "/synonym_sets/{*}", false),
	r(http.MethodGet, "/curation_sets", false),
	r(http.MethodGet, "/curation_sets/{*}", false),
	r(http.MethodGet, "/presets", false),
	r(http.MethodGet, "/presets/{}", false),
	r(http.MethodGet, "/stopwords", false),
	r(http.MethodGet, "/stopwords/{}", false),
	r(http.MethodGet, "/analytics/rules", false),
	r(http.MethodGet, "/analytics/rules/{}", false),
	r(http.MethodGet, "/analytics/status", false),
	r(http.MethodGet, "/analytics/events", false),
	r(http.MethodGet, "/keys", false),
	r(http.MethodGet, "/keys/{}", false),

	r(http.MethodPost, "/collections", true),
	r(http.MethodPatch, "/collections/{}", true),
	r(http.MethodDelete, "/collections/{}", true),
	r(http.MethodPost, "/collections/{}/documents", true),
	r(http.MethodPost, "/collections/{}/documents/import", true),
	r(http.MethodPatch, "/collections/{}/documents/{}", true),
	r(http.MethodDelete, "/collections/{}/documents/{}", true),
	r(http.MethodPut, "/aliases/{}", true),
	r(http.MethodDelete, "/aliases/{}", true),
	r(http.MethodPut, "/synonym_sets/{*}", true),
	r(http.MethodDelete, "/synonym_sets/{*}", true),
	r(http.MethodPut, "/curation_sets/{*}", true),
	r(http.MethodDelete, "/curation_sets/{*}", true),
	r(http.MethodPut, "/presets/{}", true),
	r(http.MethodDelete, "/presets/{}", true),
	r(http.MethodPut, "/stopwords/{}", true),
	r(http.MethodDelete, "/stopwords/{}", true),
	r(http.MethodPost, "/analytics/rules", true),
	r(http.MethodPut, "/analytics/rules/{}", true),
	r(http.MethodDelete, "/analytics/rules/{}", true),
	r(http.MethodPost, "/analytics/flush", true),
	r(http.MethodPost, "/keys", true),
	r(http.MethodDelete, "/keys/{}", true),
}

// match returns whether the call is allowed at all and whether it writes.
func match(method, path string) (allowed bool, write bool) {
	for _, ru := range rules {
		if ru.method == method && ru.pattern.MatchString(path) {
			return true, ru.write
		}
	}
	return false, false
}
