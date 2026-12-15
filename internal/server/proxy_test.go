package server

import "testing"

func TestMatchAnalytics(t *testing.T) {
	cases := []struct {
		method, path   string
		allowed, write bool
	}{
		{"GET", "/analytics/rules", true, false},
		{"GET", "/analytics/status", true, false},
		{"GET", "/analytics/events", true, false},
		{"POST", "/analytics/flush", true, true},
		{"POST", "/analytics/rules", true, true},
		{"DELETE", "/analytics/rules/top_queries", true, true},
		{"POST", "/analytics/events", false, false},
		{"GET", "/analytics/flush", false, false},
	}
	for _, c := range cases {
		ru, allowed := match(c.method, c.path)
		if allowed != c.allowed || ru.write != c.write {
			t.Errorf("%s %s: allowed=%v write=%v, want %v %v", c.method, c.path, allowed, ru.write, c.allowed, c.write)
		}
	}
}
