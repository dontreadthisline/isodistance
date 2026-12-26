package main

import "math"

// A single open set for all directions. The straight-line distance still
// needed to reach the ideal circle is consistent by the triangle inequality.
// It only prioritises exploration. A winding road can use the entire budget
// far inside the circle, so only g (never f) can prune a junction.
func (s *search) priority(p point, d float64) float64 {
	return d + math.Max(0, s.limit-length(s.start.p, p))
}
