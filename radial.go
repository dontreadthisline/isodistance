package main

import (
	"context"
	"math"
	"sync"
)

// An attachment joins an arbitrary projected point to a routing node.
// The vertices are ordered in the direction the bicycle will travel.
type attachment struct {
	id   uint32
	path []point
	d    float64
}

func (g *graph) attachments(m match, incoming bool) []attachment {
	var out []attachment
	for _, step := range []int{1, -1} {
		i := m.seg
		if step < 0 {
			i++
		}
		p := m.p
		a := attachment{path: []point{p}}
		lo, hi := int(g.polyPtr[m.way]), int(g.polyPtr[m.way+1])
		for j := i + step; j >= lo && j < hi; j += step {
			q := g.at(j)
			a.d += length(p, q)
			if a.d > eps && g.oneway[m.way] != 0 && ((step < 0) != incoming) != (g.reverse[m.way] != 0) {
				break
			}
			a.path = append(a.path, q)
			n := g.nodes[j]
			if n != none {
				if g.node[n] != 0 {
					a.id = n
					if incoming {
						for l, r := 0, len(a.path)-1; l < r; l, r = l+1, r-1 {
							a.path[l], a.path[r] = a.path[r], a.path[l]
						}
					}
					out = append(out, a)
				}
				break
			}
			p = q
		}
	}
	return out
}

// A direct route can bypass both junctions of the start edge.
func (g *graph) direct(m, t match) (attachment, bool) {
	if m.way != t.way {
		return attachment{}, false
	}
	step := 1
	if t.seg < m.seg || t.seg == m.seg && length(g.at(m.seg), t.p) < length(g.at(m.seg), m.p) {
		step = -1
	}
	if g.oneway[m.way] != 0 && (step < 0) != (g.reverse[m.way] != 0) {
		return attachment{}, false
	}
	a := attachment{path: []point{m.p}}
	p := m.p
	for i := m.seg; i != t.seg; i += step {
		j := max(i, i+step)
		if g.nodes[j] != none {
			return attachment{}, false
		}
		q := g.at(j)
		a.d += length(p, q)
		p = q
		a.path = append(a.path, p)
	}
	a.path = append(a.path, t.p)
	a.d += length(p, t.p)
	return a, true
}

type tail struct {
	path   []point
	budget float64
}

func (t tail) cut() (point, bool) {
	if len(t.path) == 0 {
		return point{}, false
	}
	p := t.path[0]
	for _, q := range t.path[1:] {
		d := length(p, q)
		if d+eps >= t.budget && d > 0 {
			return p.mix(q, min(1., max(0., t.budget/d))).round(), true
		}
		t.budget -= d
		p = q
	}
	return point{}, false
}

// A shortest-path prefix ending at the budget stays shortest when
// extended. Carry only its crossing edge, not a copy of the whole path.
type routeLabel struct {
	d        float64
	crossing int
}
type planner struct {
	*graph
	from       match
	goal       point
	shared     bool
	limit, cap float64
	labels     map[uint32]routeLabel
	tails      []tail
	q          queue
	expanded   int
}

func (g *graph) planner(m match, goal point, d float64, shared bool) *planner {
	p := &planner{graph: g, from: m, goal: goal, shared: shared, limit: d, cap: 2*d + 500, labels: make(map[uint32]routeLabel), tails: []tail{{}}}
	for _, a := range g.attachments(m, false) {
		l := routeLabel{d: a.d}
		if a.d >= d-eps {
			p.tails = append(p.tails, tail{a.path, d})
			l.crossing = len(p.tails) - 1
		}
		p.put(a.id, a.path[len(a.path)-1], l)
	}
	return p
}
func (p *planner) put(n uint32, pt point, l routeLabel) {
	if prev, ok := p.labels[n]; ok && prev.d <= l.d {
		return
	}
	f := l.d
	if !p.shared {
		f += length(pt, p.goal)
	}
	if f > p.cap {
		return
	}
	p.labels[n] = l
	p.q.push(label{id: n, d: l.d, f: f})
}

// A* to one snapped destination, or resume a shared nondecreasing
// distance queue. In both cases the final connector is part of the cost.
func (p *planner) route(ctx context.Context, t match) (tail, bool) {
	best := p.cap + eps
	var result tail
	if a, ok := p.direct(p.from, t); ok && a.d < best {
		best = a.d
		result = tail{a.path, p.limit}
	}
	ends := p.attachments(t, true)
	check := func(a attachment) {
		if l, ok := p.labels[a.id]; ok && l.d+a.d < best {
			best = l.d + a.d
			result = p.tails[l.crossing]
			if l.crossing == 0 {
				result = tail{a.path, p.limit - l.d}
			}
		}
	}
	for _, a := range ends {
		check(a)
	}
	for len(ends) > 0 && len(p.q) > 0 && p.q[0].f < best {
		if ctx.Err() != nil {
			return tail{}, false
		}
		cur := p.q.pop()
		l := p.labels[cur.id]
		if cur.d > l.d {
			continue
		}
		p.expanded++
		for _, a := range ends {
			if cur.id == a.id {
				check(a)
			}
		}
		for _, e := range p.edges[p.offsets[cur.id]:p.offsets[cur.id+1]] {
			if e.other == none || p.node[e.other] == 0 {
				continue
			}
			next := routeLabel{l.d + e.weight, l.crossing}
			if prev, ok := p.labels[e.other]; ok && prev.d <= next.d {
				continue
			}
			i, j := e.indices()
			if next.crossing == 0 && next.d >= p.limit-eps {
				step := 1
				if i > j {
					step = -1
				}
				path := []point{p.at(i)}
				for i != j {
					i += step
					path = append(path, p.at(i))
				}
				p.tails = append(p.tails, tail{path, p.limit - l.d})
				next.crossing = len(p.tails) - 1
			}
			p.put(e.other, p.at(j), next)
		}
	}
	return result, best <= p.cap && best >= p.limit-eps
}

func circleTarget(o point, d, a float64) point {
	y, x := math.Sincos(o[1] * rad)
	sn, cs := math.Sincos(d / 6371008.8)
	sa, ca := math.Sincos(a * rad)
	lat := math.Asin(y*cs + x*sn*ca)
	return point{o[0] + math.Atan2(sa*sn*x, cs-y*math.Sin(lat))/rad, lat / rad}
}

type routeResult struct {
	p        point
	ok       bool
	expanded int
	route    tail
}

func (g *graph) radial(ctx context.Context, m match, d, angle float64, shared bool) (*search, error) {
	s := &search{graph: g, start: m, limit: d, layer: layer{gap: 360, seen: map[point]bool{}}, stop: "zero"}
	if d == 0 {
		return s, nil
	}
	var tree *planner
	if shared {
		tree = g.planner(m, point{}, d, true)
	}
	var angles []float64
	for a := 0.; a < 360; a += angle {
		angles = append(angles, a)
	}
	tried := map[int]bool{}
	s.stop = "round_limit"
	for round := 0; round < maxRounds; round++ {
		// Direction generation and gap checks are serial. A job is one route.
		jobs := make([]match, 0, len(angles))
		s.sizes = append(s.sizes, len(angles))
		for _, a := range angles {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			tried[int(math.Round(a*1e5))] = true
			if t, ok := g.snap(circleTarget(m.p, d, a)); ok {
				jobs = append(jobs, t)
			}
		}
		out := make([]routeResult, len(jobs))
		if shared {
			for i, t := range jobs {
				out[i].route, out[i].ok = tree.route(ctx, t)
			}
			s.visits = tree.expanded
		}
		queue := make(chan int, len(jobs))
		for i := range jobs {
			queue <- i
		}
		close(queue)
		var wg sync.WaitGroup
		for k := 0; k < min(max(1, g.workers), len(jobs)); k++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range queue {
					if ctx.Err() != nil {
						return
					}
					r := &out[i]
					if !shared {
						p := g.planner(m, jobs[i].p, d, false)
						r.route, r.ok = p.route(ctx, jobs[i])
						r.expanded = p.expanded
					}
					if r.ok {
						r.p, r.ok = r.route.cut()
					}
				}
			}()
		}
		wg.Wait()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		before := len(s.samples)
		for _, r := range out {
			s.visits += r.expanded
			if r.ok && !s.seen[r.p] {
				s.samples = append(s.samples, r.p)
				s.seen[r.p] = true
			}
		}
		var missing []gap
		missing, s.gap = gaps(m.p, s.samples, angle)
		if len(missing) == 0 {
			s.stop = "covered"
			break
		}
		if len(s.samples) == before {
			s.stop = "no_progress"
			break
		}
		angles = nil
		for _, v := range missing {
			a := math.Mod(v.start+v.width/2+360, 360)
			if !tried[int(math.Round(a*1e5))] {
				angles = append(angles, a)
			}
		}
		if len(angles) == 0 {
			s.stop = "no_new_target"
			break
		}
	}
	return s, nil
}
