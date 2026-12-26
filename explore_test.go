package main

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

var sites = []struct {
	name   string
	origin point
}{
	{"beijing-haidian", point{116.320, 39.983}},
	{"beijing-huairou", point{116.632, 40.316}},
	{"shanghai-xuhui", point{121.438, 31.191}},
	{"shanghai-qingpu", point{121.122, 31.151}},
	{"shenzhen-luohu", point{114.119, 22.547}},
	{"shenzhen-dapeng", point{114.478, 22.594}},
}

// Compare both directions. An empty output misses every reference point.
type quality struct {
	covered, near     int
	missedMax, offMax float64
}

func score(ref, got []point) quality {
	if slices.Equal(ref, got) {
		return quality{covered: len(ref), near: len(got)}
	}
	from := make([]float64, len(ref))
	to := make([]float64, len(got))
	for i := range to {
		to[i] = math.Inf(1)
	}
	for i, p := range ref {
		from[i] = math.Inf(1)
		for j, q := range got {
			d := length(p, q)
			from[i] = min(from[i], d)
			to[j] = min(to[j], d)
		}
	}
	var v quality
	for _, d := range from {
		if d <= 300 {
			v.covered++
		}
		v.missedMax = max(v.missedMax, d)
	}
	for _, d := range to {
		if d <= 300 {
			v.near++
		}
		v.offMax = max(v.offMax, d)
	}
	return v
}

func TestCoverageDirections(t *testing.T) {
	ref := []point{{0, 0}, {1000 / meters, 0}}
	v := score(ref, []point{{299 / meters, 0}, {-301 / meters, 0}})
	if v.covered != 1 || v.near != 1 || math.Abs(v.missedMax-701) > eps || math.Abs(v.offMax-301) > eps {
		t.Fatal(v)
	}
	if empty := score(ref, nil); empty.covered != 0 || !math.IsInf(empty.missedMax, 1) {
		t.Fatal(empty)
	}
}

type trial struct {
	algo     string
	workers  int
	observed *search
	cuts     []point
	times    []float64
}

func (f *frontier) query(g *graph, m match, d, a float64, algo string) (*search, error) {
	ctx := context.Background()
	switch algo {
	case "shared", "radial":
		return g.radial(ctx, m, d, a, algo == "shared")
	case "bucket", "full":
		s, err := g.rangeSearch(ctx, m, d, a, algo == "full")
		if err == nil {
			s.visits = len(s.dist) - 1
		}
		return s, err
	case "dense16":
		f.width, f.fifo = 16, false
	case "fifo50":
		f.width, f.fifo = 50, true
	case "fifo300":
		f.width, f.fifo = 300, true
	default:
		panic(algo)
	}
	return f.run(ctx, g, m, d, a)
}

func TestExploreOSM(t *testing.T) {
	dir := os.Getenv("EXPLORE_OSM")
	if dir == "" {
		t.Skip("set EXPLORE_OSM")
	}
	g, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	g.prepareWeights()
	f := frontier{dist: make([]float64, len(g.node))}
	rng := rand.New(rand.NewSource(261226))
	fmt.Println("CSV,site,lng,lat,snap_m,distance_m,angle_deg,workers,algorithm,ref_n,out_n,covered_300,near_300,max_miss_m,max_off_m,boundary_gap_deg,sample_n,sample_gap_deg,visits,rounds,stop,median_ms,run1_ms,run2_ms,run3_ms,run4_ms,run5_ms")
	for _, site := range sites {
		m, ok := g.snap(site.origin)
		if !ok {
			t.Fatal("no snap", site)
		}
		for _, d := range []float64{1000, 8000, 25000, 50000} {
			// Keep one full reference across all angles and worker counts.
			g.workers = 1
			oracle, err := g.rangeSearch(context.Background(), m, d, 5, true)
			if err != nil {
				t.Fatal(err)
			}
			ref := oracle.boundary()
			if len(ref) == 0 {
				t.Fatal("empty reference", site, d)
			}
			for _, a := range []float64{5, 15, 2} {
				var tests []trial
				for _, name := range []string{"full", "bucket", "shared", "radial", "dense16", "fifo50", "fifo300"} {
					for _, w := range []int{1, 2, 4, 8} {
						tests = append(tests, trial{algo: name, workers: w})
					}
				}
				for round := 0; round <= 5; round++ {
					for _, idx := range rng.Perm(len(tests)) {
						x := &tests[idx]
						g.workers = x.workers
						start := time.Now()
						s, err := f.query(g, m, d, a, x.algo)
						if err != nil {
							t.Fatal(err)
						}
						cuts := s.boundary()
						ms := float64(time.Since(start)) / 1e6
						if round == 0 {
							// Retain only comparison fields, not the national graph work queues.
							x.cuts = cuts
							x.observed = &search{visits: s.visits, stop: s.stop, layer: layer{gap: s.gap, samples: s.samples, sizes: s.sizes}}
						} else {
							x.times = append(x.times, ms)
							if !x.matches(s, cuts) {
								t.Fatal("unstable", site, d, a, x.algo, x.workers)
							}
						}
					}
				}
				var v quality
				for i, x := range tests {
					s := x.observed
					if x.workers == 1 {
						v = score(ref, x.cuts)
						switch x.algo {
						case "full", "bucket", "dense16":
							if !slices.Equal(ref, x.cuts) {
								t.Fatal("exact mismatch", site, d, a, x.algo, len(ref), len(x.cuts), v)
							}
						case "radial", "shared":
							if v.offMax > .05 {
								t.Fatal("off boundary", site, d, a, x.algo, v)
							}
						}
					} else if !tests[i-1].matches(s, x.cuts) {
						t.Fatal("worker divergence", site, d, a, x.algo, x.workers)
					}
					_, gap := gaps(m.p, slices.Clone(x.cuts), a)
					_, sampleGap := gaps(m.p, slices.Clone(s.samples), a)
					if math.Abs(sampleGap-s.gap) > eps || len(s.sizes) > maxRounds {
						t.Fatal("bad rounds", site, d, a, x.algo, s.gap, sampleGap)
					}
					times := slices.Clone(x.times)
					slices.Sort(times)
					fmt.Printf("CSV,%s,%.3f,%.3f,%.3f,%.0f,%.0f,%d,%s,%d,%d,%d,%d,%.4f,%.4f,%.3f,%d,%.3f,%d,%s,%s,%.4f", site.name, site.origin[0], site.origin[1], m.offset, d, a, x.workers, x.algo, len(ref), len(x.cuts), v.covered, v.near, v.missedMax, v.offMax, gap, len(s.samples), s.gap, s.visits, strings.Trim(fmt.Sprint(s.sizes), "[]"), s.stop, times[2])
					for _, ms := range x.times {
						fmt.Printf(",%.4f", ms)
					}
					fmt.Println()
				}
			}
		}
	}
}

func (x trial) matches(s *search, cuts []point) bool {
	o := x.observed
	return slices.Equal(x.cuts, cuts) && slices.Equal(o.samples, s.samples) && slices.Equal(o.sizes, s.sizes) && o.gap == s.gap && o.visits == s.visits && o.stop == s.stop
}
