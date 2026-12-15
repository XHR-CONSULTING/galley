package server

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

type rule struct {
	method  string
	pattern *regexp.Regexp
	write   bool
	// feature, when set, is the optional feature the route belongs to.
	feature string
	// check, when set, refuses requests the route allows only partly, with the reason.
	check func(url.Values) string
	// noBody keeps the body out of the activity log: too large (imports) or secret (key values).
	noBody bool
}

func r(method, path string, write bool) rule {
	p := strings.ReplaceAll(path, "{}", `[^/]+`)
	p = strings.ReplaceAll(p, "{*}", `.+`)
	return rule{method: method, pattern: regexp.MustCompile("^" + p + "$"), write: write}
}

func (ru rule) of(feature string) rule { ru.feature = feature; return ru }

func (ru rule) when(check func(url.Values) string) rule { ru.check = check; return ru }

func (ru rule) withoutBody() rule { ru.noBody = true; return ru }

// byFilterOnly lets documents be deleted by filter, never all at once: truncating a collection goes through deleting it.
func byFilterOnly(q url.Values) string {
	if strings.TrimSpace(q.Get("filter_by")) == "" || q.Has("truncate") {
		return "deleting documents needs a filter_by"
	}
	return ""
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
	r(http.MethodGet, "/stemming/dictionaries", false).of("stemming"),
	r(http.MethodGet, "/stemming/dictionaries/{}", false).of("stemming"),
	r(http.MethodGet, "/keys", false),
	r(http.MethodGet, "/keys/{}", false),

	r(http.MethodPost, "/collections", true),
	r(http.MethodPatch, "/collections/{}", true),
	r(http.MethodDelete, "/collections/{}", true),
	r(http.MethodPost, "/collections/{}/documents", true),
	r(http.MethodPost, "/collections/{}/documents/import", true).withoutBody(),
	r(http.MethodPatch, "/collections/{}/documents/{}", true),
	r(http.MethodDelete, "/collections/{}/documents/{}", true),
	r(http.MethodDelete, "/collections/{}/documents", true).of("delete_by_filter").when(byFilterOnly),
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
	r(http.MethodPost, "/stemming/dictionaries/import", true).of("stemming"),
	r(http.MethodDelete, "/stemming/dictionaries/{}", true).of("stemming"),
	r(http.MethodPost, "/keys", true).withoutBody(),
	r(http.MethodDelete, "/keys/{}", true),
}

// match returns the rule that allows the call, if any.
func match(method, path string) (rule, bool) {
	for _, ru := range rules {
		if ru.method == method && ru.pattern.MatchString(path) {
			return ru, true
		}
	}
	return rule{}, false
}
