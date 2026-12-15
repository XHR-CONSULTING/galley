// Package activity keeps the log of the writes made through Galley, and of the sign-ins, so that people can see who
// changed what without reading the server logs. Reads are not recorded: one line is appended per write, which Galley
// already proxies, so the cost is a small file append and no extra call to Typesense.
package activity

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Entry is one write, or one sign-in (Method "LOGIN").
type Entry struct {
	// T is the time of the request, in Unix milliseconds.
	T         int64  `json:"t"`
	Who       string `json:"who"`
	KeyPrefix string `json:"key_prefix,omitempty"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Query     string `json:"query,omitempty"`
	Status    int    `json:"status"`
	// DurationMS is how long Typesense took to answer.
	DurationMS int64 `json:"duration_ms"`
	// Body is the start of the request body, BodyLimit bytes at most; Truncated says it was longer.
	Body      string `json:"body,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Remote    string `json:"remote,omitempty"`
}

// BodyLimit is how much of a request body an entry keeps.
const BodyLimit = 4 << 10

// Store keeps the entries of each cluster in one JSON-lines file per UTC day: <dir>/<cluster>/<YYYY-MM-DD>.jsonl.
type Store struct {
	dir      string
	keepDays int
	logger   *slog.Logger
	mu       sync.Mutex
}

func NewStore(dir string, keepDays int, logger *slog.Logger) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("activity directory: %w", err)
	}
	return &Store{dir: dir, keepDays: keepDays, logger: logger}, nil
}

const dayLayout = "2006-01-02"

// dayFile is the name of the file holding the entries of this UTC day.
func dayFile(day time.Time) string { return day.UTC().Format(dayLayout) + ".jsonl" }

// parseDayFile returns the day a file name holds, and false for any other file.
func parseDayFile(name string) (time.Time, bool) {
	day, err := time.Parse(dayLayout, strings.TrimSuffix(name, ".jsonl"))
	return day, err == nil
}

// Record appends an entry. A failure is logged, never returned: the write it describes already happened.
func (s *Store) Record(cluster string, e Entry) {
	if err := s.append(cluster, e); err != nil {
		s.logger.Error("activity: cannot record", "cluster", cluster, "error", err)
	}
}

func (s *Store) append(cluster string, e Entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.dir, cluster)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, dayFile(time.UnixMilli(e.T))), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

// Filter narrows a query. Empty fields match everything.
type Filter struct {
	// From and To bound the time, in Unix milliseconds: [From, To).
	From, To int64
	// Who matches part of the person or application, case-insensitive.
	Who string
	// Method is LOGIN, POST, PUT, PATCH or DELETE.
	Method string
	// Text matches part of the path, the query or the body, case-insensitive.
	Text string
	// Failed keeps only the requests Typesense refused (status 400 and above).
	Failed bool
	Limit  int
}

func (f Filter) match(e *Entry) bool {
	if e.T < f.From || e.T >= f.To {
		return false
	}
	if f.Who != "" && !strings.Contains(strings.ToLower(e.Who), strings.ToLower(f.Who)) {
		return false
	}
	if f.Method != "" && e.Method != f.Method {
		return false
	}
	if f.Failed && e.Status < 400 {
		return false
	}
	if f.Text != "" {
		t := strings.ToLower(f.Text)
		if !strings.Contains(strings.ToLower(e.Path), t) && !strings.Contains(strings.ToLower(e.Query), t) && !strings.Contains(strings.ToLower(e.Body), t) {
			return false
		}
	}
	return true
}

// Result is a page of entries, newest first. More tells there are older ones: ask again with To set to the T of the
// last entry.
type Result struct {
	Entries []Entry `json:"entries"`
	More    bool    `json:"more"`
	// Since is the start of the oldest day kept, in Unix milliseconds, 0 when nothing is recorded yet.
	Since         int64 `json:"since"`
	RetentionDays int   `json:"retention_days"`
}

// Query returns the entries matching the filter, newest first. It reads the days from the newest and stops once it has
// Limit entries. It takes no lock: files are only appended to, and a line still being written fails to parse.
func (s *Store) Query(cluster string, f Filter) (Result, error) {
	res := Result{Entries: []Entry{}, RetentionDays: s.keepDays, Since: s.first(cluster)}
	if res.Since == 0 {
		return res, nil
	}
	if f.Limit <= 0 {
		f.Limit = 100
	}
	first := time.UnixMilli(max(f.From, res.Since)).UTC().Truncate(24 * time.Hour)
	// Nothing is written in the future: a far To would only walk days without files.
	to := min(f.To, time.Now().Add(24*time.Hour).UnixMilli())
	for day := time.UnixMilli(to - 1).UTC().Truncate(24 * time.Hour); !day.Before(first); day = day.Add(-24 * time.Hour) {
		var page []Entry
		err := s.read(cluster, day, func(e *Entry) {
			if f.match(e) {
				page = append(page, *e)
			}
		})
		if err != nil {
			return res, err
		}
		// Lines are in write order, nearly but not exactly chronological: two writes can end in either order. Reversed
		// first, so that entries of the same millisecond come newest written first.
		slices.Reverse(page)
		slices.SortStableFunc(page, func(a, b Entry) int { return int(b.T - a.T) })
		for _, e := range page {
			if len(res.Entries) == f.Limit {
				res.More = true
				return res, nil
			}
			res.Entries = append(res.Entries, e)
		}
	}
	return res, nil
}

func (s *Store) read(cluster string, day time.Time, fn func(*Entry)) error {
	f, err := os.Open(filepath.Join(s.dir, cluster, dayFile(day)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			fn(&e)
		}
	}
	return sc.Err()
}

// first returns the start of the oldest day kept for the cluster, in Unix milliseconds, or 0.
func (s *Store) first(cluster string) int64 {
	entries, _ := os.ReadDir(filepath.Join(s.dir, cluster))
	for _, e := range entries { // sorted by name, so by day
		if day, ok := parseDayFile(e.Name()); ok {
			return day.UnixMilli()
		}
	}
	return 0
}

// Prune removes the days older than the retention, in every cluster.
func (s *Store) Prune(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	clusters, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	limit := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -s.keepDays+1)
	var errs []error
	for _, c := range clusters {
		if !c.IsDir() {
			continue
		}
		days, err := os.ReadDir(filepath.Join(s.dir, c.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, d := range days {
			if day, ok := parseDayFile(d.Name()); ok && day.Before(limit) {
				errs = append(errs, os.Remove(filepath.Join(s.dir, c.Name(), d.Name())))
			}
		}
	}
	return errors.Join(errs...)
}

// Run prunes the old days at start, then every hour, until ctx is done.
func (s *Store) Run(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.Prune(time.Now()); err != nil {
			s.logger.Error("activity: prune failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
