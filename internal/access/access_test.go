package access

import "testing"

func TestAllows(t *testing.T) {
	cases := []struct {
		actions []string
		want    string
		ok      bool
	}{
		{[]string{"*"}, "keys:create", true},
		{[]string{"collections:*"}, "collections:list", true},
		{[]string{"collections:list"}, "collections:list", true},
		{[]string{"collections:list"}, "collections:get", false},
		{[]string{"synonym_sets:*"}, "synonym_sets/items:upsert", false},
		{[]string{"synonym_sets/items:*"}, "synonym_sets/items:upsert", true},
		{[]string{"metrics.json:list"}, "metrics.json:list", true},
		{nil, "debug:list", false},
	}
	for _, c := range cases {
		if got := Allows(c.actions, c.want); got != c.ok {
			t.Errorf("Allows(%v, %s) = %v", c.actions, c.want, got)
		}
	}
}

func TestDescriptionRoundTrip(t *testing.T) {
	d, err := Description(KindUser, " Alice@Example.com ")
	if err != nil || d != "galley:user:alice@example.com" {
		t.Fatalf("got %q %v", d, err)
	}
	if o := ParseDescription(d); o.Kind != KindUser || o.Name != "alice@example.com" {
		t.Fatalf("parsed %+v", o)
	}
	if o := ParseDescription("galley:app:indexer"); o.Kind != KindApp || o.Name != "indexer" {
		t.Fatalf("parsed %+v", o)
	}
	for _, d := range []string{"Front search", "galley:robot:x", "galley:user:", ""} {
		if o := ParseDescription(d); o.Kind != KindUnknown || o.Name != d {
			t.Errorf("%q parsed as %+v", d, o)
		}
	}
	for _, bad := range [][2]string{{KindUser, "alice"}, {KindUser, "a:b@c.d"}, {KindApp, "Front Search"}, {"robot", "x"}} {
		if _, err := Description(bad[0], bad[1]); err == nil {
			t.Errorf("Description(%q, %q) accepted", bad[0], bad[1])
		}
	}
}

func TestRoleOf(t *testing.T) {
	editor, _ := RoleByID("editor")
	reversed := make([]string, len(editor.Actions))
	for i, a := range editor.Actions {
		reversed[len(reversed)-1-i] = a
	}
	if got := RoleOf(KindUser, reversed); got != "editor" {
		t.Fatalf("got %q", got)
	}
	if got := RoleOf(KindApp, []string{"*"}); got != "app-admin" {
		t.Fatalf("got %q", got)
	}
	if got := RoleOf(KindUser, legacyEditorActions); got != "editor" {
		t.Fatalf("legacy editor keys: got %q", got)
	}
	if got := RoleOf(KindUser, []string{"documents:search", "keys:list"}); got != "" {
		t.Fatalf("custom actions matched %q", got)
	}
}

func TestEditorExtendsViewer(t *testing.T) {
	viewer, _ := RoleByID("viewer")
	editor, _ := RoleByID("editor")
	for _, a := range viewer.Actions {
		if !Allows(editor.Actions, a) {
			t.Errorf("editor misses %s", a)
		}
	}
	for _, a := range []string{"documents:import", "documents:export"} {
		if !Allows(editor.Actions, a) {
			t.Errorf("editor misses %s, which Galley offers", a)
		}
	}
	if Allows(editor.Actions, "collections:delete") || Allows(editor.Actions, "keys:create") {
		t.Fatal("editor can delete collections or create keys")
	}
}

func TestCuratorTunesRelevanceOnly(t *testing.T) {
	viewer, _ := RoleByID("viewer")
	curator, ok := RoleByID("curator")
	if !ok || curator.For != KindUser {
		t.Fatal("no curator role for people")
	}
	for _, a := range viewer.Actions {
		if !Allows(curator.Actions, a) {
			t.Errorf("curator misses %s", a)
		}
	}
	for _, a := range []string{"synonym_sets/items:upsert", "curation_sets:upsert", "stopwords:upsert", "presets:upsert", "presets:delete"} {
		if !Allows(curator.Actions, a) {
			t.Errorf("curator misses %s", a)
		}
	}
	for _, a := range []string{"documents:create", "documents:delete", "documents:import", "aliases:upsert", "collections:update", "keys:create"} {
		if Allows(curator.Actions, a) {
			t.Errorf("curator can %s", a)
		}
	}
	if got := RoleOf(KindUser, curator.Actions); got != "curator" {
		t.Fatalf("got %q", got)
	}
	if got := RoleOf(KindApp, curator.Actions); got != "" {
		t.Fatalf("an application key matched %q", got)
	}
}

func TestNewValueAvoidsTakenPrefixes(t *testing.T) {
	v, err := NewValue(nil)
	if err != nil || len(v) != valueLength {
		t.Fatalf("got %q %v", v, err)
	}
	taken := map[string]bool{v[:PrefixLength]: true}
	for range 200 {
		w, err := NewValue(taken)
		if err != nil {
			t.Fatal(err)
		}
		if taken[w[:PrefixLength]] {
			t.Fatalf("reused prefix %s", w[:PrefixLength])
		}
	}
}
