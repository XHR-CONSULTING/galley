// Package stats collects the request rates of every Typesense node, keeps them
// as one bucket per minute on disk and aggregates them over a time range.
//
// Typesense keeps no history: /stats.json only gives the requests per second
// of each endpoint over the last ten seconds. Galley reads it on every node
// every ten seconds and turns the rates into counts, so the counts are close
// to, not exactly, the number of requests.
package stats

import "strings"

// Operations, in the order the UI shows them.
const (
	OpSearch     = "search"     // documents/search, multi_search
	OpImport     = "import"     // documents/import
	OpWrite      = "write"      // single document create, update, delete
	OpDelete     = "delete"     // delete by filter
	OpGet        = "get"        // single document read
	OpExport     = "export"     // documents/export
	OpCollection = "collection" // collections and their schema
	OpConfig     = "config"     // aliases, synonyms, curations, presets, stopwords, analytics, keys...
	OpMonitoring = "monitoring" // health, debug, metrics, stats: mostly Galley and probes
	OpOther      = "other"
)

var Ops = []string{OpSearch, OpImport, OpWrite, OpDelete, OpGet, OpExport, OpCollection, OpConfig, OpMonitoring, OpOther}

// classify maps an endpoint of /stats.json ("GET /collections/products/documents/search")
// to its operation and, for collection endpoints, the collection name.
func classify(endpoint string) (op, collection string) {
	method, path, ok := strings.Cut(endpoint, " ")
	if !ok {
		return OpOther, ""
	}
	path, _, _ = strings.Cut(path, "?")
	seg := strings.Split(strings.Trim(path, "/"), "/")

	switch seg[0] {
	case "health", "debug", "metrics.json", "stats.json", "status":
		return OpMonitoring, ""
	case "multi_search":
		return OpSearch, ""
	case "collections":
	default:
		return OpConfig, ""
	}

	if len(seg) == 1 {
		return OpCollection, ""
	}
	collection = seg[1]
	if len(seg) == 2 || seg[2] != "documents" {
		// The collection itself, or its synonyms, overrides...
		return OpCollection, collection
	}
	if len(seg) == 3 {
		switch method {
		case "GET":
			return OpExport, collection
		case "DELETE":
			return OpDelete, collection
		default:
			return OpWrite, collection
		}
	}
	switch seg[3] {
	case "search":
		return OpSearch, collection
	case "import":
		return OpImport, collection
	case "export":
		return OpExport, collection
	}
	if method == "GET" {
		return OpGet, collection
	}
	return OpWrite, collection
}
