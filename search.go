package main

import (
	"context"
	"math"
	"sort"
)

type label struct {
	id uint32
	// Optional signed one-based polyline index at arrival (positive = forward).
	// Identify the exact occurrence even when a way visits a junction twice.
	arrival int32
	d, f    float64
}
type queue []label

// Keep the min-heap typed: boxing two labels per visited junction
// cost more than 400k allocations on a 50 km Beijing query.
func (q *queue) push(v label) {
	h := append(*q, v)
	i := len(h) - 1
	for i > 0 {
		parent := (i - 1) / 2
		if h[parent].f <= v.f {
			break
		}
		h[i] = h[parent]
		i = parent
	}
	h[i] = v
	*q = h
}
func (q *queue) pop() label {
	h := *q
	result, v := h[0], h[len(h)-1]
	n := len(h) - 1
	i := 0
	for left := 1; left < n; left = 2*i + 1 {
		child := left
		if left+1 < n && h[left+1].f < h[left].f {
			child++
		}
		if v.f <= h[child].f {
			break
		}
		h[i] = h[child]
		i = child
	}
	h[i] = v
	*q = h[:n]
	return result
}

type search struct {
	buckets []queue
	cursor  int
	*graph
	start match
	limit float64
	dist  map[uint32]float64
	q     queue
	layer
	pending []arc
	visits  int
	stop    string
}

const source = none - 1
const eps = 1e-6

func (s *search) relax(n uint32, p point, d float64, arrival int32) {
	if n == none || n == source || s.node[n] == 0 || d > s.limit+eps {
		return
	}
	if prev, ok := s.dist[n]; !ok || d < prev {
		s.dist[n] = d
		if s.buckets != nil {
			s.buckets[int(d/bucketMeters)].push(label{n, arrival, d, d})
			return
		}
		f := s.priority(p, d)
		s.q.push(label{n, arrival, d, f})
	}
}

// Walk one directed arc, including intermediate shape points and cul-de-sacs
// that have no routing node. Split the matched segment at the virtual source.
func (s *search) walk(w, i, step int, d float64, fromSource bool) {
	if s.way[w] == 0 || (s.oneway[w] != 0 && (step < 0) != (s.reverse[w] != 0)) {
		return
	}
	lo, hi := int(s.polyPtr[w]), int(s.polyPtr[w+1])
	p := s.at(i)
	if fromSource {
		p = s.start.p
	}
	startDistance := d
	a := arc{i: i, budget: s.limit - d, fromSource: fromSource, reverse: s.oneway[w] == 0}
	for j := i + step; j >= lo && j < hi; j += step {
		q, n := s.at(j), s.nodes[j]
		if !fromSource && w == s.start.way && min(j, j-step) == s.start.seg {
			q, n = s.start.p, source
			a.toSource = true
		}
		fromSource = false
		next := d + length(p, q)
		if n != none || j+step < lo || j+step >= hi {
			a.j = j
			if next >= s.limit-eps {
				s.pending = append(s.pending, a)
			} else if s.area != nil {
				s.paint(a)
			}
			// A partial return stroke samples a shorter segment and can
			// touch different pixels. Skip only a complete round trip.
			var skip int32
			if next+(next-startDistance) < s.limit-eps {
				skip = int32((j + 1) * step)
			}
			s.relax(n, q, next, skip)
			return
		}
		p, d = q, next
	}
}

// Bucket membership is only an index. The heap within each bucket
// preserves the exact floating-point ordering, including zero-length edges.
const bucketMeters = 16

func (s *search) popNext() (label, bool) {
	if s.buckets == nil {
		if len(s.q) == 0 {
			return label{}, false
		}
		return s.q.pop(), true
	}
	for s.cursor < len(s.buckets) {
		q := &s.buckets[s.cursor]
		if len(*q) > 0 {
			return q.pop(), true
		}
		s.cursor++
	}
	return label{}, false
}
func (g *graph) runRounds(ctx context.Context, m match, limit, angle float64) (*search, error) {
	return g.rangeSearch(ctx, m, limit, angle, true)
}
func (g *graph) rangeSearch(ctx context.Context, m match, limit, angle float64, area bool) (*search, error) {
	s := &search{graph: g, start: m, limit: limit,
		dist:  make(map[uint32]float64, min(len(g.node), int(limit*limit/12000))),
		layer: layer{gap: 360, seen: make(map[point]bool)}}
	if area {
		s.area = newGrid(m.p, limit)
	} else {
		s.buckets = make([]queue, int((limit+eps)/bucketMeters)+1)
	}
	s.dist[source] = 0
	if limit == 0 {
		return s, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// If snapped exactly to a junction it can be entered even on a one-way.
	for _, i := range []int{m.seg, m.seg + 1} {
		if length(m.p, g.at(i)) < eps {
			s.relax(g.nodes[i], m.p, 0, 0)
		}
	}
	s.walk(m.way, m.seg, 1, 0, true)
	s.walk(m.way, m.seg+1, -1, 0, true)
	for cur, ok := s.popNext(); ok; cur, ok = s.popNext() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if cur.d > s.dist[cur.id] || cur.d >= limit-eps {
			continue
		}

		if g.offsets != nil {
			s.traverse(cur)
			continue
		}
		// Uncompiled graphs use the literal OSM polylines as a test oracle.
		for j := g.nodePtr[cur.id]; j < g.nodePtr[cur.id+1]; j++ {
			w := int(g.ways[j])
			pos := g.wayPtr[w] + int64(g.positions[j])
			i := int(g.polyPtr[w]) + int(g.points[pos])
			if cur.arrival != -int32(i+1) {
				s.walk(w, i, 1, cur.d, false)
			}
			if cur.arrival != int32(i+1) {
				s.walk(w, i, -1, cur.d, false)
			}
		}
	}
	return s, s.rounds(ctx, angle)
}

func (s *search) boundary() []point {
	if s.limit == 0 {
		return []point{s.start.p}
	}
	points := make([]point, 0, len(s.seen))
	for p := range s.seen {
		points = append(points, p)
	}
	sort.Slice(points, func(i, j int) bool {
		return points[i][0] < points[j][0] || points[i][0] == points[j][0] && points[i][1] < points[j][1]
	})
	return points
}
func (p point) round() point { return point{math.Round(p[0]*1e7) / 1e7, math.Round(p[1]*1e7) / 1e7} }
