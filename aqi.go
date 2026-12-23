package main

import "math"

// band maps a concentration range onto an index range, linear in between.
type band struct {
	cLo, cHi float64
	iLo, iHi float64
}

// US EPA breakpoints in µg/m³ (24 h): AQI Technical Assistance Document,
// table 6, with the May 2024 PM2.5 revision. The last band also covers
// concentrations above it, as the table's footnote requires.
var (
	usPM25 = []band{{0, 9.0, 0, 50}, {9.1, 35.4, 51, 100}, {35.5, 55.4, 101, 150},
		{55.5, 125.4, 151, 200}, {125.5, 225.4, 201, 300}, {225.5, 325.4, 301, 500}}
	usPM10 = []band{{0, 54, 0, 50}, {55, 154, 51, 100}, {155, 254, 101, 150},
		{255, 354, 151, 200}, {355, 424, 201, 300}, {425, 604, 301, 500}}
)

// CPCB India AQI bands. CPCB publishes index scores, so these are read
// backwards to recover µg/m³. In the top band, index 500 sits at 5/3 of the
// index-400 level. Common calculators use 380 and 510 instead; those do not
// match CPCB's data (see TestMatchesCPCB and the README).
var (
	inPM25 = []band{{0, 30, 0, 50}, {30, 60, 50, 100}, {60, 90, 100, 200},
		{90, 120, 200, 300}, {120, 250, 300, 400}, {250, 250 * 5.0 / 3, 400, 500}}
	inPM10 = []band{{0, 50, 0, 50}, {50, 100, 50, 100}, {100, 250, 100, 200},
		{250, 350, 200, 300}, {350, 430, 300, 400}, {430, 430 * 5.0 / 3, 400, 500}}
)

// usAQI applies EPA equation 1 after truncating the concentration to the given
// number of decimals.
func usAQI(c float64, bands []band, decimals int) int {
	scale := math.Pow10(decimals)
	c = math.Floor(c*scale+1e-6) / scale
	b := bands[len(bands)-1]
	for _, x := range bands {
		if c <= x.cHi {
			b = x
			break
		}
	}
	return int(math.Round((b.iHi-b.iLo)/(b.cHi-b.cLo)*(c-b.cLo) + b.iLo))
}

// concentration recovers µg/m³ from a CPCB sub-index.
func concentration(index float64, bands []band) float64 {
	b := bands[len(bands)-1]
	for _, x := range bands {
		if index <= x.iHi {
			b = x
			break
		}
	}
	return b.cLo + (index-b.iLo)*(b.cHi-b.cLo)/(b.iHi-b.iLo)
}
