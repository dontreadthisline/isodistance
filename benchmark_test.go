package main

import (
	"context"
	"fmt"
	"os"
	"testing"
)

func BenchmarkStages(b *testing.B) {
	dir := os.Getenv("OSR_DATA")
	if dir == "" {
		b.Skip("set OSR_DATA")
	}
	g, err := load(dir)
	if err != nil {
		b.Fatal(err)
	}
	g.prepareWeights()
	o := point{116.42, 39.93}
	m, ok := g.snap(o)
	if !ok {
		b.Fatal("no match")
	}
	b.Run("snap", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			g.snap(o)
		}
	})
	for _, d := range []float64{3000, 50000} {
		b.Run(fmt.Sprint(int(d)), func(b *testing.B) {
			s, e := g.run(context.Background(), m, d)
			if e != nil {
				b.Fatal(e)
			}
			b.Run("search", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					if _, e := g.run(context.Background(), m, d); e != nil {
						b.Fatal(e)
					}
				}
			})
			b.Run("angles", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					gaps(m.p, s.boundary(), 5)
				}
			})
			b.Run("rings", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					s.area.rings()
				}
			})
		})
	}
}

func BenchmarkWorkers(b *testing.B) {
	dir := os.Getenv("OSR_DATA")
	if dir == "" {
		b.Skip("set OSR_DATA")
	}
	g, err := load(dir)
	if err != nil {
		b.Fatal(err)
	}
	g.prepareWeights()
	m, _ := g.snap(point{116.42, 39.93})
	for _, d := range []float64{3000, 50000} {
		for _, w := range []int{1, 2, 4, 8} {
			g.workers = w

			b.Run(fmt.Sprintf("%dm/%d", int(d), w), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					if _, e := g.run(context.Background(), m, d); e != nil {
						b.Fatal(e)
					}
				}
			})
		}
	}
}
