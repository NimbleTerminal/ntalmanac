# Working on ntalmanac

## Overview

`ntalmanac` (`nimbleterminal.dev/ntalmanac`) is a pure-Go offline nautical and celestial almanac library: `tide` predicts tides from NOAA harmonic constituents, `tide/noaa` embeds as one binary pack the NOAA harmonic stations published with usable constants, a mean sea level reference and plausible datums (1,369 of the 1,374 listed on 2026-11-24; `tide/noaa/SOURCE.md` names the rest), `cmd/ntstations` rebuilds that pack from NOAA, and `astro` computes sun, moon, planet and star positions, phases, rise/set/twilight events, equinoxes and solstices, moon phase and apsis instants, and zodiac signs (tropical, sidereal, and IAU constellation). It is used by games and coastal/sky apps on the Nimble Terminal platform.

## Core Constraints

- **Dependencies**: zero non-stdlib dependencies. `CGO_ENABLED=0`. Must pass `GOOS=js GOARCH=wasm go build ./...` (`task wasm`).
- **Go version**: the `go.mod` `go` directive is the minimum the code needs (1.22, checked by building and testing with go1.22.12); raise it only when code needs a newer language feature or API. The `toolchain` line is the development toolchain.
- **License header**: every Go file starts with `// Copyright (c) 2026 Neomantra Corp.`
- **Units**: heights are meters. Tide heights are relative to a named datum (default MLLW). Constituent phases are degrees (Greenwich, NOAA `phase_GMT`); speeds are degrees per hour. Keep constituent names exactly as NOAA spells them.
- **No wall clock**: no `time.Now()` in library code; only in `cmd/` mains. Times returned by the library are UTC `time.Time`. Display code formats in the system time zone (`time.Local`), overridable; the demos show Stamford and use `America/New_York`. Binaries `import _ "time/tzdata"`.
- **Sun/moon vectors** (astro): direction points toward the body, `x = cos(alt)·sin(az)`, `y = cos(alt)·cos(az)`, `z = sin(alt)`, azimuth clockwise from north.
- **FMA hygiene**: wrap float products feeding sums as `float64(a*b) + c` where cheap. Bit-exactness across architectures is not required.
- **Station data**: package `tide` embeds none; only `tide/noaa` embeds the pack (`tide/noaa/stations.ntpack`, generated, with `SOURCE.md`). There is no `tide.Stamford`: Stamford is `noaa.Station("8469198")`, and its JSON is test data in `tide/testdata/stations/8469198`.
- **Errors, not silent zeros**: an unknown or missing datum returns an error naming it and the available ones. The empty datum means MLLW and is an error at an MSL-only station (no published datums; only `MSL` at 0); use `DefaultDatum()`.
- **Pinned data**: embedded or pinned NOAA and USNO/NASA data records its source URL and retrieval date (`SOURCE.md`). NOAA-served stations are allowed, including those outside US jurisdiction, with provenance recorded in `SOURCE.md`; other sources must be public domain.
- **Zodiac**: signs are conventions, not measurements. State which scheme (tropical, sidereal with a named ayanamsa, or IAU constellation) and never give a sign an accuracy figure. Callers supply the VI/42 boundary table. Its provenance and distribution decision are recorded in `astro/constellations/SOURCE.md`.
- **Accuracy targets**: tide high/low within ±6 min and ±3 cm of NOAA; 6-minute heights RMS ≤ 3 cm, max ≤ 6 cm; sun rise/set ±1 min; moon position ±0.5°. Never loosen a tolerance to make a test pass.
- **Accuracy is tested at six stations**: Stamford CT, Anchorage AK, San Francisco CA, Pensacola FL, Honolulu HI and Eugene Island LA, against NOAA predictions pinned in `tide/testdata/noaa`. Say which stations and months a figure covers; do not generalise from them.

## Verification

Run `task ci` before finishing changes: formatting, module tidiness, cross-platform `go vet`, tests (including fuzz seed corpora), the `js/wasm` build, and the normal build. Run `task test-race` for race-detector checks and `task fuzz-smoke` (`FUZZTIME=5s`) to exercise every `FuzzXxx` target in `fuzz_test.go` the way `ntfuzz` runs them in the fleet.

The demos in `examples/` are a separate Go module so the root module stays dependency-free; they use Bubble Tea, `ntpicture`, `booba` and, for Celestial Nav's 3D views, `ntcharts3d`. Celestial Nav embeds public-domain world images for its globe (`examples/celnav/earth`, with `SOURCE.md`); the library embeds none. Every mouse action in a demo has a key, and a demo's help bar lists at most twelve keys (the browser action bar's message is capped at 2,048 bytes). `task screenshots` redraws `docs/images` from the demos' render tests.

The guide is a Hugo site in `docs/hugo` (theme `hugo-book`, a git submodule), published by the Pages workflow at `/docs/` beside the demo gallery (`task web:site`; `task docs:hugo:serve` while editing). `guide_test.go` runs the guide's examples and compares their output with the pages: when library output or an example changes, update the page and the test together.

Refresh the pack with `task stations:update` (`cmd/ntstations`). It is the only code that uses the network: one request per second, about 45 minutes, `-cache DIR` to resume, a hard stop on HTTP 403. A rebuild from the cache alone makes no request but needs `-offline -retrieved DATE`, the date the cached responses were fetched: `task stations:update -- -offline -retrieved DATE -cache DIR`. It rewrites the pack, `tide/noaa/SOURCE.md` and the Stamford test data together; never edit those by hand and never run it from `task ci` or a test.
