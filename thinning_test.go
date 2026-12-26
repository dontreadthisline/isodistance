package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"slices"
	"testing"
	"time"
)

// Preserve the exact cut locations. Discard only points within 300 m of
// a retained one, never of an already discarded point. A latitude band
// excludes distant points without relying on a longitude projection.
func thin300(cuts []point) []point {
	bands := make(map[int][]point)
	kept := make([]point, 0, len(cuts))
next:
	for _, p := range cuts {
		y := int(math.Floor(p[1] * meters / 300))
		for b := y - 1; b <= y+1; b++ {
			for _, q := range bands[b] {
				if length(p, q) <= 300 {
					continue next
				}
			}
		}
		bands[y] = append(bands[y], p)
		kept = append(kept, p)
	}
	return kept
}

func TestThin300(t *testing.T) {
	a, b, c := point{0, -1 / meters}, point{0, 249 / meters}, point{0, 499 / meters}
	if got := thin300([]point{a, b, c}); !slices.Equal(got, []point{a, c}) {
		t.Fatal(got)
	}
}

func TestPointsOnlyOSM(t *testing.T) {
	dir := os.Getenv("POINTS_OSM")
	if dir == "" {
		t.Skip("set POINTS_OSM")
	}
	g, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	g.prepareWeights()
	g.workers = 4
	// Reference without the compiled adjacency/weight shortcuts.
	literal := *g
	literal.offsets, literal.edges, literal.workers = nil, nil, 1
	f := frontier{dist: make([]float64, len(g.node)), width: 16}
	rng := rand.New(rand.NewSource(261226))
	fmt.Println("CSV,site,distance_m,algorithm,ref_n,out_n,covered_300,max_miss_m,max_off_m,boundary_gap_deg,coord_bytes,median_ms,run1_ms,run2_ms,run3_ms,run4_ms,run5_ms")
	for _, site := range sites {
		m, ok := g.snap(site.origin)
		if !ok {
			t.Fatal(site)
		}
		for _, d := range []float64{1000, 8000, 25000, 50000} {
			oracle, err := literal.rangeSearch(context.Background(), m, d, 5, true)
			if err != nil {
				t.Fatal(err)
			}
			ref := oracle.boundary()
			var rows [4]trial
			for round := 0; round <= 5; round++ {
				for _, i := range rng.Perm(len(rows)) {
					x := &rows[i]
					x.algo = []string{"bucket", "dense16", "once", "thin300"}[i]
					f.pointsOnly = i >= 2
					start := time.Now()
					var s *search
					if i == 0 {
						s, err = g.rangeSearch(context.Background(), m, d, 5, false)
					} else {
						s, err = f.run(context.Background(), g, m, d, 5)
					}
					if err != nil {
						t.Fatal(err)
					}
					if i == 3 {
						clear(s.seen)
						for _, p := range thin300(s.samples) {
							s.seen[p] = true
						}
					}
					cuts := s.boundary()
					ms := float64(time.Since(start)) / 1e6
					if round == 0 {
						x.cuts = cuts
						continue
					}
					if !slices.Equal(x.cuts, cuts) {
						t.Fatal("unstable", site, d, x.algo)
					}
					x.times = append(x.times, ms)
				}
			}
			for _, x := range rows {
				v := score(ref, x.cuts)
				if v.covered != len(ref) || v.offMax != 0 || x.algo != "thin300" && !slices.Equal(ref, x.cuts) {
					t.Fatal(site, d, x.algo, v)
				}
				_, gap := gaps(m.p, slices.Clone(x.cuts), 5)
				coords, err := json.Marshal(x.cuts)
				if err != nil {
					t.Fatal(err)
				}
				times := slices.Clone(x.times)
				slices.Sort(times)
				fmt.Printf("CSV,%s,%.0f,%s,%d,%d,%d,%.4f,%.4f,%.3f,%d,%.4f", site.name, d, x.algo, len(ref), len(x.cuts), v.covered, v.missedMax, v.offMax, gap, len(coords), times[2])
				for _, ms := range x.times {
					fmt.Printf(",%.4f", ms)
				}
				fmt.Println()
			}
		}
	}
}
