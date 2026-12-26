package main

import (
	"context"
	"math"
	"sort"
)

const maxRounds = 8

func bearing(o, p point) float64 {
	a := math.Atan2((p[0]-o[0])*math.Cos(o[1]*rad), p[1]-o[1]) / rad
	if a < 0 {
		a += 360
	}
	return a
}

type gap struct{ start, width float64 }

// Order by the actual cuts, including the final gap across north.
func gaps(o point, points []point, angle float64) ([]gap, float64) {
	if len(points) == 0 {
		return []gap{{0, 360}}, 360
	}
	sort.Slice(points, func(i, j int) bool { return bearing(o, points[i]) < bearing(o, points[j]) })
	var out []gap
	largest := 0.
	prev := bearing(o, points[len(points)-1]) - 360
	for _, p := range points {
		a := bearing(o, p)
		w := a - prev
		if w > angle {
			out = append(out, gap{prev, w})
		}
		largest = max(largest, w)
		prev = a
	}
	return out, largest
}

type candidate struct {
	route         arc
	angle, radius float64
	used          bool
}

// Choose one route in each initial angular interval, then aim at the
// centre of each remaining gap. The uncut endpoint is just an estimate.
func pick(pool []candidate, targets []gap, limit float64) []arc {
	var jobs []arc
	for _, t := range targets {
		best := -1
		score := math.Inf(1)
		for _, offset := range []float64{0, 360} {
			lo := t.start + offset
			hi := lo + t.width
			if hi <= 0 || lo >= 360 {
				continue
			}
			i := sort.Search(len(pool), func(i int) bool { return pool[i].angle >= lo })
			for ; i < len(pool) && pool[i].angle < hi; i++ {
				c := pool[i]
				if c.used {
					continue
				}
				// Squared distance to the ideal circle target in local coordinates.
				d := (limit-c.radius)*(limit-c.radius) + 2*limit*c.radius*(1-math.Cos((c.angle-lo-t.width/2)*rad))
				if d < score {
					best, score = i, d
				}
			}
		}
		if best >= 0 {
			pool[best].used = true
			jobs = append(jobs, pool[best].route)
		}
	}
	return jobs
}

func (s *search) rounds(ctx context.Context, angle float64) error {
	pool := make([]candidate, len(s.pending))
	for i, a := range s.pending {
		p := s.endpoint(a)
		pool[i] = candidate{route: a, angle: bearing(s.start.p, p), radius: length(s.start.p, p)}
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].angle < pool[j].angle })
	var targets []gap
	for a := 0.; a < 360; a += angle {
		targets = append(targets, gap{a, min(angle, 360-a)})
	}
	for len(targets) > 0 && len(s.sizes) < maxRounds {
		jobs := pick(pool, targets, s.limit)
		if len(jobs) == 0 {
			break
		}
		s.sizes = append(s.sizes, len(jobs))
		if err := s.batch(ctx, jobs, true); err != nil {
			return err
		}
		targets, s.gap = gaps(s.start.p, s.samples, angle)
	}
	// Complete the independent full-boundary layer. Long or winding tails
	// may end outside a gap even though their cut is inside it.
	var rest []arc
	for _, c := range pool {
		if !c.used {
			rest = append(rest, c.route)
		}
	}
	s.rest = len(rest)
	if err := s.batch(ctx, rest, false); err != nil {
		return err
	}
	if s.gap > angle {
		s.fillGaps(angle)
	}
	return nil
}

// Fill residual gaps by walking the complete sorted ring once. If the
// nearest unused cut is already too far, take it and report the real gap.
func (s *search) fillGaps(angle float64) {
	type entry struct {
		p point
		a float64
	}
	chosen := map[point]bool{}
	for _, p := range s.samples {
		chosen[p] = true
	}
	all := make([]entry, 0, len(s.seen))
	for p := range s.seen {
		all = append(all, entry{p, bearing(s.start.p, p)})
	}
	if len(all) == 0 {
		return
	}
	sort.Slice(all, func(i, j int) bool {
		x, y := all[i], all[j]
		if x.a != y.a {
			return x.a < y.a
		}
		if x.p[0] != y.p[0] {
			return x.p[0] < y.p[0]
		}
		return x.p[1] < y.p[1]
	})
	var seeds []int
	for i, c := range all {
		if chosen[c.p] {
			seeds = append(seeds, i)
		}
	}
	if len(seeds) == 0 {
		seeds = append(seeds, 0)
	}
	end := len(all)
	for _, c := range all[:seeds[0]+1] {
		c.a += 360
		all = append(all, c)
	}
	seeds = append(seeds, end+seeds[0])
	s.samples = nil
	s.gap = 0
	for k, stop := range seeds[1:] {
		for i := seeds[k]; i < stop; {
			s.samples = append(s.samples, all[i].p)
			j := i + 1
			for j < stop && all[j+1].a-all[i].a <= angle {
				j++
			}
			s.gap = max(s.gap, all[j].a-all[i].a)
			i = j
		}
	}
}
