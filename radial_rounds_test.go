package main

import (
	"context"
	"math"
	"slices"
	"testing"
)

// Two winding arms reach the north and east circle targets via elbows
// at 330° and 60°. Their actual cuts leave a gap straddling north. The
// third arm is found only by aiming at the midpoint of that gap (15°).
func TestRadialRefinesAcrossNorth(t *testing.T) {
	polar := func(angle, r float64) point { return point{r * math.Sin(angle*rad), r * math.Cos(angle*rad)} }
	g := road(point{}, polar(330, 1005), polar(0, 1000),
		point{}, polar(60, 1005), polar(90, 1000),
		point{}, polar(16, 700), polar(15, 1010))
	g.polyPtr = []int64{0, 3, 6, 9}
	g.nodes = []uint32{0, 1, none, 0, 2, none, 0, 3, none}
	g.node = []byte{1, 1, 1, 1}
	g.way = []byte{1, 1, 1}
	g.boxes = append(g.boxes, -1, -1, 1, 1, -1, -1, 1, 1)
	g.oneway = []byte{1, 1, 1}
	g.reverse = []byte{0, 0, 0}
	g.nodePtr = []int64{0, 3, 4, 5, 6}
	g.wayPtr = []int64{0, 2, 4, 6}
	g.ways = []uint32{0, 1, 2, 0, 1, 2}
	g.positions = []uint32{0, 0, 0, 1, 1, 1}
	g.points = []uint32{0, 1, 0, 1, 0, 1}
	g.prepareWeights()
	m, ok := g.snap(point{})
	if !ok {
		t.Fatal("no match")
	}
	ref, err := g.rangeSearch(context.Background(), m, 1000, 45, false)
	if err != nil {
		t.Fatal(err)
	}
	want := ref.boundary()
	if len(want) != 3 {
		t.Fatal(want)
	}
	for _, shared := range []bool{false, true} {
		for _, w := range []int{1, 4} {
			g.workers = w
			s, err := g.radial(context.Background(), m, 1000, 45, shared)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(want, s.boundary()) || !slices.Equal(s.sizes, []int{8, 2, 1}) ||
				s.stop != "no_progress" || math.Abs(s.gap-270) > .01 {
				t.Fatalf("shared %t, workers %d, cuts %v, rounds %v, gap %v, stop %s", shared, w, s.boundary(), s.sizes, s.gap, s.stop)
			}
		}
	}
}

func TestCircleAndUnreachableTargets(t *testing.T) {
	o := point{116.32, 39.983}
	for _, angle := range []float64{0, 1, 89, 180, 270, 359} {
		p := circleTarget(o, 50000, angle)
		if math.Abs(length(o, p)-50000) > eps {
			t.Fatal(angle, p)
		}
	}
	g := road(point{-10, 0}, point{10, 0})
	m, ok := g.snap(point{})
	if !ok {
		t.Fatal("no match")
	}
	for _, shared := range []bool{false, true} {
		s, err := g.radial(context.Background(), m, 1000, 7, shared)
		if err != nil || !slices.Equal(s.sizes, []int{52}) || s.stop != "no_progress" || len(s.boundary()) != 0 || s.gap != 360 {
			t.Fatal(s, err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := g.radial(ctx, m, 1000, 7, shared); err != context.Canceled {
			t.Fatal(err)
		}
	}
}
