# `ntalmanac` CHANGELOG

Notable changes to [`ntalmanac`](https://github.com/NimbleTerminal/ntalmanac) (`nimbleterminal.dev/ntalmanac`) are recorded here. Versions follow Semantic Versioning; the API may change during the `v0.x` series.

## [Unreleased]

### Added

- `astro.LocalDay(year, month, day, loc)` returns the bounds of a local calendar day as UTC instants: the day `SunEvents` and `MoonEvents` report on, and the range to give `Station.Extremes` for the same day. It starts at the first midnight where the clocks repeat midnight and where they resume where they skip it. `cmd/ntalmanac`, the guide's examples and `tidechart`'s time gridlines use it.

### Fixed

- `cmd/ntalmanac`: a day whose midnight the clocks repeat, by falling back across 00:00 in a zone east of Greenwich (Asia/Amman on 2021-10-29), now starts at the first midnight. Its first hour was listed under the day before.
- `celnav`: the Sun's geographic position, the edge of daylight and the toon Earth's day and night no longer lean north by the refraction at the pole, up to 0.5° at an equinox.
- `tidechart`: the time gridlines and their date labels stay on the clock's three- and twelve-hour marks across a daylight-saving change, and in the text view the cursor's time is written under the cursor.
- `celnav`: `shift` with an arrow slides the 3D chart, as a `shift`-drag does.
- `skydome`: `j` and `k` walk every star that is up, so the keyboard reaches the unnamed stars a click selects.

### Changed

- `tide`: `Height`, `State` and `Extremes` return an error for an instant outside the years −3000 to 6999, the span the astronomical arguments are evaluated for. They returned a number from arguments held at that limit. `Extremes` also returns an error for a range longer than 100 years, and `cmd/ntalmanac` checks a table's whole span before printing any of it.
- `astro`: a nil `*time.Location` means UTC to `SunEvents` and `MoonEvents` (it panicked), `Stars` and `ForEachCatalogStar` select no star for a magnitude limit that is not a number (they selected all), and a nil `*ConstellationTable` yields the empty `Constellation` (it panicked).
- The `examples/` module builds with Bubble Tea v2.4.1, `booba` v0.15.0, `ntpicture` v0.3.2, `ntcharts3d` v0.6.1 and `nt3d` v0.16.2. `booba-assets` no longer writes the legacy `ghostty-web/` directory into the gallery.

## [0.1.0] - 2026-12-15

Initial release of `nimbleterminal.dev/ntalmanac`, a zero-dependency offline tide prediction and celestial almanac library for Go (`CGO_ENABLED=0`, native and `js/wasm`).

### Added

- **Harmonic tide prediction (`ntalmanac/tide`)**: offline water-level prediction (`Station.Height`), rate and surrounding extremes (`Station.State`), and coarse-to-fine analytic derivative root-finding (`Station.Extremes`) across 120 NOAA harmonic constituents, including Schureman equilibrium arguments (`V0`), per-year node factors (`f`, `u`), NOAA's `M1` perigee convention, datum conversion (`MLLW`, `MSL`, `MHW`, `MHHW`, `NAVD88`, `LAT`, `HAT`, …) with `Station.DefaultDatum()` for MSL-only stations, NOAA metadata parsers (`ParseNOAA`, `ParseNOAAStations`, `Station.ApplyInfo`), and a deterministic binary station-pack codec (`EncodePack`, `ParsePack`, `Pack`). Embeds no station data.
- **Embedded NOAA station pack (`ntalmanac/tide/noaa`)**: 1,369 of the 1,374 harmonic tide stations published by NOAA CO-OPS as of 2026-11-24 (including 51 MSL-only stations; provenance and the five skipped stations are recorded in `tide/noaa/SOURCE.md`), with lookup by NOAA station ID (`noaa.Station`) or great-circle distance (`noaa.Nearest`).
- **Celestial almanac (`ntalmanac/astro`)**:
  - Apparent topocentric Sun and Moon positions (`Sun`, `Moon`, with Sæmundsson atmospheric refraction and lunar parallax), lunar illumination and phase (`MoonPhase`, `MoonDistance`), sidereal time (`SiderealTime`, `LocalSiderealTime`), and local civil-day sunrise, sunset, civil/nautical/astronomical twilight, moonrise, and moonset (`SunEvents`, `MoonEvents`).
  - Five classical naked-eye planets (`Mercury`–`Saturn`: `Planet`, `Planets`) from NASA JPL Keplerian elements (1800–2050) with light-time iteration, annual aberration, IAU 1976 precession, nutation, refraction, and phase-angle visual magnitudes.
  - Embedded 8,884-star NASA GSFC `SKY2000` v5 naked-eye catalog (`V <= 6.5`: `Stars`, `NavigationalStars` for all 58 USNO navigational stars, `StarByName`, `StarEquatorial`, `StarPosition`), zero-allocation bulk horizon projection (`StarFrame`, `ForEachCatalogStar`), and Planckian `B-V` linear sRGB colors (`StarRGB`).
  - Equinoxes and solstices (`Seasons`, years 1000–3000), primary lunar phase instants (`MoonPhases`), lunar perigees and apogees (`MoonApsides`), apparent geocentric ecliptic coordinates (`SunEcliptic`, `MoonEcliptic`, `PlanetEcliptic`), tropical zodiac signs (`Ecliptic.TropicalSign`), sidereal zodiac signs under named ayanamsa conventions (`Lahiri`, `FaganBradley`, `Raman`, `Krishnamurti`: `Ecliptic.SiderealSign`), and IAU constellation lookups from a caller-supplied CDS `VI/42` boundary table (`ParseConstellationTable`, `ConstellationTable`).
- **Command-line tools**:
  - `cmd/ntalmanac`: offline daily tide table, sunrise/sunset/twilight, Moon phase, and optional `-at HH:MM` celestial sight table for any packed or custom (`-harcon` / `-datums`) NOAA station in the system or `-tz` IANA time zone.
  - `cmd/ntstations` (`task stations:update`): paced NOAA CO-OPS station downloader and offline cache builder that regenerates `tide/noaa/stations.ntpack` and `tide/noaa/SOURCE.md`.
- **Interactive terminal & WebAssembly demos (`examples/`, separate Go module)** built with Bubble Tea v2.3.0, `booba` v0.14.0, `ntpicture` v0.3.1, and `ntcharts3d` v0.5.0:
  - `tidechart`: 24h/72h harmonic tide & twilight curve with station search and local datum cycling.
  - `skydome`: stereographic `SKY2000` planisphere across five observatories.
  - `celnav`: coastal sextant & 3-star fix workbench with 3D globe (NASA Blue Marble, sun-lit toon Earth, or plain graticule) and local sky-sphere views.
  - `zodiac`: ecliptic chart wheel and band across tropical, sidereal, and caller-supplied IAU constellation schemes, with aspects, seasons, and lunar phases/apsides.
- **Verification & documentation**: pinned NOAA prediction oracles across six stations (Stamford CT, Anchorage AK, San Francisco CA, Pensacola FL, Honolulu HI, and MSL-only Eugene Island LA in `tide/testdata/noaa`) and USNO/JPL reference tables at Stamford (`astro/testdata`), nine `FuzzXxx` targets, Node WASM smoke tests, and a Hugo guide (`docs/hugo`) verified by `guide_test.go` and published beside the browser demo gallery.

### Notes

- The root library and CLI require Go 1.22 or newer and have zero external dependencies; the `examples/` module requires Go 1.27.0 or newer.
- Predictions are from published harmonic and low-precision astronomical models, ignore weather, storm surge, river flow, and local datum changes, and are **not for navigation**.

[0.1.0]: https://github.com/NimbleTerminal/ntalmanac/releases/tag/v0.1.0
