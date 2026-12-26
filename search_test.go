package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Coordinates in metres at the equator. A shape point with no junction
// appears on just one way and deliberately has no node in the CSR.
func road(coords ...point) *graph {
	g := &graph{way: []byte{1}, oneway: []byte{0}, reverse: []byte{0}, polyPtr: []int64{0, int64(len(coords))}, boxes: []float32{-1, -1, 1, 1}}
	for _, p := range coords {
		g.lng = append(g.lng, float32(p[0]/meters))
		g.lat = append(g.lat, float32(p[1]/meters))
		g.nodes = append(g.nodes, none)
	}
	return g
}
func query(t *testing.T, g *graph, x, d float64) []point {
	t.Helper()
	m, ok := g.snap(point{x / meters, 0})
	if !ok {
		t.Fatal("no match")
	}
	s, e := g.run(context.Background(), m, d)
	if e != nil {
		t.Fatal(e)
	}
	return s.boundary()
}
func check(t *testing.T, got []point, want ...point) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i, p := range got {
		if math.Hypot(p[0]*meters-want[i][0], p[1]*meters-want[i][1]) > .02 {
			t.Errorf("got %v want %v", p, want[i])
		}
	}
}
func TestBendAndAccess(t *testing.T) {
	g := road(point{-200, 0}, point{100, 0}, point{100, 200})
	check(t, query(t, g, 0, 150), point{-150, 0}, point{100, 50})
	check(t, query(t, g, 0, 0), point{0, 0})
	check(t, query(t, g, 0, 50000))
	g.oneway[0] = 1
	check(t, query(t, g, 0, 150), point{100, 50})
	g.reverse[0] = 1
	check(t, query(t, g, 0, 150), point{-150, 0})
	g.way[0] = 0
	if _, ok := g.snap(point{}); ok {
		t.Error("matched forbidden road")
	}
}
func TestJunction(t *testing.T) {
	g := road(point{-100, 0}, point{0, 0}, point{100, 0}, point{0, 0}, point{0, 100})
	g.polyPtr = []int64{0, 3, 5}
	g.nodes[1] = 0
	g.nodes[3] = 0
	g.node = []byte{1}
	g.way = []byte{1, 1}
	g.oneway = []byte{0, 0}
	g.reverse = []byte{0, 0}
	g.boxes = append(g.boxes, -1, -1, 1, 1)
	g.nodePtr = []int64{0, 2}
	g.wayPtr = []int64{0, 1, 2}
	g.ways = []uint32{0, 1}
	g.positions = []uint32{0, 0}
	g.points = []uint32{1, 0}
	check(t, query(t, g, -40, 80), point{0, 40}, point{40, 0})
	g.node[0] = 0
	check(t, query(t, g, -40, 80))
}
func TestLoopOppositeEnd(t *testing.T) {
	g := road(point{0, 0}, point{100, 0}, point{100, 100}, point{0, 100}, point{0, 0})
	g.nodes[0] = 0
	g.nodes[4] = 0
	g.node = []byte{1}
	g.nodePtr = []int64{0, 2}
	g.wayPtr = []int64{0, 2}
	g.ways = []uint32{0, 0}
	g.positions = []uint32{0, 1}
	g.points = []uint32{0, 4}
	check(t, query(t, g, 50, 150), point{0, 100}, point{100, 100})
	check(t, query(t, g, 50, 250))
	g.oneway[0] = 1
	check(t, query(t, g, 50, 250), point{0, 100})
}
func TestGaps(t *testing.T) {
	var p []point
	for i := 0; i < 360; i++ {
		a := rad * float64(i)
		p = append(p, point{math.Cos(a), math.Sin(a)})
	}
	out, gap := gaps(point{}, p, 5)
	if len(out) > 0 || gap > 5.0001 {
		t.Fatalf("gap %f", gap)
	}
	_, gap = gaps(point{}, []point{{1, 0}, {0, 1}}, 5)
	if gap != 270 {
		t.Fatal(gap)
	}
}
func TestHoles(t *testing.T) {
	g := newGrid(point{}, 100)
	pts := []point{{0, 0}, {.0005, 0}, {.0005, .0005}, {0, .0005}, {0, 0}}
	for i, p := range pts[1:] {
		g.stroke(pts[i], p)
	}
	rings := g.rings()
	if len(rings) != 2 {
		t.Fatal(len(rings))
	}
	for i, r := range rings {
		area := 0.
		for j, p := range r[1:] {
			area += r[j][0]*p[1] - p[0]*r[j][1]
		}
		if (i == 0) != (area > 0) || r[0] != r[len(r)-1] {
			t.Fatalf("ring %d invalid", i)
		}
	}
}
func TestHTTP(t *testing.T) {
	h := road(point{-100, 0}, point{100, 0}).handler()
	for body, want := range map[string]int{
		`{}`: 400, `{"lng":0,"lat":0,"distance_m":50001}`: 400, `{"lng":0,"lat":0,"distance_m":-1}`: 400, `{"lng":0,"lat":0,"distance_m":10,"angle_deg":0}`: 400,
		`{"lng":0,"lat":0,"distance_m":0}`: 200, `{"lng":2,"lat":2,"distance_m":20}`: 422, `{"lng":0,"lat":0,"distance_m":50000}`: 200,
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/isodistance", strings.NewReader(body)))
		if w.Code != want || !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
}
func TestChina(t *testing.T) {
	dir := os.Getenv("OSR_DATA")
	if dir == "" {
		t.Skip("set OSR_DATA for real OSM test")
	}
	g, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []point{{116.42, 39.93}, {121.48, 31.23}, {114.05, 22.54}} {
		m, ok := g.snap(o)
		if !ok {
			t.Fatal(o)
		}
		for _, d := range []float64{500, 3000, 50000} {
			s, err := g.run(context.Background(), m, d)
			if err != nil {
				t.Fatal(err)
			}
			p := s.boundary()
			if len(p) == 0 || len(s.area.rings()) == 0 {
				t.Fatal(o, d)
			}
			for _, c := range p {
				if length(m.p, c) > d+.05 {
					t.Errorf("outside budget: %v", c)
				}
			}
			t.Log(o, d, len(p), len(s.dist)-1)
		}
	}
}

// Approach a barrier on two arms of unequal length. The short approach
// cannot be used to enter the longer arm from its far end.
func TestBarrierOnLoop(t *testing.T) {
	g := road(point{0, 0}, point{100, 0}, point{100, 100}, point{0, 100}, point{0, 0})
	g.nodes[0] = 0
	g.nodes[4] = 0
	g.node = []byte{0}
	check(t, query(t, g, 20, 350), point{0, 30})
}

func TestParallel(t *testing.T) {
	dir := os.Getenv("OSR_DATA")
	if dir == "" {
		t.Skip("set OSR_DATA")
	}
	g, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Compare against an serial search without
	// any shortcut weights, using the same graph for two in-flight requests.
	g.prepareWeights()
	for _, o := range []point{{116.42, 39.93}, {121.48, 31.23}, {114.05, 22.54}} {
		m, ok := g.snap(o)
		if !ok {
			t.Fatal(o)
		}
		slow := *g
		slow.nearby = nil
		slow.workers = 1
		slow.edges, slow.offsets = nil, nil
		if ref, _ := slow.snap(o); ref != m {
			t.Fatalf("index changed snap: %v %v", ref, m)
		}
		g.workers = 3

		for _, d := range []float64{500, 3000, 50000} {
			ref, err := slow.run(context.Background(), m, d)
			if err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					s, err := g.run(context.Background(), m, d)
					if err != nil {
						t.Error(err)
						return
					}
					if !slices.Equal(s.samples, ref.samples) || !slices.Equal(s.sizes, ref.sizes) || !slices.Equal(s.area.pixels, ref.area.pixels) || !slices.Equal(s.boundary(), ref.boundary()) || len(s.dist) != len(ref.dist) {
						t.Errorf("worker divergence for %v %v", o, d)
					}
					for id, dist := range ref.dist {
						if got, ok := s.dist[id]; !ok || math.Abs(got-dist) > eps {
							t.Errorf("wrong distance at node %d: %v, expected %v", id, got, dist)
							return
						}
					}
				}()
			}
			wg.Wait()
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m, _ := g.snap(point{116.42, 39.93})
	if _, err = g.run(ctx, m, 50000); err != context.Canceled {
		t.Fatalf("cancellation: %v", err)
	}
}

// Returning only partway over an incoming segment changes the sample
// spacing used by stroke even though it cannot add a shortest-path cut.
func TestPartialReturnPixels(t *testing.T) {
	g := road(point{0, 0}, point{90, 37})
	g.nodes[1] = 0
	g.node = []byte{1}
	g.nodePtr = []int64{0, 1}
	g.wayPtr = []int64{0, 1}
	g.ways = []uint32{0}
	g.positions = []uint32{0}
	g.points = []uint32{1}
	m, ok := g.snap(point{})
	if !ok {
		t.Fatal("snap")
	}
	const limit = 135.
	s, err := g.run(context.Background(), m, limit)
	if err != nil {
		t.Fatal(err)
	}
	ref := newGrid(m.p, limit)
	end := g.at(1)
	ref.stroke(m.p, end)
	d := length(m.p, end)
	ref.stroke(end, end.mix(m.p, (limit-d)/d))
	if !slices.Equal(s.area.pixels, ref.pixels) {
		t.Fatal("partial return stroke changed")
	}
	if len(s.boundary()) != 0 {
		t.Fatal("reverse approach produced a false cut")
	}
}

func TestSnapAcrossTileEdge(t *testing.T) {
	g := road(point{20, -50}, point{20, 50})
	g.boxes = []float32{g.lng[0], g.lat[0], g.lng[1], g.lat[1]}
	origin := point{-10 / meters, 0}
	ref, ok := g.snap(origin)
	g.indexWays()
	got, indexed := g.snap(origin)
	if !ok || !indexed || got != ref {
		t.Fatalf("indexed snap: %v, want %v", got, ref)
	}
}

// Reach a northern road via its only entrance, a southern junction.
// With a smaller budget even returning to the equator would be too far.
func TestCrossSectorDetour(t *testing.T) {
	g := road(point{0, 0}, point{0, -30}, point{40, -30}, point{40, 20}, point{40, 100})
	g.nodes = []uint32{none, 0, none, 1, none}
	g.node = []byte{1, 1}
	g.nodePtr = []int64{0, 1, 2}
	g.wayPtr = []int64{0, 2}
	g.ways = []uint32{0, 0}
	g.positions = []uint32{0, 1}
	g.points = []uint32{1, 3}
	g.workers = 2
	g.prepareWeights()
	if math.Abs(g.edges[0].weight-90) > .01 {
		t.Fatal("shortcut lost a bend")
	}
	check(t, query(t, g, 0, 140), point{40, 40})
}

func (g *graph) run(ctx context.Context, m match, limit float64) (*search, error) {
	return g.runRounds(ctx, m, limit, 5)
}

func TestClipRounds(t *testing.T) {
	g := road(point{0, 0}, point{100, 0})
	g.workers = 4
	m, _ := g.snap(point{})
	s, err := g.runRounds(context.Background(), m, 30, 5)
	if err != nil || s.gap != 360 || len(s.sizes) != 1 || len(s.samples) != 1 {
		t.Fatalf("dead end: %v %v", s, err)
	}
	// Three routes in one initial interval. A second pass must select
	// another route in the 360-degree gap, including across north.
	g = road(point{0, 0}, point{1, 100}, point{0, 0}, point{2, 100}, point{0, 0}, point{3, 100})
	g.workers = 4
	s = &search{graph: g, start: match{p: point{}}, limit: 50, layer: layer{area: newGrid(point{}, 50), seen: map[point]bool{}, gap: 360}}
	for i := 0; i < 6; i += 2 {
		s.pending = append(s.pending, arc{i: i, j: i + 1, budget: 50})
	}
	if err = s.rounds(context.Background(), 5); err != nil || len(s.sizes) < 2 || s.sizes[0] != 1 || s.gap < 350 || len(s.seen) != 3 {
		t.Fatalf("sizes %v, gap %f, seen %v, err %v", s.sizes, s.gap, s.seen, err)
	}
}

func TestWrapAndFill(t *testing.T) {
	p := func(a float64) point { return point{math.Sin(a * rad), math.Cos(a * rad)} }
	s := &search{layer: layer{samples: []point{p(356), p(4)}, seen: map[point]bool{p(356): true, p(4): true, p(0): true, p(180): true}}}
	s.fillGaps(5)
	if len(s.samples) != 4 || math.Abs(s.gap-176) > 1e-6 {
		t.Fatalf("%v %.2f", s.samples, s.gap)
	}
}
