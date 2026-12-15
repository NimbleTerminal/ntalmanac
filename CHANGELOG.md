# `ntalmanac` CHANGELOG

Notable changes to [`ntalmanac`](https://github.com/NimbleTerminal/ntalmanac) (`nimbleterminal.dev/ntalmanac`) are recorded here. Versions follow Semantic Versioning; the API may change during the `v0.x` series.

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
