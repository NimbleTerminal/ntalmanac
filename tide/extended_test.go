// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"os"
	"testing"
	"time"
)

// anchorage is NOAA station 9455920 (Anchorage, AK) from the pinned payloads
// in testdata/stations/9455920: 120 constituents, the standard 37 and 83
// more, with a mean range of about 8 m.
func anchorage(t *testing.T) *Station {
	t.Helper()
	harcon, err := os.ReadFile("testdata/stations/9455920/harcon.json")
	if err != nil {
		t.Fatal(err)
	}
	datums, err := os.ReadFile("testdata/stations/9455920/datums.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseNOAA(harcon, datums)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAnchorageParses(t *testing.T) {
	s := anchorage(t)
	if s.ID != "9455920" {
		t.Errorf("ID = %q, want 9455920", s.ID)
	}
	if len(s.Constituents) != 120 {
		t.Errorf("%d constituents, want 120", len(s.Constituents))
	}
}

// The speed implied by each table row matches NOAA's published speed. A
// compound's composition is fixed by its speed, so this catches a wrong row
// even where the amplitude is too small to show against NOAA's predictions.
func TestExtendedSpeeds(t *testing.T) { checkTableSpeeds(t, anchorage(t)) }

// Three months of NOAA high and low waters. Speed does not settle every row:
// 3KM5 as 3·K1 + M2 and RP1 as R2 − P1 have the right speeds but arguments
// 180° from NOAA's, and each fails this test in June 2026. The solar diurnals
// (TK1, P1, S1, K1, RP1, KP1) are nearly collinear within a month. December
// 2026 is half a year on, where RP1, TK1 and S1 are reversed against K1 (P1
// and KP1 are back at the same relative phase). March 2031 is five years on,
// about a quarter of the nodal cycle, where the node factors have moved much
// of their range.
func TestAnchorageExtremesMatchNOAA(t *testing.T) {
	s := anchorage(t)
	for _, c := range []struct {
		file string
		from time.Time
	}{
		{"hilo-9455920-2026-06.json", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)},
		{"hilo-9455920-2026-12.json", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{"hilo-9455920-2031-03.json", time.Date(2031, 3, 1, 0, 0, 0, 0, time.UTC)},
	} {
		rows := loadNOAAPredictions(t, c.file)
		to := c.from.AddDate(0, 1, 0)
		got, err := s.Extremes(c.from, to, "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		want := noaaWindow(rows, c.from, to)
		if len(want) != len(rows) || len(want) < 110 {
			t.Fatalf("%s: oracle window has %d of %d rows", c.file, len(want), len(rows))
		}
		compareExtremes(t, c.file, got, want)
	}
}

func TestAnchorageHeightsMatchNOAA6Min(t *testing.T) {
	const name = "6min-9455920-2026-06-12.json"
	rows := loadNOAAPredictions(t, name)
	if len(rows) != 3*240 {
		t.Fatalf("%d rows, want three days of 6-minute rows", len(rows))
	}
	checkHeights6Min(t, anchorage(t), rows, name)
}
