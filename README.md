# ntalmanac — Offline Tide & Celestial Almanac for Go

<p>
    <a href="https://github.com/NimbleTerminal/ntalmanac/tags"><img src="https://img.shields.io/github/tag/NimbleTerminal/ntalmanac.svg" alt="Latest Release"></a>
    <a href="https://pkg.go.dev/nimbleterminal.dev/ntalmanac"><img src="https://pkg.go.dev/badge/nimbleterminal.dev/ntalmanac.svg" alt="Go Reference"></a>
    <a href="https://github.com/NimbleTerminal/ntalmanac/actions/workflows/ci.yml"><img src="https://github.com/NimbleTerminal/ntalmanac/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
    <a href="https://nimbleterminal.github.io/ntalmanac/"><img src="https://img.shields.io/badge/demo-WebAssembly-4dd8f0.svg" alt="Live Demo"></a>
    <a href="./LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
    <a href="./CODE_OF_CONDUCT.md"><img src="https://img.shields.io/badge/Contributor%20Covenant-2.1-4baaaa.svg" alt="Code Of Conduct"></a>
</p>

Predict the tide at a NOAA station and see which celestial bodies are above the horizon at the same instant. `ntalmanac` includes the harmonic constants of 1,369 NOAA tide stations, positions for the Sun, Moon and five naked-eye planets, equinoxes, moon phases and zodiac signs, and 8,884 stars from NASA Goddard’s SKY2000 catalog. The library runs offline on native Go and WebAssembly using only the standard library.

[Try the browser demos](https://nimbleterminal.github.io/ntalmanac/) · [Guide](https://nimbleterminal.github.io/ntalmanac/docs/) · [Example programs](./examples) · [Tide API](https://pkg.go.dev/nimbleterminal.dev/ntalmanac/tide) · [Astro API](https://pkg.go.dev/nimbleterminal.dev/ntalmanac/astro)

<p>
    <a href="https://nimbleterminal.github.io/ntalmanac/?demo=tidechart"><img src="docs/images/tidechart.png" width="49%" alt="Stamford Harbor Tide & Twilight Chart Demo"></a>
    <a href="https://nimbleterminal.github.io/ntalmanac/?demo=skydome"><img src="docs/images/skydome.png" width="49%" alt="SKY2000 Planisphere Demo"></a>
</p>
<p>
    <a href="https://nimbleterminal.github.io/ntalmanac/?demo=celnav"><img src="docs/images/celnav-globe.png" width="49%" alt="Circles of equal altitude for a three-star fix, crossing at the observer"></a>
    <a href="https://nimbleterminal.github.io/ntalmanac/?demo=celnav"><img src="docs/images/celnav-sphere.png" width="49%" alt="The sky sphere around the observer with sight lines to three stars"></a>
</p>

> **Not for navigation.** These are predictions from published harmonic and low-precision astronomical models. They ignore weather, storm surge, river flow, and local datum changes, and they carry no guarantee. Use official NOAA tide tables, charts, and USNO almanacs for any decision that matters.

## Installation

The library and CLI require Go 1.22 or newer and build with `CGO_ENABLED=0`.

```sh
go get nimbleterminal.dev/ntalmanac@latest
```

## Quickstart

Find the NOAA station nearest a position, then, at Stamford Harbor, look up the next high or low water and the Sun’s altitude at the observation time.

```go
package main

import (
	"fmt"
	"log"
	"time"

	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/tide/noaa"
)

func main() {
	// Which station is nearest 41.04°N, 73.54°W?
	info, km, err := noaa.Nearest(41.04, -73.54)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("nearest: %s %s (%s), %.1f km\n", info.ID, info.Name, info.Region, km)

	st, err := noaa.Station(info.ID) // 8469198, Stamford Harbor
	if err != nil {
		log.Fatal(err)
	}
	t := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)

	datum := st.DefaultDatum() // MLLW, or MSL where NOAA publishes no datums
	state, err := st.State(t, datum)
	if err != nil {
		log.Fatal(err)
	}
	sun := astro.Sun(t, st.Lat, st.Lon)
	fmt.Printf("%.2f m above %s, next %s at %s, Sun altitude %.1f°\n",
		state.Height, datum, state.Next.Kind, state.Next.Time.Format(time.RFC3339), sun.Altitude)
}
```

```
nearest: 8469198 Stamford Harbor (CT), 0.6 km
0.09 m above MLLW, next low at 2026-06-12T19:27:32Z, Sun altitude 53.5°
```

The [**guide**](https://nimbleterminal.github.io/ntalmanac/docs/) covers finding a station, predicting, datums, time zones, the Sun, Moon, planets and stars, and building your own station pack. Its source is in [`docs/hugo`](./docs/hugo).

## Package Overview

| Package | Key Types & Functions | Purpose |
| --- | --- | --- |
| [`ntalmanac/tide`](./tide) | `Station`, `State`, `Event`, `EventKind`, `Constituent`, `ParseNOAA`, `Pack`, `ParsePack`, `EncodePack`, `StationInfo`, `ParseNOAAStations` | Offline NOAA harmonic tide height, rate, high/low water root-finding, datum conversion (`MLLW`, `MSL`, `MHW`, `NAVD88`, ...), a reader for packs of stations, and a parser for NOAA's station payloads. Embeds no station data |
| [`ntalmanac/tide/noaa`](./tide/noaa) | `Pack`, `Station`, `Nearest` | One embedded pack, 345,013 bytes, of 1,369 NOAA harmonic stations: look one up by id or by position. Importing it is what adds the data to a binary |
| [`ntalmanac/astro`](./astro) | `Position`, `Phase`, `SunTimes`, `MoonTimes`, `Sun`, `Moon`, `MoonPhase`, `SunEvents`, `MoonEvents`, `LocalDay`, `SiderealTime`, `LocalSiderealTime` | Apparent topocentric Sun and Moon altitude/azimuth (with Sæmundsson refraction and lunar parallax), lunar illumination/phase, sidereal time (GHA of Aries), rise/set/twilight events, and the bounds of a local calendar day |
| [`ntalmanac/astro`](./astro) *(planets & stars)* | `PlanetName`, `PlanetState`, `Planet`, `Planets`, `Star`, `StarFrame`, `Stars`, `NavigationalStars`, `StarByName`, `StarPosition`, `StarEquatorial`, `NewStarFrame`, `StarRGB` | Apparent positions and magnitudes of `Mercury`–`Saturn`, embedded 8,884-star `SKY2000` v5 catalog (`V <= 6.5`), 58 USNO navigational stars, zero-allocation sky projection (`ForEachCatalogStar`), and Planckian `B-V` linear sRGB colors |
| [`ntalmanac/astro`](./astro) *(events & zodiac)* | `Seasons`, `MoonPhases`, `MoonApsides`, `MoonDistance`, `SunEcliptic`, `MoonEcliptic`, `PlanetEcliptic`, `Ecliptic`, `Sign`, `Ayanamsa`, `Constellation`, `ParseConstellationTable`, `ConstellationTable` | Equinoxes and solstices, the instants of the Moon's primary phases, perigees and apogees, and a body's sign in the tropical zodiac, a sidereal zodiac (Lahiri, Fagan-Bradley, Raman, Krishnamurti), or, with a caller-supplied table, the IAU constellation behind it |
| [`ntalmanac/cmd/ntalmanac`](./cmd/ntalmanac) | `ntalmanac` CLI | Offline daily tide at any station in the pack, sunrise/sunset/twilight, Moon phase, and optional `-at HH:MM` celestial sight table |
| [`ntalmanac/cmd/ntstations`](./cmd/ntstations) | `ntstations` | Rebuilds the pack from NOAA (`task stations:update`). The only code in the repository that uses the network |
| [`ntalmanac/examples`](./examples) | `tidechart`, `skydome`, `celnav`, `zodiac` | Separate Go module with interactive terminal + browser WebAssembly demos (`bubbletea/v2`, `ntpicture`, `ntcharts3d`, `booba`) |

## Demos

Interactive terminal and WebAssembly demos live in [`examples/`](./examples) as an isolated Go module so the root `nimbleterminal.dev/ntalmanac` library stays strictly zero-dependency. Try them in your browser at **[nimbleterminal.github.io/ntalmanac](https://nimbleterminal.github.io/ntalmanac/)** or run them locally:

| Demo | Command | Highlights |
| --- | --- | --- |
| **[Tide Chart](./examples/tidechart)** | `task run-tidechart` | Harmonic tide curve for any packed station (press `s` to search, Stamford initially), civil/nautical/astronomical twilight bands, lunar phase icon, mouse/touch click-and-drag scrubbing, cycling through the selected station’s datums, Kitty/Sixel/cell fallback |
| **[Sky Dome](./examples/skydome)** | `task run-skydome` | Stereographic overhead planisphere of all 8,884 `SKY2000` stars (`B-V` colors), Sun, Moon, `Mercury`–`Saturn`, click-to-inspect star/planet reticle, drag/scroll sky rotation, and 5 observatories |
| **[Celestial Nav](./examples/celnav)** | `task run-celnav` | Coastal sextant workbench pairing harbor tide state with Aries GHA, navigational planets, all 58 USNO navigational stars, wheel scrolling, click-to-inspect `SHA`/`LHA` sight reductions, and 3-star fix triads; beside them the fix in 3D with `ntcharts3d` (`v` switches): circles of equal altitude on a globe (`e` cycles its surface: NASA Blue Marble photograph, a toon Earth in day and night with city lights, plain), or the sky sphere around the observer; the Moon's distance and apparent size, with supermoons flagged; `n` jumps to now |
| **[Zodiac](./examples/zodiac)** | `task run-zodiac` | Chart wheel of the Sun, Moon and planets (`☉ ☽ ☿ ♀ ♂ ♃ ♄`) under the tropical zodiac, four sidereal conventions or (with a caller-supplied table) the IAU constellations; the aspects between them (`☌ ⚹ □ △ ☍`); equinoxes and solstices; the Moon's next phases, perigee and apogee; a day of almanac time per second |

Every demo can be driven from the keyboard alone: `space` plays or pauses, `,` `.` and `[` `]` step time, and `tab` selects where there is something to select. The mouse does the same things. The [guide's Demos page](https://nimbleterminal.github.io/ntalmanac/docs/guide/demos/) lists every key.

```sh
task web:serve   # compile WASM demos and serve the gallery at http://127.0.0.1:8018
```

## Tide Prediction (`ntalmanac/tide`)

Height is the sum of NOAA's harmonic constituents about mean sea level, converted to a requested datum (default `MLLW`). Equilibrium arguments (`V0`) and per-year node factors (`f`, `u`) follow Schureman, matching NOAA CO-OPS conventions. The nodal table covers 120 NOAA constituent names: the standard 37 and the shallow-water, compound and minor ones that stations such as Anchorage, AK publish. High and low waters are zeros of the analytic derivative of that sum, located by coarse-to-fine scanning and bisected to a millisecond.

All times returned by the library are UTC `time.Time` (see [Time zones](#time-zones)). Heights are meters. Datums are NOAA levels (`tide.MLLW`, `tide.MHW`, `tide.NAVD88`, ...); an empty datum name selects `MLLW`. Asking for an unknown or unavailable datum returns an error naming it and listing the station's available levels, never a silent zero.

### Stations

Package `tide` holds the prediction code and embeds no station data. Package [`tide/noaa`](./tide/noaa) embeds one binary pack of NOAA's harmonic stations, so importing it is what puts the data, 345,013 bytes, into a binary. The pack holds 1,369 of the 1,374 stations NOAA listed on 2026-11-24, in the US and a few other countries; the five it lacks are named in [`tide/noaa/SOURCE.md`](./tide/noaa/SOURCE.md).

```go
st, err := noaa.Station("8469198")        // a fresh copy of one station, or an error naming the id
info, km, err := noaa.Nearest(lat, lon)   // nearest station by great-circle distance, without decoding it
for _, i := range noaa.Pack().Stations() { // every station's id, name, position and zone, sorted by id
	fmt.Println(i.ID, i.Name, i.Region)
}
```

`Station` carries `Region` (NOAA's `state` value as spelled, such as `CT` or `Fiji`), `UTCOffset` and `ObservesDST` beside its name, position, datums and constituents.

**Stations without datums.** For 51 stations NOAA publishes harmonic constants but no datums. They are packed with a single level, `MSL` at 0, so their heights are relative to mean sea level and their station datum is unknown. The empty datum name still means `MLLW`, which these stations lack, so it is an error there. Pass `st.DefaultDatum()`, which is `MLLW` where the station has it and `MSL` otherwise. The CLI does this when you give no `-datum`.

**Your own station.** For a station outside the pack, save its CO-OPS metadata payloads. The first two are metric, must describe the same station, and every constituent in the first must be one the nodal table knows. The third carries the name, position and time zone that the first two lack.

```
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/harcon.json?units=metric
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/datums.json?units=metric
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}.json
```

```go
st, err := tide.ParseNOAA(harconJSON, datumsJSON)
if err != nil {
	return err
}
infos, err := tide.ParseNOAAStations(stationJSON) // stations/{id}.json
if err != nil {
	return err
}
if err := st.ApplyInfo(infos[0]); err != nil { // name, region, lat, lon, UTCOffset, ObservesDST
	return err
}
```

**Your own pack.** `tide.EncodePack(stations, source)` writes the binary format and `tide.ParsePack(data)` reads it, so an application can ship a smaller or different set of stations without importing `tide/noaa`. A `*tide.Pack` has the same `Station`, `Nearest` and `Stations` methods as the `noaa` package functions, plus `Len` and `Source`.

**Not covered.** NOAA subordinate stations (which give offsets from a reference station rather than harmonic constants), any source other than NOAA, observed water levels or surge, and the stations NOAA publishes without a mean sea level datum.

### Time zones

Every time the library returns is UTC. The station's zone fields are metadata, not a clock:

- `Station.UTCOffset` is NOAA's fixed standard-time offset from UTC (`-5h` for Stamford). It has no daylight saving in it.
- `Station.ObservesDST` only says whether the place observes daylight saving. It does not say when.
- `Station.StandardZone()` is a fixed zone at `UTCOffset`, named like `UTC-05:00`: standard time all year, NOAA's local standard time.

For correct civil time, including daylight saving, convert to an IANA zone with `time.LoadLocation`, or use `time.Local` for the user's own. A binary that calls `LoadLocation` should `import _ "time/tzdata"` so it does not depend on the host's zone database.

```go
next := state.Next.Time // UTC
local := time.Local     // or an IANA zone from time.LoadLocation("America/New_York")
fmt.Println(next.In(local).Format("15:04 MST"))             // 15:27 EDT on a US Eastern machine
fmt.Println(next.In(st.StandardZone()).Format("15:04 MST")) // 14:27 UTC-05:00
```

The CLI shows times in the system zone unless `-tz` names another. For a pack station, its header names that zone unless, that year, the zone has the station's standard offset and changes its clocks exactly when the station's `ObservesDST` says it observes daylight saving, so `America/Panama` against Stamford and `America/Adak` against Honolulu are both labelled. `ObservesDST` is NOAA's flag as published, and it is wrong for some stations (many in Puerto Rico say they observe daylight saving), which only adds a label.

## Celestial Almanac (`ntalmanac/astro`)

- **Sun, Moon & Twilight**: `Sun`, `Moon`, `MoonPhase`, `SunEvents`, and `MoonEvents` report apparent topocentric positions and daily events. On polar or boundary days when a body does not rise or set, `HasRise` or `HasSet` is `false` with a zero `time.Time`. `LocalDay(year, month, day, loc)` returns the bounds of the day they report on, for listing a day's tides beside them: it starts at the first midnight where the clocks repeat midnight and where they resume where they skip it.
- **Naked-Eye Planets**: `Planets(t, lat, lon)` and `Planet(name, t, lat, lon)` compute `Mercury`, `Venus`, `Mars`, `Jupiter`, and `Saturn` using NASA JPL Keplerian elements with light-time iteration, annual aberration, precession, nutation, refraction, and phase-angle visual magnitudes.
- **SKY2000 Star Catalog & Bulk Skybox Projection**: `Stars(6.5)` returns up to all 8,884 naked-eye stars sorted brightest-first; `NavigationalStars()` returns the 58 USNO celestial-navigation stars (`#1 Alpheratz` through `#57 Markab`, plus `Polaris`). Build one `StarFrame` per observer and instant to project the catalog without heap allocations after initialization.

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

- **Events**: `Seasons(year)` returns the two equinoxes and two solstices (Meeus ch. 27, years 1000 to 3000). `MoonPhases(from, to)` returns the instants of new moon, first quarter, full moon and last quarter, and `MoonApsides(from, to)` the perigees and apogees with their distances; `MoonDistance(t)` is the distance at any instant.
- **Zodiac**: `SunEcliptic`, `MoonEcliptic` and `PlanetEcliptic` give a body's apparent ecliptic longitude and latitude. That place has a `TropicalSign()` (twelve equal signs from the March equinox), a `SiderealSign(ayanamsa, t)` (twelve equal signs fixed against the stars, about 24° behind, under a named convention), and, given a caller-supplied VI/42 table, `table.Constellation(place, t)`: the one of the 88 IAU constellations actually behind it, of which the Sun crosses thirteen. The signs are conventions and have no accuracy to state.

```go
t := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
sun := astro.SunEcliptic(t)
sid, _ := sun.SiderealSign(astro.Lahiri, t)
fmt.Println(sun.TropicalSign().Name, sid.Name) // Gemini Taurus
```

## CLI (`cmd/ntalmanac`)

```sh
go install nimbleterminal.dev/ntalmanac/cmd/ntalmanac@latest

ntalmanac                                  # today at Stamford Harbor, in the system time zone
ntalmanac -station 9455920                 # any station in the pack: Anchorage, AK
ntalmanac -date 2026-06-12 -days 3
ntalmanac -date 2026-06-12 -at 22:30       # include instantaneous celestial sight table
ntalmanac -tz America/New_York             # IANA zone for times, days, -date and -at
ntalmanac -datum MSL
ntalmanac -harcon harcon.json -datums datums.json -lat 41.04 -lon -73.54  # a station outside the pack
```

`-station` takes any id in the pack (default `8469198`). With no `-datum` the station's default datum is used: `MLLW`, or `MSL` at a station NOAA publishes no datums for. A station outside the pack loads from `-harcon` and `-datums` (the payloads described above), with `-lat` and `-lon` for its sun and moon; `-at` needs a position.

The sample below is `ntalmanac -date 2026-06-12 -at 22:30 -tz America/New_York`.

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
    …
```

Times, the day boundaries, `-date` and `-at` use the system time zone unless `-tz` names an IANA zone, and print rounded to the minute (an event in the last 30 seconds of a day prints as `24:00`). Where a zone's clocks skip midnight, a day starts when they resume, and where they repeat it, at the first (`astro.LocalDay`). The header ends with ` · times <zone>`, as in `… heights m above MLLW · times UTC`, except for a pack station whose display zone has its standard offset that year and changes its clocks that year exactly when NOAA's daylight-saving flag for the station, as NOAA publishes it, says it does. A station loaded with `-harcon` and `-datums` always gets the label. The moon phase line shows the phase at local noon; an absent event prints as `—`.

## Accuracy

Tides are measured against NOAA CO-OPS predictions pinned in [`tide/testdata/noaa`](./tide/testdata/noaa), at six stations: Stamford Harbor CT (`8469198`), Anchorage AK (`9455920`), San Francisco CA (`9414290`), Pensacola FL (`8729840`), Honolulu HI (`1612340`) and Eugene Island LA (`8764311`). These figures cover the periods and datums below. The Sun, Moon and stars are measured against U.S. Naval Observatory reference tables for Stamford pinned in [`astro/testdata`](./astro/testdata). `go test -v ./...` prints these figures.

| What | Reference | Result |
| --- | --- | --- |
| Stamford 6-minute tide heights, Jan and Jun 2026 (14,640 rows) | NOAA CO-OPS | RMS 0.3 mm, max 0.7 mm |
| Stamford high/low events, 2026 (1,411) and 2031 (1,410) | NOAA CO-OPS hilo | count and kind match exactly; time error max 30.7 s; height error max 0.7 mm |
| Anchorage 6-minute tide heights, 2026-06-12 to 14 (720 rows) | NOAA CO-OPS | RMS 7.3 mm, max 11.1 mm |
| Anchorage high/low events, Jun 2026, Dec 2026 and Mar 2031 (356) | NOAA CO-OPS hilo | time error max 42.0 s; height error max 11.8 mm |
| San Francisco high/low events, Jun 2026 (116) | NOAA CO-OPS hilo | time error max 31.1 s; height error max 0.9 mm |
| Pensacola high/low events, Jun 2026 (60) | NOAA CO-OPS hilo | time error max 58.4 s; height error max 0.7 mm |
| Honolulu high/low events, Jun 2026 (116), MLLW | NOAA CO-OPS | max 39.9 s and 0.6 mm |
| Eugene Island, Jun 2026, MSL only | NOAA CO-OPS | all 82 listed events within 34 s and 0.6 mm. Six-minute heights (7,200): RMS 0.30 mm, max 0.65 mm |
| Sunrise, sunset, civil/nautical/astronomical twilight | USNO | max 32 s (USNO rounds to the minute) |
| Moonrise and moonset | USNO | max 27 s |
| Sun position (`2026-06-12 19:27 UTC`) | USNO celnav | 0.007° |
| Moon position, the same instant | USNO celnav | 0.005° |
| Aries GHA (sidereal time), the same instant | USNO celnav | 0.0002° |
| 28 navigational stars (GHA/Dec & refracted alt/az) | USNO celnav | equatorial max 0.89″ (0.00025°), altitude max 0.0010° |
| Venus, Mars, Jupiter positions, the same instant | USNO celnav | equatorial max 0.009° (0.5′) |
| Moon illumination, every day of 2026 | USNO | max 0.005 |
| New, quarter and full moon instants, 2026 (50) | USNO | count and kind match; max 1 min 54 s (USNO rounds to the minute) |
| All 27 lunar perigees and apogees of 2026 | JPL DE440s | maximum time error 8 min 23 s, maximum distance error 25.4 km |
| Apogee of October 1988 | Meeus, example 50.a | 2 min 11 s, 12 km |
| June solstice of 1962 | Meeus, example 27.a | the same Julian Ephemeris Day to five decimals |

Anchorage, with a mean range of about 8 m and 120 constituents, has the largest height errors, about 1 cm. At Eugene Island the model also resolves a low/high pair on June 12 separated by 0.17 mm in height. NOAA’s high/low list omits that pair.

NOAA's predictions run the lunar constituent `M1` about 20.3° ahead of Schureman's astronomical argument, half a year of the lunar perigee's motion. The library reproduces NOAA's convention deliberately, so that its predictions match NOAA's: its `M1` argument takes the perigee as it stood on January 1, where `V0` is evaluated. That convention was inferred from NOAA's predictions at the four stations, not from NOAA's code; the best-fit offset of the library's argument against NOAA is within 1.5° at all four (`tide/m1_test.go`).

Limits: predictions cover the years −3000 to 6999, the span the astronomical arguments are evaluated for, and `Extremes` a range of at most 100 years; an instant or a range outside those is an error. Two tidal extremes less than about a minute apart (a sub-millimeter ripple on a stand) may be reported as one or missed. At 00:00 UTC on January 1 each year's constants make the height step by millimeters to a few centimeters, as NOAA's predictions do. A turning point there is reported once when the two years place it within ten minutes either side, and a high or low reported at the boundary itself takes the height of whichever year makes it the extreme. Where the step is comparable to the rise or fall between extremes, at a stand or a station with a weak tide, one high or low water can show as two or three events near the boundary, and a high and a low either side of it can be out of order in height.

`Seasons` reproduces Meeus's method, whose stated error is under a minute for 1951 to 2050, but it has not been compared with USNO's published instants: the USNO service could not be reached when it was written. The sidereal zodiac offsets are each convention's defining value carried by IAU 1976 precession, and agree with the values usually quoted for 2000 to within two arcminutes; they are not checked against an ephemeris.

## Open Collaboration

Run `task ci` before submitting changes. It checks Go formatting and module tidiness, vets across six targets (`darwin`, `linux`, `windows`, and `js/wasm`), runs the test suite (including fuzz seed corpora), and verifies `js/wasm` and native builds. The examples module requires Go 1.27.0 or newer. To run the full check, use the development toolchain pinned in [go.mod](./go.mod) and [Task](https://taskfile.dev).

Fuzz targets (`FuzzXxx` functions in `fuzz_test.go` files across `tide`, `astro`, and `cmd/ntalmanac`) cover NOAA JSON parsing, tide prediction invariants, celestial/planetary/star reductions, and CLI flag handling. `go test` runs their seed corpora. `task fuzz-smoke` runs every target briefly the way the NimbleTerminal fuzzing fleet at [fuzz.nimbleterminal.com](https://fuzz.nimbleterminal.com) (`ntfuzz`) does, one process on one CPU; `task fuzz TARGET=FuzzParseNOAA FUZZTIME=5m` works one target harder. Commit any crash reproducer under `testdata/fuzz/` alongside its fix so it stays a regression test.

```sh
task ci                             # full check, cross-vet, test, and wasm/native build gate
task test-race                      # race detector test suite
task fuzz-smoke                     # every fuzz target, 5s each (override with FUZZTIME=30s)
task fuzz TARGET=FuzzParseNOAA      # fuzz a single target across all CPUs (default FUZZTIME=5m)
task stations:update                # rebuild the NOAA pack from the network (about 45 minutes)
task docs:hugo:serve                # serve the guide while editing it (needs hugo, extended)
task web:site                       # the demo gallery with the guide at its /docs/, as Pages serves them
```

`task stations:update` runs `cmd/ntstations`, which downloads NOAA's harmonic stations and rewrites `tide/noaa/stations.ntpack`, its generated `SOURCE.md` and the Stamford test data; pass it flags after `--`. It sends one request per second (`-interval`) because NOAA answers a faster client with HTTP 403, and stops on a 403 without retrying. A full run is about 2,750 requests, so `-cache DIR` keeps each response and lets an interrupted run resume, and `-offline` with `-cache DIR` rebuilds from those responses without making any request. The retrieval date it records is `-retrieved YYYY-MM-DD`, or today when it fetched anything; a run entirely from the cache needs `-retrieved`, as in `task stations:update -- -offline -retrieved 2026-11-24 -cache DIR`. It checks each station for plausibility and lists any it skips, with the reason, in `SOURCE.md`, and writes nothing unless the pack it encoded reads back whole. It is the only code in the repository that uses the network, and `task ci` never runs it.

The guide is a Hugo site in [`docs/hugo`](./docs/hugo); its theme is a git submodule, so run `git submodule update --init` once. `guide_test.go` runs the guide's examples and fails when a page's printed output no longer matches the library, so change an example in both places.

Contributions and feedback are welcome. Please adhere to our [Code of Conduct](./CODE_OF_CONDUCT.md).

- [Report an issue](https://github.com/NimbleTerminal/ntalmanac/issues)
- [Submit a pull request](https://github.com/NimbleTerminal/ntalmanac/pulls)

## Sources and Attribution

- **Tide constituents, datums and prediction oracles**: NOAA CO-OPS (Center for Operational Oceanographic Products and Services), <https://tidesandcurrents.noaa.gov>. NOAA's data for US stations is a U.S. Government work (`17 U.S.C. § 105`, public domain). The pack also holds 23 stations that NOAA lists under a place other than a US state or territory (named by code or in words), such as Bermuda, Fiji and Mexico, or under no place, and for which NOAA does not state the status of the underlying observations. [`tide/noaa/SOURCE.md`](./tide/noaa/SOURCE.md) gives the retrieval URLs and date, the pack's SHA-256, a provenance and licence table that lists those stations, the stations without datums, and the stations skipped. The Stamford test data and the prediction oracles are described in [`tide/testdata/stations/8469198/SOURCE.md`](./tide/testdata/stations/8469198/SOURCE.md) and [`tide/testdata/noaa/SOURCE.md`](./tide/testdata/noaa/SOURCE.md).
- **Star catalog**: Myers et al., *SKY2000 Master Catalog, Version 5* (NASA Goddard Space Flight Center; CDS/VizieR `V/145`), U.S. Federal Government work (`17 U.S.C. § 105`, public domain). Navigational star numbers follow *The Nautical Almanac* (USNO). See [`astro/stars/SOURCE.md`](./astro/stars/SOURCE.md).
- **Constellation boundaries**: N. G. Roman, *Identification of a Constellation from a Position* (PASP 99, 695, 1987; CDS `VI/42`), which tabulates the IAU's 1928 boundaries. Callers supply their own table. See [`astro/constellations/SOURCE.md`](./astro/constellations/SOURCE.md).
- **World images (Celestial Nav demo only)**: NASA Earth Observatory, *Blue Marble Next Generation* (December 2004), a U.S. Government work, and a drawn Earth made from [Natural Earth](https://www.naturalearthdata.com) vectors, public domain. They are embedded in the `examples` module, not in the library. See [`examples/celnav/earth/SOURCE.md`](./examples/celnav/earth/SOURCE.md).
- **Planetary orbital elements**: E. M. Standish & J. G. Williams, NASA Jet Propulsion Laboratory (1800–2050 AD Keplerian elements, public domain).
- **Astronomical reference values**: U.S. Naval Observatory Astronomical Applications Department, <https://aa.usno.navy.mil>, U.S. Government work. See [`astro/testdata/SOURCE.md`](./astro/testdata/SOURCE.md).
- **Algorithms**: P. Schureman, *Manual of Harmonic Analysis and Prediction of Tides* (USC&GS Special Pub. 98); Jean Meeus, *Astronomical Algorithms* (2nd ed.); F. J. Ballesteros (2012) `B-V` effective temperature.

## License

[MIT License](./LICENSE) — Copyright (c) 2026 [Neomantra Corp](https://www.neomantra.com).

----
Made with :heart: and :fire: by the team behind [Nimble Terminal](https://nimbleterminal.dev).
