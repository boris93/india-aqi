// Command india-aqi shows US AQI across India, computed from CPCB monitoring stations.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

//go:embed index.html
var indexHTML []byte

// India's border and coast, made by outline.go.
//
//go:embed outline.json
var outlineJSON []byte

type snapshot struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Problem   string    `json:"problem,omitempty"`
	Stations  []Station `json:"stations"`
}

type app struct {
	feed   string
	client *http.Client

	mu    sync.RWMutex
	snap  snapshot
	reply []byte // snap as JSON, made once for all visitors
}

// refresh replaces the snapshot, or keeps the old one if the feed fails.
func (a *app) refresh(ctx context.Context) bool {
	cities, err := fetch(ctx, a.client, a.feed)
	list := stations(cities)
	if err == nil && len(list) == 0 {
		err = errors.New("feed has no stations")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		log.Printf("refresh failed: %v", err)
		a.snap.Problem = "CPCB’s feed could not be read on the last try. Check the time on each reading."
	} else {
		log.Printf("refreshed %d stations", len(list))
		a.snap = snapshot{FetchedAt: time.Now(), Stations: keepLast(list, a.snap.Stations)}
	}
	a.reply, _ = json.Marshal(a.snap)
	return err == nil
}

func (a *app) poll(ctx context.Context) {
	for {
		wait := 10 * time.Minute // the feed changes hourly
		if !a.refresh(ctx) {
			wait = 2 * time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("GET /outline.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(outlineJSON)
	})
	mux.HandleFunc("GET /api/stations", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.RLock()
		reply := a.reply
		a.mu.RUnlock()
		if reply == nil {
			reply = []byte("{}") // just started, the feed is still being read
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(reply)
	})
	return mux
}

func main() {
	a := &app{feed: feedURL, client: &http.Client{Timeout: 40 * time.Second}}
	go a.poll(context.Background())

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	server := &http.Server{Addr: addr, Handler: a.routes(),
		ReadHeaderTimeout: 10 * time.Second, WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10}
	log.Printf("open http://%s", addr)
	log.Fatal(server.ListenAndServe())
}
