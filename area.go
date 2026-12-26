package main

import "math"

// A road-density footprint is only a visual aid. The search never reads it.
// Cell size scales with the budget so a 50 km query still fits in ~540² cells.
type grid struct {
	origin    point
	cell, cos float64
	size      int
	pixels    []bool
}

func newGrid(o point, d float64) *grid {
	cell := max(1., d/256)
	n := 2*int(math.Ceil(d/cell*1.04)) + 19
	return &grid{o, cell, math.Cos(o[1] * rad), n, make([]bool, n*n)}
}
func (g *grid) project(p point) (float64, float64) {
	return (p[0] - g.origin[0]) * meters * g.cos / g.cell, (p[1] - g.origin[1]) * meters / g.cell
}
func (g *grid) stroke(p, q point) {
	x, y := g.project(p)
	u, v := g.project(q)
	span := max(math.Abs(x-u), math.Abs(y-v))
	// Most projected segments are shorter than one cell at large radii.
	// Preserve both endpoint pixels without the interpolation loop.
	if span <= 1 {
		g.mark(x, y)
		g.mark(u, v)
		return
	}
	n := int(math.Ceil(span))
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		g.mark(x+(u-x)*t, y+(v-y)*t)
	}
}
func (g *grid) mark(x, y float64) {
	a, b := int(math.Round(x))+g.size/2, int(math.Round(y))+g.size/2
	if a >= 4 && b >= 4 && a < g.size-4 && b < g.size-4 {
		g.pixels[b*g.size+a] = true
	}
}

type vertex struct{ x, y int }

// Dilate roads by three cells, then trace half-cell contours (marching
// squares). At diagonal contacts connect the road pixels, not the voids.
// The source component is connected, so the largest ring encloses the holes.
func (g *grid) rings() [][]point {
	n := g.size
	mask := make([]bool, n*n)
	for i, on := range g.pixels {
		if !on {
			continue
		}
		for dy := -3; dy <= 3; dy++ {
			for dx := -3; dx <= 3; dx++ {
				if dx*dx+dy*dy <= 10 {
					mask[i+dy*n+dx] = true
				}
			}
		}
	}
	// At most one directed exit per half-cell. Encode a delta in
	// [-2,2] x [-2,2] as a byte (zero means unused or already traced).
	stride := 2 * n
	next := make([]byte, stride*stride)
	link := func(a, b vertex) { next[a.y*stride+a.x] = byte(1 + (b.y-a.y+2)*5 + (b.x - a.x + 2)) }
	for y := 0; y < n-1; y++ {
		for x := 0; x < n-1; x++ {
			i := y*n + x
			a, b, c, d := mask[i], mask[i+1], mask[i+n+1], mask[i+n]
			if a == b && b == c && c == d {
				continue
			}
			left, right := vertex{2 * x, 2*y + 1}, vertex{2*x + 2, 2*y + 1}
			bottom, top := vertex{2*x + 1, 2 * y}, vertex{2*x + 1, 2*y + 2}
			// Directed edges with the interior on the left.
			if a && !b {
				if c {
					link(bottom, right)
				} else if d {
					link(bottom, top)
				} else {
					link(bottom, left)
				}
			}
			if b && !c {
				if d {
					link(right, top)
				} else if a {
					link(right, left)
				} else {
					link(right, bottom)
				}
			}
			if c && !d {
				if a {
					link(top, left)
				} else if b {
					link(top, bottom)
				} else {
					link(top, right)
				}
			}
			if d && !a {
				if b {
					link(left, bottom)
				} else if c {
					link(left, right)
				} else {
					link(left, top)
				}
			}
		}
	}
	rings := [][]point{}
	// Preserve row order. The exterior comes before any holes.
	for offset, dir := range next {
		if dir == 0 {
			continue
		}
		start := vertex{offset % stride, offset / stride}
		ring := []point{}
		cur := start
		var last vertex
		for {
			idx := cur.y*stride + cur.x
			code := int(next[idx]) - 1
			if code < 0 {
				panic("open raster contour")
			}
			next[idx] = 0
			direction := vertex{code%5 - 2, code/5 - 2}
			v := vertex{cur.x + direction.x, cur.y + direction.y}
			if direction != last {
				dx, dy := float64(cur.x)/2-float64(n/2), float64(cur.y)/2-float64(n/2)
				ring = append(ring, point{g.origin[0] + dx*g.cell/(meters*g.cos), g.origin[1] + dy*g.cell/meters}.round())
			}
			last, cur = direction, v
			if cur == start {
				break
			}
		}
		rings = append(rings, append(ring, ring[0]))
	}
	return rings
}
