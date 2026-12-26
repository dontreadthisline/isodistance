package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"math"
	"net/http"
	"runtime"
	"time"
)

type request struct {
	Algorithm string   `json:"algorithm"`
	Lng       *float64 `json:"lng"`
	Lat       *float64 `json:"lat"`
	Distance  *float64 `json:"distance_m"`
	Angle     *float64 `json:"angle_deg"`
}
type obj = map[string]any

func feature(kind, shape string, coords any) obj {
	return obj{"type": "Feature", "properties": obj{"kind": kind}, "geometry": obj{"type": shape, "coordinates": coords}}
}
func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
func (g *graph) handler() http.Handler {
	mux := http.NewServeMux()
	busy := make(chan struct{}, 2)
	mux.HandleFunc("GET /api/isodistance/health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, obj{"status": "ok", "profile": "bike", "ways": len(g.way), "nodes": len(g.node)})
	})
	mux.HandleFunc("POST /api/isodistance", func(w http.ResponseWriter, r *http.Request) {
		begin := time.Now()
		var req request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF || req.Lng == nil || req.Lat == nil || req.Distance == nil || math.Abs(*req.Lng) > 180 || math.Abs(*req.Lat) > 90 || *req.Distance < 0 || *req.Distance > 50000 {
			respond(w, 400, obj{"error": "请提供有效的 lng、lat 和 0–50000 米的 distance_m"})
			return
		}
		angle := 5.
		if req.Angle != nil {
			angle = *req.Angle
		}
		if angle < 1 || angle > 45 {
			respond(w, 400, obj{"error": "angle_deg 需要在 1–45 度之间"})
			return
		}
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			respond(w, 503, obj{"error": "正在处理其他查询，请稍后重试"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		m, ok := g.snap(point{*req.Lng, *req.Lat})
		if !ok {
			respond(w, 422, obj{"error": "250 米内没有可骑行的道路，请在道路附近重新选点"})
			return
		}
		var s *search
		var err error
		switch req.Algorithm {
		case "", "bucket", "full":
			if req.Algorithm == "" {
				req.Algorithm = "bucket"
			}
			s, err = g.rangeSearch(ctx, m, *req.Distance, angle, req.Algorithm == "full")
			if err == nil {
				s.visits = len(s.dist) - 1
				s.stop = "full"
			}
		case "radial", "shared":
			s, err = g.radial(ctx, m, *req.Distance, angle, req.Algorithm == "shared")
		default:
			respond(w, 400, obj{"error": "algorithm 可选 bucket、radial、shared、full"})
			return
		}
		if err != nil {
			respond(w, 504, obj{"error": "查询已取消或超时，请缩短距离后重试"})
			return
		}
		cuts := s.boundary()
		outer, gap := s.samples, s.gap
		f := []obj{feature("center", "Point", m.p)}
		cell := 0.
		if s.area != nil {
			cell = s.area.cell
			if rings := s.area.rings(); len(rings) > 0 {
				f = append(f, feature("area", "Polygon", rings), feature("outline", "LineString", rings[0]))
			}
		}
		if len(cuts) > 0 {
			f = append(f, feature("boundary", "MultiPoint", cuts))
		}
		if len(outer) > 0 {
			f = append(f, feature("samples", "MultiPoint", outer))
		}
		respond(w, 200, obj{"type": "FeatureCollection", "features": f, "metadata": obj{
			"profile": "bike", "distance_m": s.limit, "snap_m": m.offset, "snapped": m.p, "angle_deg": angle,
			"point_count": len(cuts), "sample_count": len(outer), "max_gap_deg": gap, "coverage_complete": gap <= angle,
			"round_sizes": s.sizes, "remaining_routes": s.rest, "clip_workers": g.workers, "algorithm": req.Algorithm, "stop_reason": s.stop, "visited_nodes": s.visits, "cell_m": cell, "elapsed_ms": time.Since(begin).Milliseconds(),
		}})
	})
	return mux
}
func main() {
	data := flag.String("data", "../../data/osr-extract", "py-osr v1 extract")
	listen := flag.String("listen", "127.0.0.1:8500", "HTTP address")
	workers := flag.Int("workers", min(4, runtime.GOMAXPROCS(0)), "maximum parallel route clips per round")
	flag.Parse()
	if *workers < 1 || *workers > 16 {
		log.Fatal("workers must be in 1..16")
	}
	g, err := load(*data)
	if err != nil {
		log.Fatal(err)
	}
	g.prepareWeights()
	g.workers = *workers

	log.Printf("isodistance: shared search, %d clip workers, %d ways, listening on %s", g.workers, len(g.way), *listen)
	srv := http.Server{Addr: *listen, Handler: g.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
