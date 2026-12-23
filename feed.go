package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
)

// CPCB's feed of every station in India, with a score for the latest hour.
const feedURL = "https://airquality.cpcb.gov.in/caaqms/rss_feed"

type feedCity struct {
	Name     string        `xml:"id,attr"`
	State    string        `xml:"-"`
	Stations []feedStation `xml:"Station"`
}

type feedStation struct {
	Name       string `xml:"id,attr"`
	LastUpdate string `xml:"lastupdate,attr"` // the feed's hour, even for a silent station
	Latitude   string `xml:"latitude,attr"`
	Longitude  string `xml:"longitude,attr"`
	Pollutants []struct {
		Name   string `xml:"id,attr"`
		Hourly string `xml:"Hourly_sub_index,attr"` // "NA" when the hour is missing
		Min    string `xml:"Min,attr"`              // lowest and highest hourly score in 24 hours
		Max    string `xml:"Max,attr"`
	} `xml:"Pollutant_Index"`
	AQI struct {
		Value string `xml:"Value,attr"` // empty when CPCB has too little data
	} `xml:"Air_Quality_Index"`
}

func fetch(ctx context.Context, client *http.Client, address string) ([]feedCity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	var doc struct {
		States []struct {
			Name   string     `xml:"id,attr"`
			Cities []feedCity `xml:"City"`
		} `xml:"Country>State"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 20<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("unreadable feed: %w", err)
	}
	var cities []feedCity
	for _, state := range doc.States {
		for _, city := range state.Cities {
			city.State = state.Name
			cities = append(cities, city)
		}
	}
	return cities, nil
}
