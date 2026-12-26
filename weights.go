package main

import (
	"log"
	"runtime"
	"sync"
)

// Store only legal directed bike arcs in node order. The hot loop no
// longer joins node->way->position->polyline for every visited junction.
// Signed i+1 also records travel direction for an exact arrival check.
type link struct {
	weight     float64
	way, other uint32
	start      int32
	end        uint32
}

// Startup only. Each shard writes a disjoint interval of the node table.
func startupShards(size int, build func(int, int)) {
	workers := min(runtime.GOMAXPROCS(0), 4)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(lo, hi int) { defer wg.Done(); build(lo, hi) }(size*i/workers, size*(i+1)/workers)
	}
	wg.Wait()
}

func (g *graph) prepareWeights() {
	g.offsets = make([]int, len(g.node)+1)
	// First count legal outgoing edges, then fill the exact sized array.
	for pass := 0; pass < 2; pass++ {
		startupShards(len(g.node), func(lo, hi int) {
			for n := lo; n < hi; n++ {
				if g.node[n] == 0 {
					continue
				}
				at := 0
				if pass == 1 {
					at = g.offsets[n]
				}
				for j := g.nodePtr[n]; j < g.nodePtr[n+1]; j++ {
					w := g.ways[j]
					if g.way[w] == 0 {
						continue
					}
					pos := g.wayPtr[w] + int64(g.positions[j])
					first, last := int(g.polyPtr[w]), int(g.polyPtr[w+1])-1
					i := first + int(g.points[pos])
					for _, step := range []int{1, -1} {
						if i+step < first || i+step > last || g.oneway[w] != 0 && (step < 0) != (g.reverse[w] != 0) {
							continue
						}
						if pass == 0 {
							g.offsets[n+1]++
							continue
						}
						end := last
						if step < 0 {
							end = first
						}
						adj := pos + int64(step)
						if adj >= g.wayPtr[w] && adj < g.wayPtr[w+1] {
							end = first + int(g.points[adj])
						}
						g.edges[at] = link{way: w, other: g.nodes[end], start: int32((i + 1) * step), end: uint32(end)}
						at++
					}
				}
			}
		})
		if pass == 0 {
			for i := range g.node {
				g.offsets[i+1] += g.offsets[i]
			}
			g.edges = make([]link, g.offsets[len(g.node)])
		}
	}
	log.Printf("bike routing table: %d directed edges, %d MiB", len(g.edges), (len(g.edges)*24+len(g.offsets)*8)>>20)
	startupShards(len(g.edges), func(start, stop int) {
		for i := start; i < stop; i++ {
			e := &g.edges[i]
			lo, hi := e.indices()
			if lo > hi {
				lo, hi = hi, lo
			}
			p := g.at(lo)
			for j := lo + 1; j <= hi; j++ {
				q := g.at(j)
				e.weight += length(p, q)
				p = q
			}
		}
	})
}

func (e link) indices() (int, int) {
	i := int(e.start)
	if i < 0 {
		i = -i
	}
	return i - 1, int(e.end)
}

func (s *search) traverse(cur label) {
	for _, e := range s.edges[s.offsets[cur.id]:s.offsets[cur.id+1]] {
		if cur.arrival == -e.start {
			continue
		}
		i, j := e.indices()
		w := int(e.way)
		step := 1
		if e.start < 0 {
			step = -1
		}
		// The virtual source splits its way at a request-specific position.
		if w == s.start.way {
			s.walk(w, i, step, cur.d, false)
			continue
		}
		d := cur.d + e.weight
		if d >= s.limit-eps {
			s.pending = append(s.pending, arc{i: i, j: j, budget: s.limit - cur.d, reverse: s.oneway[w] == 0})
		} else if s.area != nil {
			s.paint(arc{i: i, j: j})
		}
		if d <= s.limit+eps {
			var skip int32
			if d+e.weight < s.limit-eps {
				skip = int32((j + 1) * step)
			}
			s.relax(e.other, s.at(j), d, skip)
		}
	}
}
