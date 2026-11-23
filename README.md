# ntalmanac — Offline Tide & Celestial Almanac for Go

<p>
    <a href="https://github.com/NimbleTerminal/ntalmanac/tags"><img src="https://img.shields.io/github/tag/NimbleTerminal/ntalmanac.svg" alt="Latest Release"></a>
    <a href="https://pkg.go.dev/nimbleterminal.dev/ntalmanac"><img src="https://pkg.go.dev/badge/nimbleterminal.dev/ntalmanac.svg" alt="Go Reference"></a>
    <a href="https://github.com/NimbleTerminal/ntalmanac/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/NimbleTerminal/ntalmanac/ci.yml?label=CI" alt="CI"></a>
    <a href="https://nimbleterminal.github.io/ntalmanac/"><img src="https://img.shields.io/badge/demo-WebAssembly-4dd8f0.svg" alt="Live Demo"></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
    <a href="./CODE_OF_CONDUCT.md"><img src="https://img.shields.io/badge/Contributor%20Covenant-2.1-4baaaa.svg" alt="Code Of Conduct"></a>
</p>

<p>
    <a href="https://nimbleterminal.github.io/ntalmanac/?demo=tidechart"><img src="docs/images/tidechart.png" width="49%" alt="Stamford Harbor Tide & Twilight Chart Demo"></a>
    <a href="https://nimbleterminal.github.io/ntalmanac/?demo=skydome"><img src="docs/images/skydome.png" width="49%" alt="SKY2000 Planisphere Demo"></a>
</p>

`ntalmanac` (`nimbleterminal.dev/ntalmanac`) is a self-contained, pure-Go offline nautical and celestial almanac: harmonic tide prediction from NOAA CO-OPS constituents (`tide`), Sun/Moon/planet/star positions and rise/set/twilight events (`astro`), an embedded 8,884-star naked-eye catalog from NASA Goddard's `SKY2000` Master Catalog v5, and a command-line daily almanac tool (`cmd/ntalmanac`).

It uses the **Go standard library only**, needs **no CGO** (`CGO_ENABLED=0`), makes no network calls, never reads the wall clock in library code, and builds cleanly across native (`darwin`, `linux`, `windows`) and browser (`js/wasm`) targets.

> **Not for navigation.** These are predictions from published harmonic and low-precision astronomical models. They ignore weather, storm surge, river flow, and local datum changes, and they carry no guarantee. Use official NOAA tide tables, charts, and USNO almanacs for any decision that matters.

## Quickstart

```sh
go get nimbleterminal.dev/ntalmanac@latest
```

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

	// Sun, Moon, naked-eye planets, and SKY2000 stars at the same location.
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

## Package Overview

| Package | Key Types & Functions | Purpose |
| --- | --- | --- |
| [`ntalmanac/tide`](./tide) | `Station`, `State`, `Event`, `EventKind`, `Constituent`, `Stamford`, `ParseNOAA` | Offline NOAA harmonic tide height, rate, high/low water root-finding, datum conversion (`MLLW`, `MSL`, `MHW`, `NAVD88`, ...), and embedded Stamford Harbor (`8469198`) |
| [`ntalmanac/astro`](./astro) | `Position`, `Phase`, `SunTimes`, `MoonTimes`, `Sun`, `Moon`, `MoonPhase`, `SunEvents`, `MoonEvents`, `SiderealTime`, `LocalSiderealTime` | Apparent topocentric Sun and Moon altitude/azimuth (with Sæmundsson refraction and lunar parallax), lunar illumination/phase, sidereal time (GHA of Aries), and rise/set/twilight events |
| [`ntalmanac/astro`](./astro) *(planets & stars)* | `PlanetName`, `PlanetState`, `Planet`, `Planets`, `Star`, `StarFrame`, `Stars`, `NavigationalStars`, `StarByName`, `StarPosition`, `StarEquatorial`, `NewStarFrame`, `StarRGB` | Apparent positions and magnitudes of `Mercury`–`Saturn`, embedded 8,884-star `SKY2000` v5 catalog (`V <= 6.5`), 58 USNO navigational stars, zero-allocation sky projection (`ForEachCatalogStar`), and Planckian `B-V` linear sRGB colors |
| [`ntalmanac/cmd/ntalmanac`](./cmd/ntalmanac) | `ntalmanac` CLI | Offline daily tide, sunrise/sunset/twilight, Moon phase, and optional `-at HH:MM` celestial sight table |
| [`ntalmanac/examples`](./examples) | `tidechart`, `skydome`, `celnav` | Separate Go module with interactive terminal + browser WebAssembly demos (`bubbletea/v2`, `ntpicture`, `booba`) |

## Demos

Interactive terminal and WebAssembly demos live in [`examples/`](./examples) as an isolated Go module so the root `nimbleterminal.dev/ntalmanac` library stays strictly zero-dependency. Try them in your browser at **[nimbleterminal.github.io/ntalmanac](https://nimbleterminal.github.io/ntalmanac/)** or run them locally:

| Demo | Command | Highlights |
| --- | --- | --- |
| **[Tide Chart](./examples/tidechart)** | `task run-tidechart` | Stamford Harbor harmonic tide curve, civil/nautical/astronomical twilight bands, lunar phase icon, mouse/touch click-and-drag scrubbing, datum cycling (`MLLW`/`MSL`/`MHW`/`NAVD88`), Kitty/Sixel/cell fallback |
| **[Sky Dome](./examples/skydome)** | `task run-skydome` | Stereographic overhead planisphere of all 8,884 `SKY2000` stars (`B-V` colors), Sun, Moon, `Mercury`–`Saturn`, click-to-inspect star/planet reticle, drag/scroll sky rotation, and 5 observatories |
| **[Celestial Nav](./examples/celnav)** | `task run-celnav` | Coastal sextant workbench pairing harbor tide state with Aries GHA, navigational planets, all 58 USNO navigational stars, wheel scrolling, click-to-inspect `SHA`/`LHA` sight reductions, and 3-star fix triads |

```sh
task web:serve   # compile WASM demos and serve the gallery at http://127.0.0.1:8018
```

## Tide Prediction (`ntalmanac/tide`)

Height is the sum of NOAA's harmonic constituents about mean sea level, converted to a requested datum (default `MLLW`). Equilibrium arguments (`V0`) and per-year node factors (`f`, `u`) follow Schureman, matching NOAA CO-OPS conventions. High and low waters are zeros of the analytic derivative of that sum, located by coarse-to-fine scanning and bisected to a millisecond.

All times returned by the library are UTC `time.Time`. Heights are meters. Datums are NOAA levels (`tide.MLLW`, `tide.MHW`, `tide.NAVD88`, ...); an empty datum name selects `MLLW`. Asking for an unknown or unavailable datum returns an error naming it and listing the station's available levels, never a silent zero.

### Loading other NOAA stations

Stamford Harbor, CT (`8469198`) ships embedded via `tide.Stamford()`. Any other NOAA harmonic station loads offline from its two public CO-OPS metadata JSON payloads (`units=metric`):

```
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/harcon.json?units=metric
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/datums.json?units=metric
```

```go
st, err := tide.ParseNOAA(harconJSON, datumsJSON)
st.Lat, st.Lon = 41.0386, -73.5409 // harcon payloads omit coordinates; set them if using astro
```

## Celestial Almanac (`ntalmanac/astro`)

- **Sun, Moon & Twilight**: `Sun`, `Moon`, `MoonPhase`, `SunEvents`, and `MoonEvents` report apparent topocentric positions and daily events. On polar or boundary days when a body does not rise or set, `HasRise` or `HasSet` is `false` with a zero `time.Time`.
- **Naked-Eye Planets**: `Planets(t, lat, lon)` and `Planet(name, t, lat, lon)` compute `Mercury`, `Venus`, `Mars`, `Jupiter`, and `Saturn` using NASA JPL Keplerian elements with light-time iteration, annual aberration, precession, nutation, refraction, and phase-angle visual magnitudes.
- **SKY2000 Star Catalog & Bulk Skybox Projection**: `Stars(6.5)` returns up to all 8,884 naked-eye stars sorted brightest-first; `NavigationalStars()` returns the 58 USNO celestial-navigation stars (`#1 Alpheratz` through `#57 Markab`, plus `Polaris`). To render a real-time 3D starfield without per-star trigonometry or heap allocations, build one `StarFrame` per frame:

```go
frame := astro.NewStarFrame(t, lat, lon)
frame.ForEachCatalogStar(5.5, func(s astro.Star, east, north, up float64) {
	if up <= 0 {
		return // below the horizon
	}
	r, g, b := astro.StarRGB(s.BV) // normalized linear sRGB from Johnson B-V
	_ = r + g + b
})
```

## CLI (`cmd/ntalmanac`)

```sh
go install nimbleterminal.dev/ntalmanac/cmd/ntalmanac@latest

ntalmanac                                  # today at Stamford Harbor
ntalmanac -date 2026-06-12 -days 3
ntalmanac -date 2026-06-12 -at 22:30       # include instantaneous celestial sight table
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
  sight 22:30 EDT · tide +2.57 m (falling) · Aries GHA 298.93° · LST 225.38°
    Sun   alt -17.6°  az 325.4°    Moon  alt -26.3°  az 355.7°
    Venus   alt  +5.3°  az 295.2°  V -4.0
    Jupiter alt  +2.3°  az 296.8°  V -1.8
    ★ Vega            alt +49.1°  az  74.7°  V +0.03
    ★ Arcturus        alt +66.0°  az 206.8°  V +0.16
    ★ Altair          alt +19.0°  az  94.6°  V +0.93
    ★ Spica           alt +33.3°  az 208.2°  V +1.06
```

All times print in `America/New_York`, rounded to the minute (an event in the last 30 seconds of a day prints as `24:00`). The moon phase line shows the phase at local noon; an absent event prints as `—`.

## Accuracy

Measured against NOAA CO-OPS predictions for Stamford Harbor (`8469198`, MLLW) pinned in [`tide/testdata/noaa`](./tide/testdata/noaa), and against U.S. Naval Observatory reference tables for Stamford pinned in [`astro/testdata`](./astro/testdata). `go test -v ./...` prints these figures.

| What | Reference | Result |
| --- | --- | --- |
| 6-minute tide heights, Jan and Jun 2026 | NOAA CO-OPS | RMS 1.1 mm, max 2.1 mm |
| High/low heights, 2026 and 2031 | NOAA CO-OPS hilo | RMS 1.1 mm, max 2.1 mm |
| High/low events, 2026 (1,411) and 2031 (1,410) | NOAA CO-OPS hilo | count and kind match exactly; time error max 39.5 s; height error max 2.1 mm |
| Sunrise, sunset, civil/nautical/astronomical twilight | USNO | max 32 s (USNO rounds to the minute) |
| Moonrise and moonset | USNO | max 27 s |
| Sun position (`2026-06-12 19:27 UTC`) | USNO celnav | 0.007° |
| Moon position, the same instant | USNO celnav | 0.005° |
| Aries GHA (sidereal time), the same instant | USNO celnav | 0.0002° |
| 28 navigational stars (GHA/Dec & refracted alt/az) | USNO celnav | equatorial max 0.89″ (0.00025°), altitude max 0.0010° |
| Venus, Mars, Jupiter positions, the same instant | USNO celnav | equatorial max 0.009° (0.5′) |
| Moon illumination, every day of 2026 | USNO | max 0.005 |

Limit: two tidal extremes less than about a minute apart (a sub-millimeter ripple on a stand) may be reported as one or missed.

## Open Collaboration

Run `task ci` before submitting changes. It checks Go formatting and module tidiness, vets across six targets (`darwin`, `linux`, `windows`, and `js/wasm`), runs the test suite (including fuzz seed corpora), and verifies `js/wasm` and native builds. Requires Go 1.22+ and [Task](https://taskfile.dev).

Fuzz targets (`FuzzXxx` functions in `fuzz_test.go` files across `tide`, `astro`, and `cmd/ntalmanac`) cover NOAA JSON parsing, tide prediction invariants, celestial/planetary/star reductions, and CLI flag handling. `go test` runs their seed corpora. `task fuzz-smoke` runs every target briefly the way the NimbleTerminal fuzzing fleet at [fuzz.nimbleterminal.com](https://fuzz.nimbleterminal.com) (`ntfuzz`) does, one process on one CPU; `task fuzz TARGET=FuzzParseNOAA FUZZTIME=5m` works one target harder. Commit any crash reproducer under `testdata/fuzz/` alongside its fix so it stays a regression test.

```sh
task ci                             # full check, cross-vet, test, and wasm/native build gate
task test-race                      # race detector test suite
task fuzz-smoke                     # every fuzz target, 5s each (override with FUZZTIME=30s)
task fuzz TARGET=FuzzParseNOAA      # fuzz a single target across all CPUs (default FUZZTIME=5m)
```

Contributions and feedback are welcome. Please adhere to our [Code of Conduct](./CODE_OF_CONDUCT.md).

- [Report an issue](https://github.com/NimbleTerminal/ntalmanac/issues)
- [Submit a pull request](https://github.com/NimbleTerminal/ntalmanac/pulls)

## Sources and Attribution

- **Tide constituents, datums and prediction oracles**: NOAA CO-OPS (Center for Operational Oceanographic Products and Services), <https://tidesandcurrents.noaa.gov>. Public domain (`17 U.S.C. § 105`). See [`tide/stations/8469198/SOURCE.md`](./tide/stations/8469198/SOURCE.md) and [`tide/testdata/noaa/SOURCE.md`](./tide/testdata/noaa/SOURCE.md).
- **Star catalog**: Myers et al., *SKY2000 Master Catalog, Version 5* (NASA Goddard Space Flight Center; CDS/VizieR `V/145`), U.S. Federal Government work (`17 U.S.C. § 105`, public domain). Navigational star numbers follow *The Nautical Almanac* (USNO). See [`astro/stars/SOURCE.md`](./astro/stars/SOURCE.md).
- **Planetary orbital elements**: E. M. Standish & J. G. Williams, NASA Jet Propulsion Laboratory (1800–2050 AD Keplerian elements, public domain).
- **Astronomical reference values**: U.S. Naval Observatory Astronomical Applications Department, <https://aa.usno.navy.mil>, U.S. Government work. See [`astro/testdata/SOURCE.md`](./astro/testdata/SOURCE.md).
- **Algorithms**: P. Schureman, *Manual of Harmonic Analysis and Prediction of Tides* (USC&GS Special Pub. 98); Jean Meeus, *Astronomical Algorithms* (2nd ed.); F. J. Ballesteros (2012) `B-V` effective temperature.

## License

[MIT License](./LICENSE) — Copyright (c) 2026 [Neomantra Corp](https://www.neomantra.com).

----
Made with :heart: and :fire: by the team behind [Nimble.Markets](https://nimble.markets).
