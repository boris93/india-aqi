//go:build ignore

// Thins a GeoJSON outline of India for the map:
//
//	go run outline.go india-composite.geojson > outline.json
//
// The result is a list of rings of [latitude, longitude] points. Every island
// in the source is kept, however small.
package main

import (
	"encoding/json"
	"log"
	"math"
	"os"
)

const tolerance = 0.012 // degrees, about 1.3 km

type point [2]float64 // longitude, latitude

// off is the distance from p to the line from a to b, in degrees of latitude.
func off(p, a, b point) float64 {
	squeeze := math.Cos((a[1] + b[1]) / 2 * math.Pi / 180)
	dx, dy := (b[0]-a[0])*squeeze, b[1]-a[1]
	px, py := (p[0]-a[0])*squeeze, p[1]-a[1]
	along := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		along = math.Max(0, math.Min(1, (px*dx+py*dy)/length))
	}
	return math.Hypot(px-along*dx, py-along*dy)
}

// thin drops points closer than limit to the line without them (Douglas-Peucker).
func thin(line []point, limit float64) []point {
	last := len(line) - 1
	at, far := 0, limit
	for i := 1; i < last; i++ {
		if d := off(line[i], line[0], line[last]); d > far {
			at, far = i, d
		}
	}
	if at == 0 {
		return []point{line[0], line[last]}
	}
	return append(thin(line[:at+1], limit), thin(line[at:], limit)[1:]...)
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: go run outline.go india-composite.geojson > outline.json")
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var source struct {
		Features []struct {
			Geometry struct {
				Type        string          `json:"type"`
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		log.Fatal(err)
	}
	var rings [][]point
	for _, f := range source.Features {
		var shapes [][][]point
		switch f.Geometry.Type {
		case "MultiPolygon":
			err = json.Unmarshal(f.Geometry.Coordinates, &shapes)
		case "Polygon":
			shapes = make([][][]point, 1)
			err = json.Unmarshal(f.Geometry.Coordinates, &shapes[0])
		default:
			log.Fatalf("cannot use a %s", f.Geometry.Type)
		}
		if err != nil {
			log.Fatal(err)
		}
		for _, shape := range shapes {
			rings = append(rings, shape[0])
		}
	}

	out := make([][]point, 0, len(rings))
	total := 0
	for _, ring := range rings {
		half := len(ring) / 2
		var small []point
		for limit := tolerance; len(small) < 5 && limit > 1e-6; limit /= 2 { // finer until an island keeps its shape
			small = append(thin(ring[:half+1], limit), thin(ring[half:], limit)[1:]...)
		}
		small = small[:len(small)-1] // the first point again
		for i, p := range small {
			small[i] = point{math.Round(p[1]*1000) / 1000, math.Round(p[0]*1000) / 1000}
		}
		out = append(out, small)
		total += len(small)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		log.Fatal(err)
	}
	log.Printf("%d rings, %d points", len(out), total)
}
