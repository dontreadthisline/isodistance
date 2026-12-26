package main

import (
	"context"
	"math"
	"testing"
)

// Experimental single-query workspace, never shared by HTTP requests.
// Zero is unseen. Positive labels are tentative. Negative ones are final.
type frontier struct {
	dist       []float64
	touched    []uint32
	bins       []queue
	width      float64
	fifo       bool
	pointsOnly bool
}

func (f *frontier) relax(n uint32, d float64) {
	prev := f.dist[n]
	if math.Signbit(prev) || prev > 0 && prev <= d {
		return
	}
	if prev == 0 {
		f.touched = append(f.touched, n)
	}
	if d == 0 {
		// An unsettled zero must not be mistaken for an unseen node.
		d = math.SmallestNonzeroFloat64
	}
	f.dist[n] = d
	q := &f.bins[int(d/f.width)]
	v := label{id: n, d: d, f: d}
	if f.fifo {
		*q = append(*q, v)
	} else {
		q.push(v)
	}
}

func (f *frontier) run(ctx context.Context, g *graph, m match, limit, angle float64) (*search, error) {
	f.bins = make([]queue, int((limit+eps)/f.width)+1)
	defer func() {
		for _, n := range f.touched {
			f.dist[n] = 0
		}
		f.touched = f.touched[:0]
		f.bins = nil
	}()
	s := &search{graph: g, start: m, limit: limit, dist: map[uint32]float64{source: 0}, layer: layer{gap: 360, seen: map[point]bool{}}}
	if limit == 0 {
		return s, nil
	}
	// Reuse the service's virtual source and directed connectors. Only the
	// source neighbours and endpoints needed for clipping need map entries.
	for _, i := range []int{m.seg, m.seg + 1} {
		if length(m.p, g.at(i)) < eps {
			s.relax(g.nodes[i], m.p, 0, 0)
		}
	}
	s.walk(m.way, m.seg, 1, 0, true)
	s.walk(m.way, m.seg+1, -1, 0, true)
	for _, v := range s.q {
		f.relax(v.id, v.d)
	}
	for k := range f.bins {
		q := &f.bins[k]
		for head := 0; head < len(*q); {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			var cur label
			if f.fifo {
				cur = (*q)[head]
				head++
			} else {
				cur = q.pop()
			}
			if f.dist[cur.id] != cur.d {
				continue
			}
			f.dist[cur.id] = -cur.d
			if cur.d >= limit-eps {
				continue
			}
			for _, e := range g.edges[g.offsets[cur.id]:g.offsets[cur.id+1]] {
				i, j := e.indices()
				if int(e.way) == m.way && min(i, j) <= m.seg && m.seg < max(i, j) {
					step := 1
					if i > j {
						step = -1
					}
					s.walk(m.way, i, step, cur.d, false)
					continue
				}
				d := cur.d + e.weight
				if d >= limit-eps {
					s.pending = append(s.pending, arc{i: i, j: j, budget: limit - cur.d, reverse: g.oneway[e.way] == 0})
				}
				if d <= limit+eps && e.other != none && g.node[e.other] != 0 {
					f.relax(e.other, d)
				}
			}
		}
	}
	s.visits = len(f.touched)
	for _, a := range s.pending {
		if n := g.nodes[a.j]; n != none && f.dist[n] != 0 {
			s.dist[n] = math.Abs(f.dist[n])
		}
	}
	if f.pointsOnly {
		return s, s.batch(ctx, s.pending, true)
	}
	return s, s.rounds(ctx, angle)
}

func TestFrontierOrder(t *testing.T) {
	// A 20 m path to a node is found only after a 70 m path has been
	// settled in a coarse FIFO bin. Its outgoing cut can shift by 50 m.
	g := road(point{-10, 0}, point{0, 0}, point{0, 0}, point{5, 30}, point{10, 0}, point{0, 0}, point{5, 0}, point{10, 0}, point{210, 0})
	g.polyPtr = []int64{0, 2, 5, 9}
	g.nodes = []uint32{none, 0, 0, none, 2, 0, 1, 2, none}
	g.node = []byte{1, 1, 1}
	g.way = []byte{1, 1, 1}
	g.oneway = []byte{1, 1, 1}
	g.reverse = []byte{0, 0, 0}
	g.nodePtr = []int64{0, 3, 4, 6}
	g.wayPtr = []int64{0, 1, 3, 6}
	g.ways = []uint32{0, 1, 2, 2, 1, 2}
	g.positions = []uint32{0, 0, 0, 1, 1, 2}
	g.points = []uint32{1, 0, 2, 0, 1, 2}
	g.prepareWeights()
	m := match{way: 0, seg: 0, p: g.at(0)}
	f := frontier{dist: make([]float64, 3), width: 300}
	for _, fifo := range []bool{false, true, false} {
		f.fifo = fifo
		s, err := f.run(context.Background(), g, m, 120, 5)
		if err != nil {
			t.Fatal(err)
		}
		x := 110.
		if fifo {
			x = 120 - 2*math.Hypot(5, 30)
		}
		check(t, s.boundary(), point{x, 0})
	}
}
