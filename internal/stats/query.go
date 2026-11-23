package stats

import (
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // the image has no zoneinfo
)

// Steps a range can be shown with, the smallest one that gives at most maxPoints wins.
var steps = []int64{60, 5 * 60, 15 * 60, 3600, 3 * 3600, 6 * 3600, 24 * 3600}

const maxPoints = 400

func pickStep(span int64) int64 {
	for _, s := range steps {
		if span/s <= maxPoints {
			return s
		}
	}
	return steps[len(steps)-1]
}

// Result is the statistics of a cluster over a range.
type Result struct {
	From  int64 `json:"from"`
	To    int64 `json:"to"`
	Step  int64 `json:"step"`
	Since int64 `json:"since"` // start of the oldest day collected, 0 if none
	// Nodes lists the nodes that appear in the points.
	Nodes  []string `json:"nodes"`
	Points []Point  `json:"points"`
	// Totals and Latency are over the whole range; Latency is the average in ms.
	Totals      map[string]float64 `json:"totals"`
	Latency     map[string]float64 `json:"latency"`
	Collections []CollectionCount  `json:"collections"`
	// Proxy is the search proxy in front of the cluster, null when none was ever read in the range.
	Proxy *ProxyResult `json:"proxy"`
}

type Point struct {
	T       int64                 `json:"t"`
	Ops     map[string]float64    `json:"ops"`
	Latency map[string]float64    `json:"latency"`
	Nodes   map[string]*NodePoint `json:"nodes,omitempty"`
}

// NodePoint is the average resources of a node over a step.
type NodePoint struct {
	CPU       float64 `json:"cpu"`
	Mem       float64 `json:"mem"`
	MemTotal  float64 `json:"mem_total"`
	Disk      float64 `json:"disk"`
	DiskTotal float64 `json:"disk_total"`
	// Uptime is the share of samples where the node answered, 0 to 1.
	Uptime float64 `json:"uptime"`
}

type CollectionCount struct {
	Op         string  `json:"op"`
	Collection string  `json:"collection"`
	Count      float64 `json:"count"`
}

// Query aggregates the statistics of [from, to) by step, with steps of an hour
// or more starting on the wall clock of loc, so that days start at the viewer's
// midnight even across a daylight saving change.
func (c *Collector) Query(cluster string, from, to int64, loc *time.Location) (*Result, error) {
	step := pickStep(to - from)
	align := func(t int64) int64 {
		_, offset := time.Unix(t, 0).In(loc).Zone()
		return floorDiv(t+int64(offset), step)*step - int64(offset)
	}
	// A wall-clock day lasts 23 to 25 hours: step past the next start, then align.
	next := func(t int64) int64 { return align(t + step + min(step/2, 2*3600)) }

	sums := map[int64]*Bucket{}
	var starts []int64
	for t := align(from); t < to; t = next(t) {
		sums[t] = newBucket(t)
		starts = append(starts, t)
	}
	total := newBucket(0)
	oldest := int64(0)
	err := c.each(cluster, starts[0], to, func(b *Bucket) {
		if s := sums[align(b.T)]; s != nil {
			s.merge(b)
			total.merge(b)
			if oldest == 0 || b.T < oldest {
				oldest = b.T
			}
		}
	})
	if err != nil {
		return nil, err
	}

	res := &Result{From: from, To: to, Step: step, Since: c.store.first(cluster)}
	if res.Since == 0 {
		res.Since = oldest
	}

	var proxyPoints []ProxyPoint
	nodes := map[string]bool{}
	for _, t := range starts {
		proxyPoints = append(proxyPoints, proxyPoint(t, sums[t].Proxy))
		s := sums[t]
		p := Point{T: t, Ops: s.Ops, Latency: averages(s.Lat, s.Ops)}
		if len(s.Nodes) > 0 {
			p.Nodes = map[string]*NodePoint{}
			for url, n := range s.Nodes {
				nodes[url] = true
				np := &NodePoint{}
				if n.N > 0 {
					np.Uptime = n.Up / n.N
				}
				if n.Up > 0 {
					np.CPU, np.Mem, np.MemTotal, np.Disk, np.DiskTotal = n.CPU/n.Up, n.Mem/n.Up, n.MemTotal/n.Up, n.Disk/n.Up, n.DiskTotal/n.Up
				}
				p.Nodes[url] = np
			}
		}
		res.Points = append(res.Points, p)
	}
	for url := range nodes {
		res.Nodes = append(res.Nodes, url)
	}
	sort.Strings(res.Nodes)

	if total.Proxy != nil {
		res.Proxy = proxyResult(proxyPoints, total.Proxy)
	}

	res.Totals = total.Ops
	res.Latency = averages(total.Lat, total.Ops)
	for key, n := range total.Cols {
		op, col, _ := strings.Cut(key, "|")
		res.Collections = append(res.Collections, CollectionCount{Op: op, Collection: col, Count: n})
	}
	sort.Slice(res.Collections, func(i, j int) bool {
		a, b := res.Collections[i], res.Collections[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Op+a.Collection < b.Op+b.Collection
	})
	return res, nil
}

func averages(lat, ops map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for op, sum := range lat {
		if n := ops[op]; n > 0 {
			out[op] = sum / n
		}
	}
	return out
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}
