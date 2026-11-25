// Copyright (c) 2026 Neomantra Corp.

//go:build !race

package noaa

// raceDetector says whether the tests run under the race detector, which makes
// TestYearBoundaries some thirty times slower.
const raceDetector = false
