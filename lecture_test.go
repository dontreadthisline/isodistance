package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"
)

// Regenerate the compact, projected teaching data without a running HTTP server.
func TestLecture(t *testing.T) {
	out := os.Getenv("LECTURE_OUTPUT")
	if out == "" {
		t.Skip("set LECTURE_OUTPUT and OSR_DATA")
	}
	g, err := load(os.Getenv("OSR_DATA"))
	if err != nil {
		t.Fatal(err)
	}
	g.prepareWeights()
	g.workers = 1
	m, ok := g.snap(point{116.42, 39.93})
	if !ok {
		t.Fatal("snap")
	}
	ctx := context.Background()
	data := map[string]any{}
	for _, r := range []float64{1000, 2000, 3000} {
		grid := newGrid(m.p, r)
		project := func(ps []point) [][2]int {
			xy := make([][2]int, 0, len(ps))
			for _, p := range ps {
				x, y := grid.project(p)
				xy = append(xy, [2]int{int(x * grid.cell), int(y * grid.cell)})
			}
			return xy
		}
		full, e := g.rangeSearch(ctx, m, r, 5, false)
		if e != nil {
			t.Fatal(e)
		}
		row := map[string]any{"all": project(full.boundary()), "samples": project(full.samples)}
		for _, angle := range []float64{5, 10, 15, 30} {
			s, e := g.radial(ctx, m, r, angle, false)
			if e != nil {
				t.Fatal(e)
			}
			row[fmt.Sprint(angle)] = map[string]any{"cuts": project(s.boundary()), "rounds": s.sizes, "stop": s.stop, "gap": math.Round(s.gap*100) / 100}
			t.Log(r, angle, len(full.boundary()), len(s.boundary()), s.sizes, s.stop, s.gap)
		}
		data[fmt.Sprint(r)] = row
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(out, append([]byte("window.rideData="), append(b, ';', '\n')...), 0644); err != nil {
		t.Fatal(err)
	}
}

// Exercise the actual clipper on the street in chapter 2. Virtual endpoint
// allows exact double-precision metre coordinates at the equator.
func TestLectureStreet(t *testing.T) {
	for _, tc := range []struct {
		r       float64
		reverse bool
		valid   bool
	}{
		{40, true, true}, {70, true, true}, {90, true, true}, {95, true, false},
		{129, false, true}, {130, false, false},
	} {
		g := &graph{lng: []float32{0, 0}, lat: []float32{0, 0}, nodes: []uint32{0, 1}}
		s := search{graph: g, limit: tc.r, dist: map[uint32]float64{source: 50}}
		s.start.p = point{100 / meters, 0}
		got := s.clip(arc{i: 0, j: 1, toSource: true, reverse: tc.reverse, budget: tc.r - 30})
		if got.valid != tc.valid || math.Abs(got.end[0]*meters-(tc.r-30)) > 1e-6 {
			t.Fatalf("%+v: %+v", tc, got)
		}
	}
}
