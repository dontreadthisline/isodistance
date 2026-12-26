package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestRadial(t *testing.T) {
	g := road(point{-500, 0}, point{500, 0})
	m, _ := g.snap(point{})
	g.workers = 4
	for _, shared := range []bool{false, true} {
		s, err := g.radial(context.Background(), m, 100, 5, shared)
		if err != nil || s.sizes[0] != 72 || s.gap < 179 || s.stop == "covered" {
			t.Fatalf("%v %v", s, err)
		}
		check(t, s.boundary(), point{-100, 0}, point{100, 0})
	}
	g.oneway[0] = 1
	s, _ := g.radial(context.Background(), m, 100, 10, false)
	check(t, s.boundary(), point{100, 0})
}

func TestCompareAlgorithms(t *testing.T) {
	dir := os.Getenv("COMPARE_OSM")
	if dir == "" {
		t.Skip("set COMPARE_OSM")
	}
	g, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	g.prepareWeights()
	g.workers = 4
	ctx := context.Background()
	for _, o := range []point{{116.42, 39.93}, {121.48, 31.23}, {114.05, 22.54}} {
		m, _ := g.snap(o)
		for _, d := range []float64{3000, 10000, 50000} {
			var full, ref []point
			for _, algo := range []string{"full", "bucket", "shared", "radial"} {
				var times []float64
				var s *search
				for i := 0; i < 8; i++ {
					start := time.Now()
					if algo == "full" || algo == "bucket" {
						s, err = g.rangeSearch(ctx, m, d, 5, algo == "full")
						s.visits = len(s.dist) - 1
					} else {
						s, err = g.radial(ctx, m, d, 5, algo == "shared")
					}
					if err != nil {
						t.Fatal(err)
					}
					got := s.boundary()
					if i > 0 {
						times = append(times, float64(time.Since(start))/1e6)
					}
					if i == 0 {
						ref = got
					} else if !slices.Equal(ref, got) {
						t.Fatal("nondeterministic")
					}
				}
				if algo == "full" {
					full = ref
				}
				worst := 0.
				for _, p := range ref {
					near := 1e8
					for _, q := range full {
						near = min(near, length(p, q))
					}
					worst = max(worst, near)
				}
				if algo == "bucket" && !slices.Equal(full, ref) {
					t.Fatal("bucket result mismatch")
				}
				covered := 0
				for _, q := range full {
					for _, p := range ref {
						if length(p, q) <= 300 {
							covered++
							break
						}
					}
				}
				sort.Float64s(times)
				fmt.Printf("DATA,%.2f,%.2f,%.0f,%s,%.3f,%d,%d,%.2f,%d,%.4f,%d,%v,%v\n", o[0], o[1], d, algo, times[len(times)/2], len(ref), len(full), s.gap, s.visits, worst, covered, s.sizes, times)
				if worst > .05 {
					t.Fatal("off boundary")
				}
			}
		}
	}
}

func TestAlgorithmAPI(t *testing.T) {
	g := road(point{-500, 0}, point{500, 0})
	h := g.handler()
	for _, name := range []string{"", "bucket", "full", "radial", "shared", "bad"} {
		w := httptest.NewRecorder()
		body := fmt.Sprintf(`{"lng":0,"lat":0,"distance_m":100,"angle_deg":10,"algorithm":%q}`, name)
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/isodistance", strings.NewReader(body)))
		if name == "bad" {
			if w.Code != 400 {
				t.Fatal(w.Code)
			}
			continue
		}
		if name == "" {
			name = "bucket"
		}
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"algorithm":"`+name+`"`) || !strings.Contains(w.Body.String(), `"point_count":2`) {
			t.Fatal(w.Body.String())
		}
	}
}
