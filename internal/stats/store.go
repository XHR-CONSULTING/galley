package stats

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Bucket is one minute of one cluster.
type Bucket struct {
	// T is the start of the minute, in Unix seconds.
	T int64 `json:"t"`
	// Ops counts the requests of each operation.
	Ops map[string]float64 `json:"ops,omitempty"`
	// Cols counts the requests of each operation on each collection, keyed "op|collection".
	Cols map[string]float64 `json:"cols,omitempty"`
	// Lat sums the latency of each operation multiplied by its count, in milliseconds.
	Lat map[string]float64 `json:"lat,omitempty"`
	// Nodes are the resources of each node, keyed by node URL.
	Nodes map[string]*NodeSample `json:"nodes,omitempty"`
	// Proxy is the search proxy in front of the cluster, when one is configured.
	Proxy *ProxyBucket `json:"proxy,omitempty"`
}

// NodeSample sums the resources of a node over the samples of a bucket: divide by N. Ops and Lat are the node's share
// of the bucket's, Pending the most write batches it had waiting, Overloaded the requests it turned away.
type NodeSample struct {
	N         float64 `json:"n"`
	CPU       float64 `json:"cpu"`
	Mem       float64 `json:"mem"`
	MemTotal  float64 `json:"mem_total"`
	Disk      float64 `json:"disk"`
	DiskTotal float64 `json:"disk_total"`
	Up        float64 `json:"up"` // samples where the node answered
	// The container of the node, when the cluster has a container source: CN counts its readings.
	CN        float64 `json:"cn,omitempty"`
	CCPU      float64 `json:"ccpu,omitempty"` // cores
	CMem      float64 `json:"cmem,omitempty"` // working set
	CMemLimit float64 `json:"cmem_limit,omitempty"`

	Ops        map[string]float64 `json:"ops,omitempty"`
	Lat        map[string]float64 `json:"lat,omitempty"`
	Pending    float64            `json:"pending,omitempty"`
	Overloaded float64            `json:"overloaded,omitempty"`
	// Raft role: RN readings of /debug, Leader of them where the node led the cluster.
	RN     float64 `json:"rn,omitempty"`
	Leader float64 `json:"leader,omitempty"`
}

func newBucket(t int64) *Bucket {
	return &Bucket{T: t, Ops: map[string]float64{}, Cols: map[string]float64{}, Lat: map[string]float64{}, Nodes: map[string]*NodeSample{}}
}

// merge adds o into b. Two buckets of the same minute happen when Galley
// restarts in the middle of a minute.
func (b *Bucket) merge(o *Bucket) {
	addAll(&b.Ops, o.Ops)
	addAll(&b.Cols, o.Cols)
	addAll(&b.Lat, o.Lat)
	if b.Nodes == nil {
		b.Nodes = map[string]*NodeSample{}
	}
	for url, s := range o.Nodes {
		d := b.Nodes[url]
		if d == nil {
			d = &NodeSample{}
			b.Nodes[url] = d
		}
		d.N += s.N
		d.CPU += s.CPU
		d.Mem += s.Mem
		d.MemTotal += s.MemTotal
		d.Disk += s.Disk
		d.DiskTotal += s.DiskTotal
		d.Up += s.Up
		d.CN += s.CN
		d.CCPU += s.CCPU
		d.CMem += s.CMem
		d.CMemLimit += s.CMemLimit
		addAll(&d.Ops, s.Ops)
		addAll(&d.Lat, s.Lat)
		d.Pending = max(d.Pending, s.Pending)
		d.Overloaded += s.Overloaded
		d.RN += s.RN
		d.Leader += s.Leader
	}
	if o.Proxy != nil {
		if b.Proxy == nil {
			b.Proxy = &ProxyBucket{}
		}
		b.Proxy.merge(o.Proxy)
	}
}

func addAll(dst *map[string]float64, src map[string]float64) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = map[string]float64{}
	}
	for k, v := range src {
		(*dst)[k] += v
	}
}

// Store keeps the buckets of each cluster in one JSON-lines file per UTC day:
// <dir>/<cluster>/<YYYY-MM-DD>.jsonl.
type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("statistics directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

const dayLayout = "2006-01-02"

func (s *Store) append(cluster string, b *Bucket) error {
	line, err := json.Marshal(b)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.dir, cluster)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, time.Unix(b.T, 0).UTC().Format(dayLayout)+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

// each calls fn with every bucket of [from, to), in file order. Buckets of the
// same minute can come twice: callers sum them. It takes no lock: files are
// only appended to, a line still being written fails to parse and is skipped,
// and a file pruned meanwhile stays readable while open.
func (s *Store) each(cluster string, from, to int64, fn func(*Bucket)) error {
	for day := time.Unix(from, 0).UTC().Truncate(24 * time.Hour); day.Unix() < to; day = day.Add(24 * time.Hour) {
		f, err := os.Open(filepath.Join(s.dir, cluster, day.Format(dayLayout)+".jsonl"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
		for sc.Scan() {
			var b Bucket
			if json.Unmarshal(sc.Bytes(), &b) == nil && b.T >= from && b.T < to {
				fn(&b)
			}
		}
		err = sc.Err()
		_ = f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// first returns the start of the oldest day kept for the cluster, or 0.
func (s *Store) first(cluster string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, _ := os.ReadDir(filepath.Join(s.dir, cluster))
	for _, e := range entries { // sorted by name, so by day
		if day, err := time.Parse(dayLayout, strings.TrimSuffix(e.Name(), ".jsonl")); err == nil {
			return day.Unix()
		}
	}
	return 0
}

// prune removes the days older than the retention.
func (s *Store) prune(cluster string, keepDays int, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.dir, cluster)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	limit := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -keepDays+1)
	var errs []error
	for _, e := range entries {
		day, err := time.Parse(dayLayout, strings.TrimSuffix(e.Name(), ".jsonl"))
		if err == nil && day.Before(limit) {
			errs = append(errs, os.Remove(filepath.Join(dir, e.Name())))
		}
	}
	return errors.Join(errs...)
}
