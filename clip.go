package main

import (
	"context"
	"sync"
)

// An uncut tail of a shortest route. The shared search has already
// determined the distance to its first junction.
type arc struct {
	i, j                 int
	fromSource, toSource bool
	reverse              bool
	budget               float64
}

type layer struct {
	area    *grid
	seen    map[point]bool
	samples []point
	gap     float64
	sizes   []int
	rest    int
}

func (a arc) step() int {
	if a.j < a.i {
		return -1
	}
	return 1
}
func (s *search) endpoint(a arc) point {
	if a.toSource {
		return s.start.p
	}
	return s.at(a.j)
}
func (s *search) first(a arc) point {
	if a.fromSource {
		return s.start.p
	}
	return s.at(a.i)
}

// Only the coordinator writes pixels.
func (s *search) paint(a arc) {
	step := a.step()
	p := s.first(a)
	for j := a.i + step; j != a.j; j += step {
		q := s.at(j)
		s.area.stroke(p, q)
		p = q
	}
	s.area.stroke(p, s.endpoint(a))
}

type clipped struct {
	last  int
	end   point
	valid bool
}

// Workers read immutable distances and shapes. Scan the actual bends,
// interpolate the cut, and reject a shorter approach from the other end.
func (s *search) clip(a arc) clipped {
	step := a.step()
	p := s.first(a)
	left := a.budget
	var c clipped
	var remaining float64
	for j := a.i + step; ; j += step {
		q := s.at(j)
		if j == a.j {
			q = s.endpoint(a)
		}
		d := length(p, q)
		if c.valid {
			remaining += d
		} else if d >= left-eps || j == a.j {
			t := 1.
			if d > 0 {
				t = max(0., min(1., left/d))
			}
			c = clipped{j, p.mix(q, t), true}
			remaining = max(0., d-left)
		} else {
			left -= d
		}
		if j == a.j {
			break
		}
		p = q
	}
	n := s.nodes[a.j]
	if a.toSource {
		n = source
	}
	if d, ok := s.dist[n]; ok && (a.reverse || remaining < eps) && d+remaining < s.limit-eps {
		c.valid = false
	}
	return c
}

func (s *search) batch(ctx context.Context, jobs []arc, sample bool) error {
	if len(jobs) == 0 {
		return ctx.Err()
	}
	results := make([]clipped, len(jobs))
	// No worker owns a direction. Every item is one route in this round.
	n := min(max(1, s.workers), len(jobs))
	if n == 1 {
		for i, a := range jobs {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			results[i] = s.clip(a)
		}
	} else {
		work := make(chan int, len(jobs))
		for i := range jobs {
			work <- i
		}
		close(work)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range work {
					if ctx.Err() != nil {
						return
					}
					results[j] = s.clip(jobs[j])
				}
			}()
		}
		wg.Wait()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for i, c := range results {
		if s.area != nil {
			a := jobs[i]
			p := s.first(a)
			for j, step := a.i+a.step(), a.step(); j != c.last; j += step {
				q := s.at(j)
				s.area.stroke(p, q)
				p = q
			}
			s.area.stroke(p, c.end)
		}
		pt := c.end.round()
		if c.valid && !s.seen[pt] {
			s.seen[pt] = true
			if sample {
				s.samples = append(s.samples, pt)
			}
		}
	}
	return nil
}
