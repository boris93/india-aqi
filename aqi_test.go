package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUSAQI(t *testing.T) {
	cases := []struct {
		c        float64
		bands    []band
		decimals int
		want     int
	}{
		{35.9, usPM25, 1, 102}, // worked example in the EPA document
		{9.0, usPM25, 1, 50},
		{9.09, usPM25, 1, 50}, // truncated to 9.0
		{9.1, usPM25, 1, 51},
		{35.5, usPM25, 1, 101},
		{55.5, usPM25, 1, 151},
		{125.5, usPM25, 1, 201},
		{225.5, usPM25, 1, 301},
		{325.4, usPM25, 1, 500},
		{54.9, usPM10, 0, 50},
		{55, usPM10, 0, 51},
		{425, usPM10, 0, 301},
		{604, usPM10, 0, 500},
	}
	for _, c := range cases {
		if got := usAQI(c.c, c.bands, c.decimals); got != c.want {
			t.Errorf("usAQI(%v) = %d, want %d", c.c, got, c.want)
		}
	}
	if got := usAQI(400, usPM25, 1); got <= 500 {
		t.Errorf("above the last breakpoint should extrapolate past 500, got %d", got)
	}
}

// Hourly scores from CPCB's dashboard against the mean of the same monitor's
// four 15-minute readings in that hour (OpenAQ archive; Anand Vihar and
// R K Puram, 7-8 November 2026).
func TestMatchesCPCB(t *testing.T) {
	pairs := []struct {
		bands           []band
		score, measured float64
	}{
		{inPM25, 92, 55.25}, {inPM25, 136, 70.75}, {inPM25, 259, 107.75},
		{inPM25, 361, 199.5}, {inPM25, 451, 335}, {inPM25, 496, 410},
		{inPM10, 122, 133.5}, {inPM10, 250, 300}, {inPM10, 398, 428},
		{inPM10, 439, 542}, {inPM10, 495, 703.75},
	}
	for _, p := range pairs {
		got := concentration(p.score, p.bands)
		if math.Abs(got-p.measured)/p.measured > 0.005 {
			t.Errorf("score %v gives %.1f µg/m³, measured %v", p.score, got, p.measured)
		}
	}
}

// indiaIndex is the CPCB direction, µg/m³ to index.
func indiaIndex(c float64, bands []band) float64 {
	for _, b := range bands {
		if c <= b.cHi {
			return b.iLo + (c-b.cLo)*(b.iHi-b.iLo)/(b.cHi-b.cLo)
		}
	}
	return 500
}

// Documents the point the page must not blur: US numbers are higher than
// India's on cleaner air and lower on very dirty air.
func TestIndiaVersusUS(t *testing.T) {
	for _, c := range []float64{30, 45, 60, 75, 90, 120, 150, 200, 250} {
		t.Logf("PM2.5 %3.0f µg/m³: India %3.0f, US %d", c, indiaIndex(c, inPM25), usAQI(c, usPM25, 1))
	}
	if float64(usAQI(45, usPM25, 1)) <= indiaIndex(45, inPM25) {
		t.Error("expected the US number to be higher at 45 µg/m³")
	}
	if float64(usAQI(150, usPM25, 1)) >= indiaIndex(150, inPM25) {
		t.Error("expected the US number to be lower at 150 µg/m³")
	}
}

const sample = `<?xml version='1.0' encoding='UTF-8'?>
<AqIndex><Country id="India">
<State id="Empty"/>
<State id="Delhi"><City id="Delhi">
<Station id="both " lastupdate="22-12-2026 21:00:00" latitude="28.65" longitude="77.31">
<Pollutant_Index id="PM2.5" Min="226" Max="415" Avg="353" Hourly_sub_index="365"/>
<Pollutant_Index id="PM10" Min="164" Max="440" Avg="296" Hourly_sub_index="408"/>
<Pollutant_Index id="CO" Min="1" Max="2" Avg="2" Hourly_sub_index="499"/>
<Air_Quality_Index Value="353" Predominant_Parameter="PM2.5"/></Station>
<Station id="pm10 only" lastupdate="22-12-2026 21:00:00" latitude="28.65" longitude="77.31">
<Pollutant_Index id="PM2.5" Min="85" Max="366" Avg="217" Hourly_sub_index="NA"/>
<Pollutant_Index id="PM10" Min="85" Max="366" Avg="217" Hourly_sub_index="300"/>
<Air_Quality_Index Value="" Predominant_Parameter=""/></Station>
<Station id="bad time" lastupdate="soon" latitude="28.65" longitude="77.31"/>
</City></State>
<State id="Haryana"><City id="Gurugram">
<Station id="capped" lastupdate="22-12-2026 21:00:00" latitude="28.45" longitude="77.03">
<Pollutant_Index id="PM2.5" Min="85" Max="500" Avg="217" Hourly_sub_index="612"/></Station>
</City></State>
<State id="Maharashtra"><City id="Mumbai">
<Station id="silent" lastupdate="22-12-2026 21:00:00" latitude="19.07" longitude="72.88"/>
<Station id="no place" lastupdate="22-12-2026 21:00:00" latitude="0" longitude="0"/>
</City></State>
</Country></AqIndex>`

func TestRefresh(t *testing.T) {
	body, status := sample, http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer server.Close()
	a := &app{feed: server.URL, client: server.Client()}
	get := func() map[string]Station {
		by := map[string]Station{}
		for _, s := range a.snap.Stations {
			by[s.Name] = s
		}
		return by
	}

	if !a.refresh(context.Background()) || len(a.snap.Stations) != 4 {
		t.Fatalf("want every station in India with a time and a place, got %+v", a.snap.Stations)
	}
	both := get()["both"]
	if both.PM25.Ugm3 != 204.5 || both.PM10.Ugm3 != 452.9 {
		t.Errorf("must use the hourly score, not the average: %+v %+v", both.PM25, both.PM10)
	}
	if both.Driver != "PM10" || *both.USAQI != both.PM10.USAQI || *both.India != 353 {
		t.Errorf("both: %+v", both)
	}
	nine := time.Date(2026, 12, 22, 15, 30, 0, 0, time.UTC)
	if !both.Updated.Equal(nine) {
		t.Errorf("updated = %v, want %v", both.Updated, nine)
	}
	if s := get()["silent"]; s.City != "Mumbai" || s.State != "Maharashtra" || s.PM25 != nil {
		t.Errorf("silent: %+v", s)
	}
	if s := get()["pm10 only"]; s.USAQI != nil || s.PM25 != nil || s.PM10 == nil || s.India != nil {
		t.Errorf("pm10 only: %+v", s)
	}
	if s := get()["capped"]; s.PM25 == nil || !s.PM25.AtLeast || s.PM25.Ugm3 != 416.7 {
		t.Errorf("a score over 500 must be kept and marked: %+v", s.PM25)
	}

	// The next hour: "both" goes silent and must keep its 9 pm reading and time.
	body = strings.ReplaceAll(sample, "21:00:00", "22:00:00")
	body = strings.Replace(body, `Hourly_sub_index="365"`, `Hourly_sub_index="NA"`, 1)
	a.refresh(context.Background())
	if s := get()["both"]; s.PM25 == nil || s.PM25.Ugm3 != 204.5 || !s.Updated.Equal(nine) {
		t.Errorf("silent station lost its last reading or its time: %+v", s)
	}
	if s := get()["capped"]; !s.Updated.Equal(nine.Add(time.Hour)) {
		t.Errorf("reporting station should move on: %v", s.Updated)
	}

	// More than a day later that reading is too old to show.
	body = strings.Replace(strings.ReplaceAll(sample, "22-12-2026 21", "23-12-2026 22"), `Hourly_sub_index="365"`, `Hourly_sub_index="NA"`, 1)
	a.refresh(context.Background())
	if s := get()["both"]; s.PM25 != nil {
		t.Errorf("a reading older than a day must go: %+v", s)
	}

	// CPCB down: keep what we have and say so.
	status = http.StatusBadGateway
	if a.refresh(context.Background()) || a.snap.Problem == "" || len(a.snap.Stations) != 4 {
		t.Errorf("a failed refresh must keep the readings and report a problem: %+v", a.snap)
	}
}

// CPCB's feed sometimes leaves a station out for a few hours. It must stay on
// the map with its last reading and that reading's time, but not for ever.
func TestLeftOut(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) }))
	defer server.Close()
	a := &app{feed: server.URL, client: server.Client()}
	at := func(when string, leftOut bool) (times []string) {
		body = strings.ReplaceAll(sample, "22-12-2026 21", when)
		if leftOut {
			i := strings.Index(body, `<Station id="capped"`)
			body = body[:i] + body[i+strings.Index(body[i:], "</Station>")+len("</Station>"):]
		}
		if !a.refresh(context.Background()) {
			t.Fatal("refresh failed")
		}
		for _, s := range a.snap.Stations {
			if s.Name == "capped" {
				times = append(times, s.Updated.In(ist).Format("02 15"))
			}
		}
		return times
	}
	for _, c := range []struct {
		when    string
		leftOut bool
		want    string
	}{
		{"22-12-2026 21", false, "[22 21]"},
		{"22-12-2026 22", true, "[22 21]"},
		{"23-12-2026 21", true, "[22 21]"}, // still there after a day
		{"23-12-2026 22", true, "[]"},      // too old to show
		{"23-12-2026 23", false, "[23 23]"},
		{"24-12-2026 00", true, "[23 23]"},
		{"24-12-2026 01", false, "[24 01]"}, // back, and only once
	} {
		if got := fmt.Sprint(at(c.when, c.leftOut)); got != c.want {
			t.Errorf("feed of %s, left out %v: shown with %s, want %s", c.when, c.leftOut, got, c.want)
		}
	}
}

// What a visitor's browser gets: valid JSON from the first second, then the
// latest readings, then the same readings with a warning when CPCB fails.
func TestReply(t *testing.T) {
	down := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if down {
			w.WriteHeader(http.StatusBadGateway)
		}
		fmt.Fprint(w, sample)
	}))
	defer server.Close()
	a := &app{feed: server.URL, client: server.Client()}
	check := func(when string, stations int, problem bool) {
		t.Helper()
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, httptest.NewRequest("GET", "/api/stations", nil))
		var got snapshot
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: %v in %q", when, err, w.Body)
		}
		if len(got.Stations) != stations || (got.Problem != "") != problem {
			t.Errorf("%s: %d stations, problem %q", when, len(got.Stations), got.Problem)
		}
	}
	check("just started", 0, false)
	a.refresh(context.Background())
	check("feed read", 4, false)
	down = true
	a.refresh(context.Background())
	check("feed down", 4, true)
	down = false
	a.refresh(context.Background())
	check("feed back", 4, false)
}

func TestDoubt(t *testing.T) {
	station := func(name, lat string, now, low, high any) string {
		return fmt.Sprintf(`<Station id="%s" lastupdate="22-12-2026 21:00:00" latitude="%s" longitude="77.2">
<Pollutant_Index id="PM2.5" Min="%v" Max="%v" Avg="0" Hourly_sub_index="%v"/></Station>`, name, lat, low, high, now)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<AqIndex><Country><State id="Delhi"><City id="Delhi">`,
			station("a", "28.60", 300, 100, 400), station("b", "28.61", 310, 100, 400),
			station("c", "28.62", 320, 100, 400), station("d", "28.63", 330, 100, 400),
			station("far below", "28.64", 30, 20, 400),
			station("alone and low", "20.00", 30, 20, 400),
			station("alone and zero", "15.00", 1, 0, 300),
			station("stuck", "10.00", 63, 63, 65),
			station("no day figures", "12.00", 63, "NA", "NA"),
			`</City></State></Country></AqIndex>`)
	}))
	defer server.Close()
	a := &app{feed: server.URL, client: server.Client()}
	a.refresh(context.Background())
	want := map[string]string{"far below": "far below the 4 other", "alone and zero": "almost zero", "stuck": "stuck"}
	if len(a.snap.Stations) != 9 {
		t.Fatalf("want 9 stations, got %d", len(a.snap.Stations))
	}
	for _, s := range a.snap.Stations {
		if w := want[s.Name]; (w == "") != (s.Doubt == "") || !strings.Contains(s.Doubt, w) {
			t.Errorf("%s: doubt %q, want %q", s.Name, s.Doubt, w)
		}
	}
}

// The map must show all the territory on the Survey of India's map, islands
// included, whatever file outline.json is made from.
func TestOutline(t *testing.T) {
	var rings [][][2]float64
	if err := json.Unmarshal(outlineJSON, &rings); err != nil {
		t.Fatal(err)
	}
	inside := func(lat, lon float64) bool {
		in := false
		for _, r := range rings {
			for i, a := range r {
				b := r[(i+1)%len(r)]
				if (a[0] > lat) != (b[0] > lat) && lon < a[1]+(lat-a[0])*(b[1]-a[1])/(b[0]-a[0]) {
					in = !in
				}
			}
		}
		return in
	}
	for _, p := range []struct {
		name     string
		lat, lon float64
		want     bool
	}{
		{"Muzaffarabad", 34.37, 73.47, true}, {"Gilgit", 35.92, 74.31, true}, {"Skardu", 35.30, 75.63, true},
		{"Shaksgam valley", 36.0, 76.6, true}, {"Aksai Chin", 35.1, 79.4, true}, {"Tawang", 27.59, 91.87, true},
		{"Walong", 28.13, 97.02, true}, {"Port Blair", 11.62, 92.72, true}, {"Great Nicobar", 7.0, 93.8, true},
		{"Lahore", 31.55, 74.34, false}, {"Kathmandu", 27.7, 85.32, false}, {"Thimphu", 27.47, 89.64, false},
		{"Dhaka", 23.8, 90.4, false}, {"Colombo", 6.93, 79.86, false},
	} {
		if inside(p.lat, p.lon) != p.want {
			t.Errorf("%s: inside = %v, want %v", p.name, !p.want, p.want)
		}
	}
	islands := 0
	for _, r := range rings {
		if r[0][0] < 13 && r[0][1] < 74.5 {
			islands++
		}
	}
	if islands < 10 {
		t.Errorf("Lakshadweep has %d islands on the map, want at least 10", islands)
	}
}
