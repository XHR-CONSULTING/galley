// Package access holds what Galley knows about Typesense API keys: the role
// templates it creates keys from, how an action list grants an action, and the
// description convention that says who a key belongs to.
package access

import (
	"crypto/rand"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Kind of owner a key description points to.
const (
	KindUser     = "user"
	KindApp      = "app"
	KindUnknown  = "unknown"
	KindInstance = "instance"
)

const descriptionPrefix = "galley:"

// Role is a named set of actions Galley creates keys with. Once a key exists,
// only its actions matter: a role is just a label for a known action set.
type Role struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Hint    string   `json:"hint"`
	For     string   `json:"for"` // KindUser or KindApp
	Actions []string `json:"actions"`
	// Legacy holds the action sets this role had in earlier Galley versions, so
	// keys created then keep their role label instead of showing as custom.
	Legacy [][]string `json:"legacy,omitempty"`
}

// viewerActions reads everything Galley shows, export of documents included.
var viewerActions = []string{
	"collections:list", "collections:get",
	"documents:search", "documents:get", "documents:export",
	"aliases:list", "aliases:get",
	"synonym_sets:list", "synonym_sets:get", "synonym_sets/items:list", "synonym_sets/items:get",
	"curation_sets:list", "curation_sets:get", "curation_sets/items:list", "curation_sets/items:get",
	"stopwords:list", "stopwords:get",
	"presets:list", "presets:get",
	"metrics.json:list", "stats.json:list", "debug:list",
}

// editorActions adds every document write Galley offers, the JSONL import
// included, plus the relevance settings an editor maintains.
var editorActions = append(slices.Clone(viewerActions),
	"documents:create", "documents:upsert", "documents:update", "documents:delete", "documents:import",
	"aliases:upsert",
	"synonym_sets:*", "synonym_sets/items:*",
	"curation_sets:*", "curation_sets/items:*",
	"stopwords:*",
)

// curatorActions adds the relevance settings: synonyms, curations, stopwords
// and presets. No document or alias write, so a curator cannot break the data.
var curatorActions = append(slices.Clone(viewerActions),
	"synonym_sets:*", "synonym_sets/items:*",
	"curation_sets:*", "curation_sets/items:*",
	"stopwords:*",
	"presets:*",
)

// Action sets of the viewer and editor roles before import and export were added.
var legacyViewerActions = []string{
	"collections:list", "collections:get",
	"documents:search", "documents:get",
	"aliases:list", "aliases:get",
	"synonym_sets:list", "synonym_sets:get", "synonym_sets/items:get",
	"curation_sets:list", "curation_sets:get", "curation_sets/items:get",
	"stopwords:list", "stopwords:get",
	"presets:list", "presets:get",
	"metrics.json:list", "stats.json:list", "debug:list",
}

var legacyEditorActions = append(slices.Clone(legacyViewerActions),
	"documents:create", "documents:update", "documents:delete",
	"aliases:upsert",
	"synonym_sets:*", "synonym_sets/items:*",
	"curation_sets:*", "curation_sets/items:*",
	"stopwords:*",
)

// Roles are the templates offered when creating a key. Typesense does not check
// action names, so these are copied from the Typesense 30.2 documentation.
var Roles = []Role{
	{ID: "viewer", Label: "Viewer", Hint: "Browse, search and read settings", For: KindUser, Actions: viewerActions, Legacy: [][]string{legacyViewerActions}},
	{ID: "curator", Label: "Curator", Hint: "Viewer, plus synonyms, curations, stopwords and presets: tunes relevance without touching documents or aliases", For: KindUser, Actions: curatorActions},
	{ID: "editor", Label: "Editor", Hint: "Viewer, plus documents, aliases, synonyms, curations and stopwords", For: KindUser, Actions: editorActions, Legacy: [][]string{legacyEditorActions}},
	{ID: "admin", Label: "Admin", Hint: "Every action on every resource", For: KindUser, Actions: []string{"*"}},
	{ID: "search", Label: "Search only", Hint: "For front ends: documents:search", For: KindApp, Actions: []string{"documents:search"}},
	{ID: "indexing", Label: "Indexing", Hint: "Every document operation: documents:*", For: KindApp, Actions: []string{"documents:*"}},
	{ID: "app-admin", Label: "Admin", Hint: "Every action on every resource", For: KindApp, Actions: []string{"*"}},
}

// RoleByID returns the template with this id.
func RoleByID(id string) (Role, bool) {
	for _, r := range Roles {
		if r.ID == id {
			return r, true
		}
	}
	return Role{}, false
}

// RoleOf returns the id of the template whose actions are exactly these, or ""
// when the key was created with a custom action list.
func RoleOf(kind string, actions []string) string {
	for _, r := range Roles {
		if (kind == KindUser || kind == KindApp) && r.For != kind {
			continue
		}
		if sameSet(r.Actions, actions) {
			return r.ID
		}
		for _, old := range r.Legacy {
			if sameSet(old, actions) {
				return r.ID
			}
		}
	}
	return ""
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// Allows reports whether an action list grants an action such as
// "collections:list". It understands "*" and "resource:*".
func Allows(actions []string, want string) bool {
	resource := want
	if i := strings.LastIndex(want, ":"); i >= 0 {
		resource = want[:i]
	}
	for _, a := range actions {
		if a == "*" || a == want || a == resource+":*" {
			return true
		}
	}
	return false
}

// Owner is who a key belongs to, read from its description.
type Owner struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// String is the "kind:name" form the logs use.
func (o Owner) String() string { return o.Kind + ":" + o.Name }

// ParseDescription reads "galley:user:<email>" or "galley:app:<name>". Any other
// description gives an unknown owner named after the description.
func ParseDescription(description string) Owner {
	if rest, ok := strings.CutPrefix(description, descriptionPrefix); ok {
		kind, name, ok := strings.Cut(rest, ":")
		if ok && name != "" && (kind == KindUser || kind == KindApp) {
			return Owner{Kind: kind, Name: name}
		}
	}
	return Owner{Kind: KindUnknown, Name: description}
}

var (
	emailPattern   = regexp.MustCompile(`^[^\s@:]+@[^\s@:]+\.[^\s@:]+$`)
	appNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)
)

// Description builds the description stored on a key Galley creates.
func Description(kind, name string) (string, error) {
	switch kind {
	case KindUser:
		name = strings.ToLower(strings.TrimSpace(name))
		if !emailPattern.MatchString(name) {
			return "", errors.New("a person is identified by a valid email address")
		}
	case KindApp:
		name = strings.TrimSpace(name)
		if !appNamePattern.MatchString(name) {
			return "", errors.New("an application name uses lowercase letters, digits, dots, dashes and underscores")
		}
	default:
		return "", errors.New("kind must be user or app")
	}
	return descriptionPrefix + kind + ":" + name, nil
}

const (
	valueLength   = 32
	valueAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	// PrefixLength is how many characters of a key Typesense returns as value_prefix.
	PrefixLength = 4
)

// NewValue generates a key value whose prefix is not in taken, so that the key
// can later be found from its value by its prefix alone.
func NewValue(taken map[string]bool) (string, error) {
	for range 50 {
		v, err := randomString(valueLength)
		if err != nil {
			return "", err
		}
		if !taken[v[:PrefixLength]] {
			return v, nil
		}
	}
	return "", errors.New("could not find a free key prefix")
}

func randomString(n int) (string, error) {
	// 248 is the largest multiple of 62 below 256: rejecting bytes above it keeps
	// every character equally likely.
	const limit = 256 - 256%len(valueAlphabet)
	out := make([]byte, 0, n)
	buf := make([]byte, n)
	for len(out) < n {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) < limit && len(out) < n {
				out = append(out, valueAlphabet[int(b)%len(valueAlphabet)])
			}
		}
	}
	return string(out), nil
}
