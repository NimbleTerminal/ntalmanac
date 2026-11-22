# ntalmanac — Offline Tide & Celestial Almanac for Go

`ntalmanac` (`nimbleterminal.dev/ntalmanac`) is an offline nautical and celestial almanac for Go:

- `nimbleterminal.dev/ntalmanac/tide` predicts tides offline from a NOAA station's published harmonic constituents.
- `nimbleterminal.dev/ntalmanac/astro` computes Sun, Moon, naked-eye planet, and SKY2000 catalog star positions (`V <= 6.5`, 8,884 stars including the 58 USNO navigational stars), sidereal time, Moon phase, and rise/set/twilight events.
- `nimbleterminal.dev/ntalmanac/cmd/ntalmanac` prints a daily tide and celestial almanac table (with optional `-at HH:MM` sight table).

It uses the standard library only, needs no CGO, makes no network calls, never reads the wall clock in library code, and builds for `js/wasm`.

The Stamford Harbor, CT station (8469198) ships embedded in `tide`. Any other NOAA harmonic station loads from its two public JSON payloads (see below).

**Not for navigation.** These are predictions from published harmonic and low-precision astronomical models. They ignore weather, surge, river flow and local change, and they carry no guarantee. Use official NOAA tide tables, charts and USNO almanacs for any decision that matters.

```sh
go get nimbleterminal.dev/ntalmanac@latest
```

## Method

Tide height is the sum of NOAA's harmonic constituents about mean sea level, converted to a datum (default MLLW). Equilibrium arguments and node factors (`f`, `u`) follow Schureman, as NOAA computes them, with per-year node factors. High and low waters are zeros of the analytic derivative of that sum, found by scanning and bisecting to a millisecond.

## Library

```go
package main

import (
	"fmt"
	"time"

	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/tide"
)

func main() {
	st := tide.Stamford()
	t := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)

	h, _ := st.Height(t, "MLLW") // meters above MLLW
	s, _ := st.State(t, "MLLW")  // height, rate, rising?, previous and next extreme
	fmt.Printf("%.2f m, rising=%v, next %s at %s\n", h, s.Rising, s.Next.Kind, s.Next.Time)

	// Highs and lows in [from, to), UTC, in time order.
	events, _ := st.Extremes(t, t.Add(24*time.Hour), "MLLW")
	for _, e := range events {
		fmt.Println(e.Time, e.Kind, e.Height)
	}

	// Sun, moon, planets, and stars for the same place.
	sun := astro.Sun(t, st.Lat, st.Lon) // Altitude, Azimuth (degrees, azimuth clockwise from north)
	moon := astro.Moon(t, st.Lat, st.Lon)
	phase := astro.MoonPhase(t) // Name, Illumination, Waxing, AgeDays
	venus, _ := astro.Planet(astro.Venus, t, st.Lat, st.Lon)
	polaris, _ := astro.StarByName("Polaris")
	polarisPos := astro.StarPosition(polaris, t, st.Lat, st.Lon)
	loc, _ := time.LoadLocation("America/New_York")
	day := astro.SunEvents(t, loc, st.Lat, st.Lon) // Rise, Set, civil/nautical/astronomical twilight
	fmt.Println(sun, moon, phase.Name, venus.Position, polarisPos, day.Rise, day.HasRise)
}
```

All times the library returns are UTC `time.Time`. Heights are meters. Datums are NOAA levels (`tide.MLLW`, `tide.MHW`, `tide.NAVD88`, ...); an empty datum name means MLLW. An unknown datum is an error that names it and lists the station's datums, never a silent zero. On a day when the Moon does not rise or set, `MoonEvents` reports `HasRise` or `HasSet` as false rather than a made-up time.

### Other stations

Download the station's `harcon.json` and `datums.json` from the NOAA CO-OPS metadata API with `units=metric`, and parse them with `tide.ParseNOAA`:

```
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/harcon.json?units=metric
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/datums.json?units=metric
```

```go
st, err := tide.ParseNOAA(harconJSON, datumsJSON)
st.Lat, st.Lon = 41.0386, -73.5409 // the payloads carry no position; set it if you want astro
```

## CLI

```sh
go install nimbleterminal.dev/ntalmanac/cmd/ntalmanac@latest

ntalmanac                                  # today at Stamford Harbor
ntalmanac -date 2026-06-12 -days 3
ntalmanac -date 2026-06-12 -at 22:30       # add instantaneous celestial sight table
ntalmanac -datum MSL
ntalmanac -harcon harcon.json -datums datums.json -lat 41.04 -lon -73.54
```

```
Stamford Harbor (8469198) · 2026-06-12 (Fri) · heights m above MLLW
  03:24  low  -0.06
  09:21  high  2.20
  15:28  low   0.09
  21:39  high  2.68
  sunrise 05:21  sunset 20:27  civil 04:48–21:01
  moon: waning crescent 9%  rise 02:49  set 18:00
```

All times print in America/New_York, rounded to the minute (an event in the last 30 seconds of a day prints as `24:00`). The moon phase line is the phase at local noon. A moon event that does not occur that day prints as `—`. An unknown `-datum` exits 1 and lists the available ones. `-lat` and `-lon` (given together, custom stations only) enable the sun and moon lines; without them a custom station prints tides only.

## Accuracy

Measured against NOAA CO-OPS predictions for Stamford Harbor (8469198), MLLW, pinned in `tide/testdata/noaa`, and against USNO for Stamford, pinned in `astro/testdata`. `go test -v ./...` prints these numbers.

| What | Reference | Result |
|---|---|---|
| 6-minute heights, Jan and Jun 2026 | NOAA | RMS 1.1 mm, max 2.1 mm |
| High/low heights, 2026 and 2031 | NOAA hilo | RMS 1.1 mm, max 2.1 mm |
| High/low events, 2026 (1411) and 2031 (1410) | NOAA hilo | count and kind match exactly; time error max 39.5 s; height error max 2.1 mm |
| Sun rise, set, twilight, 2026 reference days | USNO | max 32 s (USNO rounds to the minute) |
| Moon rise and set | USNO | max 27 s |
| Sun position, one instant (2026-06-12 19:27 UTC) | USNO | 0.007° |
| Moon position, the same instant | USNO | 0.005° |
| Aries GHA, the same instant | USNO celnav | 0.0002° |
| 28 navigational stars (GHA/Dec), the same instant | USNO celnav | max 0.9″ (0.00025°) |
| Venus, Mars, Jupiter positions, the same instant | USNO celnav | max 0.009° (0.5′) |
| Moon illumination, every day of 2026 | USNO | max 0.005 |

The sun and moon position figures come from that single reference instant; over other dates expect agreement to a few hundredths of a degree.

The reference data has the NOAA station's own constituent set and datums, so these figures test the implementation against NOAA's, not NOAA's model against the real sea.

Limit: two extremes less than about a minute apart (a sub-millimeter ripple on a stand) may be reported as one or missed.

## Sources and attribution

- Tide constituents, datums and prediction oracles: NOAA CO-OPS (Center for Operational Oceanographic Products and Services), https://tidesandcurrents.noaa.gov. NOAA data is public domain. Sources and retrieval dates are in `tide/stations/*/SOURCE.md` and `tide/testdata/noaa/SOURCE.md`.
- Star catalog: NASA Goddard Space Flight Center, *SKY2000 Master Catalog, Version 5* (Myers et al., CDS/VizieR `V/145`), U.S. Federal Government work (`17 U.S.C. § 105`, public domain). Navigational star numbers follow *The Nautical Almanac* (USNO). See `astro/stars/SOURCE.md`.
- Planetary orbital elements: E. M. Standish & J. G. Williams, NASA Jet Propulsion Laboratory (1800–2050 AD Keplerian elements, public domain).
- Astronomical reference values: U.S. Naval Observatory Astronomical Applications Department, https://aa.usno.navy.mil. A U.S. Government work. See `astro/testdata/SOURCE.md`.
- Sun and moon series, precession and aberration: Jean Meeus, *Astronomical Algorithms*.

## License

MIT — see [LICENSE](LICENSE).
