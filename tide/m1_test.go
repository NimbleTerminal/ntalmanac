// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"math"
	"os"
	"strings"
	"testing"
)

// testStation builds a station from the pinned NOAA payloads in
// testdata/stations/<id> (see the SOURCE.md there).
func testStation(t *testing.T, id string) *Station {
	t.Helper()
	harcon, err := os.ReadFile("testdata/stations/" + id + "/harcon.json")
	if err != nil {
		t.Fatal(err)
	}
	datums, err := os.ReadFile("testdata/stations/" + id + "/datums.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseNOAA(harcon, datums)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// m1Fit is the outcome of m1BestOffset for one oracle.
type m1Fit struct {
	offset    float64 // degrees to add to the M1 argument for the best fit
	rms0, rms float64 // RMS height error against NOAA as predicted and at the best fit, meters
}

// m1BestOffset finds the offset of the M1 argument, in degrees, that
// minimises the RMS error of s.Height against the NOAA rows. A trial offset δ
// is applied on a copy of the station by subtracting δ from M1's phase, which
// moves its argument δ ahead. The sweep is every 5° round the circle and then
// every 0.5° within 5° of the best of those: the squared error as a function
// of the offset is close to a single sinusoid plus a constant, so the coarse
// sweep lands next to its one minimum.
func m1BestOffset(t *testing.T, s *Station, rows []noaaPrediction) m1Fit {
	t.Helper()
	c := s.clone()
	k := -1
	for i, con := range c.Constituents {
		if con.Name == "M1" {
			k = i
		}
	}
	if k < 0 {
		t.Fatalf("station %s has no M1", s.ID)
	}
	phase := c.Constituents[k].Phase
	rmsAt := func(offset float64) float64 {
		c.Constituents[k].Phase = phase - offset
		rms, _, _ := compareNOAA(t, c, rows)
		return rms
	}
	fit := m1Fit{rms0: rmsAt(0), rms: math.Inf(1)}
	coarse := 0.0
	for d := -180.0; d < 180; d += 5 {
		if rms := rmsAt(d); rms < fit.rms {
			coarse, fit.rms = d, rms
		}
	}
	fit.offset = coarse
	for d := coarse - 5; d <= coarse+5; d += 0.5 {
		if rms := rmsAt(d); rms < fit.rms {
			fit.offset, fit.rms = d, rms
		}
	}
	return fit
}

// m1Oracles are the pinned NOAA predictions (testdata/noaa, see SOURCE.md)
// that the M1 argument is measured against: every station, year and month
// the package has an oracle for.
var m1Oracles = []struct {
	station, file string
}{
	{"8469198", "hilo-2026.json"},
	{"8469198", "6min-2026-01.json"},
	{"8469198", "6min-2026-06.json"},
	{"8469198", "hilo-2031.json"},
	{"8469198", "hilo-2037-12-to-2038-01.json"},
	{"9455920", "hilo-9455920-2026-06.json"},
	{"9455920", "hilo-9455920-2026-12.json"},
	{"9455920", "hilo-9455920-2031-03.json"},
	{"9414290", "hilo-9414290-2026-06.json"},
	{"8729840", "hilo-8729840-2026-06.json"},
}

// NOAA's M1 argument is the library's: for every oracle, the offset of the
// M1 argument that best fits NOAA's heights is within 3° of zero. With
// u = Q − P − ν, which gives Schureman's argument itself at mid-year, every
// oracle put NOAA's M1 between 19.5° and 22° ahead, half a year of the lunar
// perigee's motion; uM1 reproduces NOAA's convention instead (see its
// comment). The 6-minute series are fitted on every tenth row, which is
// still more than 700 rows each.
func TestM1MatchesNOAA(t *testing.T) {
	for _, o := range m1Oracles {
		rows := loadNOAAPredictions(t, o.file)
		if strings.HasPrefix(o.file, "6min-") {
			var tenth []noaaPrediction
			for i := 0; i < len(rows); i += 10 {
				tenth = append(tenth, rows[i])
			}
			rows = tenth
		}
		fit := m1BestOffset(t, testStation(t, o.station), rows)
		t.Logf("%s %s: best-fit M1 argument offset %+.1f° (RMS %.2f mm, %.2f mm at the best fit)",
			o.station, o.file, fit.offset, fit.rms0*1000, fit.rms*1000)
		if math.Abs(fit.offset) > 3 {
			t.Errorf("%s %s: NOAA's M1 argument is %+.1f° from the library's, want within 3°", o.station, o.file, fit.offset)
		}
	}
}
