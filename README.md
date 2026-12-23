# Air in India

A map of US AQI across India, hour by hour, computed from government (CPCB) monitoring stations: about 560 stations in 290 cities.

## Run

```bash
go run .
```

Then open http://127.0.0.1:8787 on the same computer. No key or sign-up is needed.

To open it from a phone on the same Wi-Fi, start it with `ADDR=0.0.0.0:8787` and use this computer's Wi-Fi address instead of 127.0.0.1. Browsers only share location with HTTPS pages, so search for your city there.

Test with `go test -v ./...`.

## What the numbers are

- Source: CPCB's feed at `https://airquality.cpcb.gov.in/caaqms/rss_feed`. It covers every station in India and changes hourly.
- The app uses `Hourly_sub_index`: the average of the last hour's four 15-minute readings, as an India AQI score. It reads India's bands backwards to get µg/m³, then applies the US EPA breakpoints (May 2024 PM2.5 revision).
- It does not convert the feed's `Avg`. That is the mean of 24 hourly *scores*, so turning it into µg/m³ reads too low when pollution swings (241 measured, 188 converted at Anand Vihar on 8 November 2026).
- The feed's `lastupdate` moves on even for a silent station, so a station without an hourly score keeps its previous reading and that reading's time. The feed also leaves whole stations out for some hours (8 of 567 on the morning of 23 December 2026). They keep their last reading too, in both cases for up to a day.
- A station with no PM2.5 gets no overall number.
- Zoomed out, a city shows the middle value of its stations, leaving out silent and doubtful ones.
- Scores stop at 500: 417 µg/m³ for PM2.5, 717 for PM10. Beyond that the page shows "≥".
- US and India numbers differ both ways: US reads higher on cleaner air and lower on very dirty air. `go test -v -run IndiaVersusUS` prints the table.

### How the conversion was checked

On 22 December 2026, CPCB's hourly scores (its public dashboard) were compared with the same monitors' 15-minute readings in OpenAQ's archive, for Anand Vihar and R K Puram on 7-8 November. Up to score 400 the published bands match with a median error of 0.06%. Above 400, the data put score 500 at 5/3 of the 400 level (417 and 717 µg/m³), not the 380 and 510 used by common calculators. On 12-13 November, not used in the fit, the worst hourly error was 0.3%.

### Readings that look wrong

The app shows these in grey with the reason, and leaves them out of a city's number. The rules are in `stations.go`:

- **Almost zero:** PM2.5 under 3 µg/m³. A common monitor, the BAM-1020, is only specified to tell readings from zero down to [about 4.8 µg/m³ in one hour](https://metone.com/wp-content/uploads/pdfs/bam-1020.pdf).
- **Stuck:** the lowest and highest hour of the last 24 are within 3 points on CPCB's scale. On 22 and 23 December 2026, seven monitors were, while over 90% moved more than 20 points.
- **Far from its neighbours:** less than a quarter, or more than four times, the middle value of the other stations within 30 km, if there are at least three.

These are rules of thumb, set on two hours of winter data. They marked 13 to 15 of about 540 readings. In the monsoon, clean air could fall under the first rule, so look at it again then. About 220 cities have a single station, so nothing nearby can expose a fault there.

## The map

- **Zoomed out:** India's outline (`outline.json`) with one pin per city. No outside map is used.
- **Zoomed in:** OpenStreetMap streets, but only within 30 km of a station. OpenStreetMap draws the Line of Control as India's border, so its map must not show there. A new station north of 32.5° gets no streets until its city is added to `CHECKED` in `index.html`: first make sure its 30 km circle stays clear of the line.
- **The outline** is [DataMeet's composite](https://github.com/datameet/maps/tree/master/Country) (CC-0), thinned from 10.8 MB to 62 KB with every island kept. To make it again, or from another source: `go run outline.go india-composite.geojson > outline.json`. `go test` checks that the territories India claims are inside it.

## Limits

- 31 of the 36 states and union territories have a station. There is none in Goa, Manipur, Lakshadweep, the Andaman and Nicobar Islands, or Dadra and Nagar Haveli and Daman and Diu, nor in some large cities, such as Ranchi and Madurai.
- Some cities are listed under another name: Kochi's station is under Eloor. `ALSO` in `index.html` holds the other names that search accepts.
- US AQI is officially a 24-hour measure; EPA's live maps blend the last 12 hours. Showing either needs stored hourly readings, so the app would have to run all the time.

## Publishing

The site is packaged as an app for Piccolo, a home server:

1. Every push to `main` runs the tests and builds `ghcr.io/boris93/india-aqi:latest` for Intel/AMD and ARM (`.github/workflows/publish.yml`). The image is about 7 MB and holds only the app and HTTPS certificates. It has to be public, because Piccolo downloads it without signing in.
2. In Piccolo's App Store, choose Custom App, paste `app.yaml` and pick the address. Anyone can then open the site without a Piccolo account.
3. After a later push, open the app in Piccolo and choose Update.

Piccolo adds HTTPS, which the location button needs, and compression (145 KB of readings travel as 33 KB). It also sends `Cross-Origin-Embedder-Policy: require-corp`, so a file from another site only loads if it is requested with CORS or marked as shareable. That is why the map sets `crossOrigin` on its tiles.

To host it elsewhere, run the image behind a proxy that adds HTTPS and compression. `ADDR` sets the address it listens on.

### Keep in mind

- **Data:** the readings are CPCB's, and its website policy covers their reuse (ccb.cpcb@nic.in). The same data on data.gov.in has an open licence, but only the 24-hour `Avg`.
- **India's border:** the Survey of India's maps are [the standard](https://onlinemaps.surveyofindia.gov.in/GeospatialGuidelines.aspx) for maps of India. DataMeet says its outline follows them, and its area is within 0.5% of the official figure. The Survey also offers [its own outline](https://surveyofindia.gov.in/pages/outline-maps-of-india), free for [non-commercial use, websites included](https://surveyofindia.gov.in/documents/ibd-vectorformat.pdf).
- **Stability:** CPCB's new portal does not link or document this feed, so it could change without notice.
- **Map tiles:** these come from OpenStreetMap's donated servers, free but with no guarantee, and [heavy use can be blocked](https://operations.osmfoundation.org/policies/tiles/). If the site gets busy, point `TILES` in `index.html` at a paid or self-hosted source and update the credit on the map.
- **Other outside files:** the page loads Leaflet 1.9.4 from unpkg.com (locked by hash) and the Anek Latin font from Google Fonts. Keeping copies in the project would remove both.
