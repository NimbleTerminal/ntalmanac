# Working on ntalmanac

## Overview

`ntalmanac` (`nimbleterminal.dev/ntalmanac`) is a pure-Go offline nautical and celestial almanac library: `tide` predicts tides from NOAA harmonic constituents, and `astro` computes sun and moon positions, phases, and rise/set/twilight events. It is used by games and coastal/sky apps on the Nimble Terminal platform.

## Core Constraints

- **Dependencies**: zero non-stdlib dependencies. `CGO_ENABLED=0`. Must pass `GOOS=js GOARCH=wasm go build ./...` (`task wasm`).
- **Go version**: the `go.mod` `go` directive is the minimum the code needs (1.22, checked by building and testing with go1.22.12); raise it only when code needs a newer language feature or API. The `toolchain` line is the development toolchain.
- **License header**: every Go file starts with `// Copyright (c) 2026 Neomantra Corp.`
- **Units**: heights are meters. Tide heights are relative to a named datum (default MLLW). Constituent phases are degrees (Greenwich, NOAA `phase_GMT`); speeds are degrees per hour. Keep constituent names exactly as NOAA spells them.
- **No wall clock**: no `time.Now()` in library code; only in `cmd/` mains. Times returned by the library are UTC `time.Time`. Display code formats in `America/New_York`; binaries `import _ "time/tzdata"`.
- **Sun/moon vectors** (astro): direction points toward the body, `x = cos(alt)·sin(az)`, `y = cos(alt)·cos(az)`, `z = sin(alt)`, azimuth clockwise from north.
- **FMA hygiene**: wrap float products feeding sums as `float64(a*b) + c` where cheap. Bit-exactness across architectures is not required.
- **Errors, not silent zeros**: an unknown or missing datum returns an error naming it and the available ones.
- **Pinned data**: embedded or pinned NOAA and USNO/NASA data records its source URL and retrieval date (`SOURCE.md`). Public-domain sources only.
- **Accuracy targets**: tide high/low within ±6 min and ±3 cm of NOAA; 6-minute heights RMS ≤ 3 cm, max ≤ 6 cm; sun rise/set ±1 min; moon position ±0.5°. Never loosen a tolerance to make a test pass.

## Verification

Run `task ci` before finishing changes: formatting, module tidiness, cross-platform `go vet`, tests (including fuzz seed corpora), the `js/wasm` build, and the normal build. Run `task test-race` for race-detector checks and `task fuzz-smoke` (`FUZZTIME=5s`) to exercise every `FuzzXxx` target in `fuzz_test.go` the way `ntfuzz` runs them in the fleet.
