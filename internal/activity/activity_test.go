package activity

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T, keepDays int) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir(), keepDays, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ms(s string) int64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t.UnixMilli()
}

func TestQueryNewestFirstAcrossDays(t *testing.T) {
	s := newStore(t, 30)
	s.Record("prod", Entry{T: ms("2026-12-13T10:00:00Z"), Who: "user:alice@example.com", Method: "PUT", Path: "/aliases/products"})
	s.Record("prod", Entry{T: ms("2026-12-14T09:00:00Z"), Who: "user:bob@example.com", Method: "DELETE", Path: "/collections/old", Status: 200})
	// Written after a later entry: two writes can end in either order.
	s.Record("prod", Entry{T: ms("2026-12-14T08:59:00Z"), Who: "user:bob@example.com", Method: "POST", Path: "/collections", Status: 400})
	s.Record("staging", Entry{T: ms("2026-12-14T09:30:00Z"), Who: "user:alice@example.com", Method: "PUT", Path: "/presets/x"})

	res, err := s.Query("prod", Filter{From: 0, To: ms("2026-12-15T00:00:00Z")})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, e := range res.Entries {
		paths = append(paths, e.Path)
	}
	want := []string{"/collections/old", "/collections", "/aliases/products"}
	if len(paths) != len(want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("paths = %v, want %v", paths, want)
		}
	}
	if res.Since != ms("2026-12-13T00:00:00Z") {
		t.Errorf("since = %d", res.Since)
	}
}

func TestQueryFiltersAndPages(t *testing.T) {
	s := newStore(t, 30)
	base := ms("2026-12-14T10:00:00Z")
	for i := range 5 {
		s.Record("prod", Entry{T: base + int64(i)*1000, Who: "user:bob@example.com", Method: "PUT", Path: "/synonym_sets/catalog", Body: `{"items":[]}`, Status: 200})
	}
	s.Record("prod", Entry{T: base + 10_000, Who: "user:alice@example.com", Method: "DELETE", Path: "/collections/x", Status: 404})

	cases := map[string]struct {
		f    Filter
		want int
	}{
		"who":       {Filter{Who: "ALICE"}, 1},
		"method":    {Filter{Method: "PUT"}, 5},
		"text body": {Filter{Text: "items"}, 5},
		"failed":    {Filter{Failed: true}, 1},
		"range":     {Filter{From: base + 2000, To: base + 4000}, 2},
	}
	for name, c := range cases {
		if c.f.To == 0 {
			c.f.To = base + 60_000
		}
		res, err := s.Query("prod", c.f)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Entries) != c.want {
			t.Errorf("%s: %d entries, want %d", name, len(res.Entries), c.want)
		}
	}

	page, _ := s.Query("prod", Filter{To: base + 60_000, Limit: 4})
	if len(page.Entries) != 4 || !page.More {
		t.Fatalf("first page: %d entries, more=%v", len(page.Entries), page.More)
	}
	next, _ := s.Query("prod", Filter{To: page.Entries[3].T, Limit: 4})
	if len(next.Entries) != 2 || next.More {
		t.Fatalf("second page: %d entries, more=%v", len(next.Entries), next.More)
	}
}

func TestPrune(t *testing.T) {
	s := newStore(t, 2)
	s.Record("prod", Entry{T: ms("2026-12-10T10:00:00Z"), Method: "PUT"})
	s.Record("prod", Entry{T: ms("2026-12-13T10:00:00Z"), Method: "PUT"})
	s.Record("prod", Entry{T: ms("2026-12-14T10:00:00Z"), Method: "PUT"})
	if err := s.Prune(time.UnixMilli(ms("2026-12-14T12:00:00Z"))); err != nil {
		t.Fatal(err)
	}
	files, _ := os.ReadDir(filepath.Join(s.dir, "prod"))
	if len(files) != 2 || files[0].Name() != "2026-12-13.jsonl" {
		t.Fatalf("files left = %v", files)
	}
}

func TestQueryIgnoresAFarEnd(t *testing.T) {
	s := newStore(t, 30)
	now := time.Now().UnixMilli()
	s.Record("prod", Entry{T: now, Who: "user:bob@example.com", Method: "PUT", Path: "/presets/p", Status: 200})
	start := time.Now()
	res, err := s.Query("prod", Filter{To: 1 << 62})
	if err != nil || len(res.Entries) != 1 {
		t.Fatalf("got %+v %v", res, err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("a far end walked days without files")
	}
}
