package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ist = time.FixedZone("IST", 5*60*60+30*60)

// Rules of thumb for a PM2.5 reading that a working monitor would hardly give.
// README.md says how they were chosen.
const (
	tooLow = 3  // µg/m³: below what these monitors can measure in an hour
	stuck  = 3  // points on CPCB's scale between the lowest and highest hour of a day
	nearKm = 30 // compare with stations this close, if there are at least three
	odd    = 4  // times below or above their middle value
)

// Reading is one pollutant's average over one hour at one station.
type Reading struct {
	Ugm3    float64 `json:"ugm3"`
	USAQI   int     `json:"usAqi"`
	AtLeast bool    `json:"atLeast,omitempty"` // CPCB's score stops at 500
}

// Station is what the page shows for one monitor.
type Station struct {
	Name    string    `json:"name"`
	City    string    `json:"city"`
	State   string    `json:"state"`
	Lat     float64   `json:"lat"`
	Lon     float64   `json:"lon"`
	Updated time.Time `json:"updated"` // end of the hour the readings cover
	PM25    *Reading  `json:"pm25"`    // nil when the station missed the hour
	PM10    *Reading  `json:"pm10"`
	USAQI   *int      `json:"usAqi"` // nil when PM2.5 is missing
	Driver  string    `json:"driver,omitempty"`
	Doubt   string    `json:"doubt,omitempty"` // why the PM2.5 reading looks wrong
	India   *int      `json:"indiaAqi"`        // CPCB's own AQI: 24 hours, all pollutants
}

func (s Station) key() string { return s.City + "|" + s.Name }

func newReading(score string, india, us []band, decimals int) *Reading {
	index, err := strconv.ParseFloat(score, 64)
	if err != nil || math.IsNaN(index) || index < 0 {
		return nil
	}
	index = math.Min(index, 500) // never drop a very high reading
	c := concentration(index, india)
	return &Reading{
		Ugm3:    math.Round(c*10) / 10,
		USAQI:   usAQI(c, us, decimals),
		AtLeast: index == 500,
	}
}

// inIndia rejects positions far outside the country, such as 0, 0.
func inIndia(lat, lon float64) bool {
	return lat > 6 && lat < 38 && lon > 68 && lon < 98
}

func km(a, b Station) float64 {
	east := (a.Lon - b.Lon) * math.Cos(a.Lat*math.Pi/180)
	return 111.2 * math.Hypot(a.Lat-b.Lat, east)
}

// stations converts the feed to µg/m³ and US AQI.
func stations(cities []feedCity) []Station {
	var out []Station
	for _, city := range cities {
		for _, f := range city.Stations {
			updated, errTime := time.ParseInLocation("02-01-2006 15:04:05", f.LastUpdate, ist)
			lat, errLat := strconv.ParseFloat(f.Latitude, 64)
			lon, errLon := strconv.ParseFloat(f.Longitude, 64)
			if errTime != nil || errLat != nil || errLon != nil || !inIndia(lat, lon) {
				continue
			}
			s := Station{Name: strings.TrimSpace(f.Name), City: city.Name, State: city.State, Lat: lat, Lon: lon, Updated: updated}
			for _, p := range f.Pollutants {
				switch p.Name {
				case "PM2.5":
					s.PM25 = newReading(p.Hourly, inPM25, usPM25, 1)
					low, errLow := strconv.ParseFloat(p.Min, 64)
					high, errHigh := strconv.ParseFloat(p.Max, 64)
					if errLow == nil && errHigh == nil && high-low <= stuck {
						s.Doubt = "PM2.5 has barely changed for 24 hours. The monitor may be stuck."
					}
				case "PM10":
					s.PM10 = newReading(p.Hourly, inPM10, usPM10, 0)
				}
			}
			// No overall number without PM2.5: PM10 alone would often read too low.
			if s.PM25 != nil {
				v, driver := s.PM25.USAQI, "PM2.5"
				if s.PM10 != nil && s.PM10.USAQI > v {
					v, driver = s.PM10.USAQI, "PM10"
				}
				s.USAQI, s.Driver = &v, driver
			}
			if v, err := strconv.Atoi(f.AQI.Value); err == nil {
				s.India = &v
			}
			out = append(out, s)
		}
	}
	for i := range out {
		if s := &out[i]; s.PM25 != nil && s.Doubt == "" {
			s.Doubt = unlikely(*s, out)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key() < out[j].key() })
	return out
}

// unlikely says why a PM2.5 reading looks wrong, or returns "".
func unlikely(s Station, all []Station) string {
	if s.PM25.Ugm3 < tooLow {
		return "PM2.5 is almost zero, less than these monitors can reliably measure. The monitor may be faulty."
	}
	var near []float64
	for _, o := range all {
		if o.PM25 != nil && o.key() != s.key() && km(s, o) <= nearKm {
			near = append(near, o.PM25.Ugm3)
		}
	}
	if len(near) < 3 {
		return ""
	}
	sort.Float64s(near)
	middle, side := near[(len(near)-1)/2], ""
	switch {
	case s.PM25.Ugm3*odd < middle:
		side = "below"
	case s.PM25.Ugm3 > middle*odd:
		side = "above"
	default:
		return ""
	}
	return fmt.Sprintf("PM2.5 is far %s the %d other stations within %d km, whose middle value is %.0f µg/m³. The monitor may be faulty.",
		side, len(near), nearKm, middle)
}

// keepLast gives a station that missed the latest hour, or that the feed left
// out, its previous reading with that reading's own time, for up to a day.
func keepLast(latest, previous []Station) []Station {
	before := map[string]Station{}
	for _, s := range previous {
		before[s.key()] = s
	}
	var newest time.Time
	for i, s := range latest {
		if s.Updated.After(newest) {
			newest = s.Updated
		}
		old, ok := before[s.key()]
		delete(before, s.key())
		if ok && s.PM25 == nil && old.PM25 != nil && s.Updated.Sub(old.Updated) <= 24*time.Hour {
			old.India = s.India
			latest[i] = old
		}
	}
	for _, old := range previous {
		if _, leftOut := before[old.key()]; leftOut && old.PM25 != nil && newest.Sub(old.Updated) <= 24*time.Hour {
			latest = append(latest, old)
		}
	}
	return latest
}
