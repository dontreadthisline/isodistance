package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
)

// TestLectureSnapshot checks the embedded, projected coordinates without OSR_DATA.
// TestLecture regenerates them from the original extract.
func TestLectureSnapshot(t *testing.T) {
	raw, err := os.ReadFile("docs-book/resources/ride.js")
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := bytes.CutPrefix(raw, []byte("window.rideData="))
	if !ok {
		t.Fatal("missing rideData assignment")
	}
	type xy [2]int
	var ride map[string]struct {
		All     []xy
		Samples []xy
		Five    struct {
			Cuts   []xy
			Rounds []int
			Stop   string
		} `json:"5"`
	}
	if err := json.Unmarshal(bytes.TrimSuffix(bytes.TrimSpace(payload), []byte(";")), &ride); err != nil {
		t.Fatal(err)
	}
	row := ride["3000"]
	if len(row.All) != 181 || len(row.Samples) != 118 || len(row.Five.Cuts) != 23 ||
		!slices.Equal(row.Five.Rounds, []int{72, 21}) || row.Five.Stop != "no_progress" {
		t.Fatalf("check the Beijing case: %d reference, %d samples, %d radial, %v, %s",
			len(row.All), len(row.Samples), len(row.Five.Cuts), row.Five.Rounds, row.Five.Stop)
	}
	for _, tc := range []struct{ radius, want int }{{0, 23}, {100, 58}, {300, 121}} {
		hits := 0
		for _, p := range row.All {
			for _, q := range row.Five.Cuts {
				if math.Hypot(float64(p[0]-q[0]), float64(p[1]-q[1])) <= float64(tc.radius) {
					hits++
					break
				}
			}
		}
		t.Logf("%d m: %d/%d", tc.radius, hits, len(row.All))
		if hits != tc.want {
			t.Errorf("at %d m want %d hits", tc.radius, tc.want)
		}
	}
	f, err := os.Open("benchmarks/algorithms.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if len(r) > 11 && r[1] == "116.42" && r[2] == "39.93" && r[3] == "3000" && r[4] == "radial" {
			if r[6] != "23" || r[7] != "181" || r[11] != "121" {
				t.Fatal(r)
			}
			return
		}
	}
	t.Fatal("missing radial benchmark")
}
