// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// noaaPrediction is one row of a pinned NOAA datagetter predictions file
// (testdata/noaa, see SOURCE.md). With time_zone=gmt, T is UTC.
type noaaPrediction struct {
	T    time.Time
	V    float64 // meters above MLLW
	Type string  // "H" or "L" for hilo files, "" for 6-minute files
}

func loadNOAAPredictions(t *testing.T, name string) []noaaPrediction {
	t.Helper()
	b, err := os.ReadFile("testdata/noaa/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Predictions []struct {
			T    string `json:"t"`
			V    string `json:"v"`
			Type string `json:"type"`
		} `json:"predictions"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(raw.Predictions) == 0 {
		t.Fatalf("%s: no predictions", name)
	}
	out := make([]noaaPrediction, len(raw.Predictions))
	for i, p := range raw.Predictions {
		tm, err := time.ParseInLocation("2006-01-02 15:04", p.T, time.UTC)
		if err != nil {
			t.Fatalf("%s row %d: %v", name, i, err)
		}
		v, err := strconv.ParseFloat(p.V, 64)
		if err != nil {
			t.Fatalf("%s row %d: %v", name, i, err)
		}
		out[i] = noaaPrediction{T: tm, V: v, Type: p.Type}
	}
	return out
}

// compareNOAA returns the RMS and maximum absolute error of s.Height in MLLW
// against the NOAA rows, and the time of the maximum error.
func compareNOAA(t *testing.T, s *Station, rows []noaaPrediction) (rms, maxErr float64, at time.Time) {
	t.Helper()
	var sum float64
	for _, r := range rows {
		h, err := s.Height(r.T, "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		e := h - r.V
		sum += e * e
		if math.Abs(e) > maxErr {
			maxErr, at = math.Abs(e), r.T
		}
	}
	return math.Sqrt(sum / float64(len(rows))), maxErr, at
}

func TestHeightMatchesNOAA6Min(t *testing.T) {
	for _, name := range []string{"6min-2026-01.json", "6min-2026-06.json"} {
		checkHeights6Min(t, Stamford(), loadNOAAPredictions(t, name), name)
	}
}

// checkHeights6Min checks s.Height against NOAA 6-minute rows: RMS error
// <= 0.03 m and maximum <= 0.06 m (spec accuracy).
func checkHeights6Min(t *testing.T, s *Station, rows []noaaPrediction, name string) {
	t.Helper()
	rms, maxErr, at := compareNOAA(t, s, rows)
	t.Logf("%s: %d rows, RMS %.4f m, max %.4f m at %s", name, len(rows), rms, maxErr, at.Format(time.RFC3339))
	if rms > 0.03 {
		t.Errorf("%s: RMS %.4f m > 0.03 m", name, rms)
	}
	if maxErr > 0.06 {
		t.Errorf("%s: max |err| %.4f m > 0.06 m at %s", name, maxErr, at.Format(time.RFC3339))
	}
}

// testHiLoHeights checks Height at each NOAA high/low time against NOAA's
// height there. Hilo times are rounded to the minute; near an extreme the
// curve is flat, so that rounding costs well under a millimeter.
func testHiLoHeights(t *testing.T, name string) {
	rows := loadNOAAPredictions(t, name)
	rms, maxErr, at := compareNOAA(t, Stamford(), rows)
	t.Logf("%s: %d extremes, RMS %.4f m, max %.4f m at %s", name, len(rows), rms, maxErr, at.Format(time.RFC3339))
	if maxErr > 0.03 {
		t.Errorf("%s: max |err| %.4f m > 0.03 m at %s", name, maxErr, at.Format(time.RFC3339))
	}
}

func TestHeightAtHiLo2026(t *testing.T) { testHiLoHeights(t, "hilo-2026.json") }

// 2031 is about a quarter of the 18.6-year nodal cycle from 2026, far enough
// that it fails if node factors f and u are wrong or applied with the wrong
// sign.
func TestHeightFarYear2031(t *testing.T) { testHiLoHeights(t, "hilo-2031.json") }

func TestHeightFiniteFarDates(t *testing.T) {
	s := Stamford()
	lo := -1.0
	hi := s.Datums["MHHW"] - s.Datums["MLLW"] + 1
	for _, day := range []time.Time{
		time.Date(1950, 6, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2099, 6, 1, 0, 0, 0, 0, time.UTC),
	} {
		for m := 0; m < 24*60; m += 6 {
			tm := day.Add(time.Duration(m) * time.Minute)
			h, err := s.Height(tm, "MLLW")
			if err != nil {
				t.Fatal(err)
			}
			if math.IsNaN(h) || math.IsInf(h, 0) || h < lo || h > hi {
				t.Fatalf("Height(%s) = %v, want finite in [%v, %v]", tm.Format(time.RFC3339), h, lo, hi)
			}
		}
	}
}

func TestHeightDatumConversion(t *testing.T) {
	s := Stamford()
	mhwAboveMLLW := s.Datums["MHW"] - s.Datums["MLLW"]
	for _, tm := range []time.Time{
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 7, 4, 13, 37, 0, 0, time.UTC),
		time.Date(2031, 12, 31, 23, 59, 0, 0, time.UTC),
	} {
		mllw, err := s.Height(tm, "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		mhw, err := s.Height(tm, "MHW")
		if err != nil {
			t.Fatal(err)
		}
		if d := mhw - (mllw - mhwAboveMLLW); math.Abs(d) > 1e-9 {
			t.Errorf("%s: Height(MHW) = %v, want Height(MLLW) - (MHW-MLLW) = %v", tm, mhw, mllw-mhwAboveMLLW)
		}
	}
}

func TestHeightNonUTCInput(t *testing.T) {
	s := Stamford()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tz database:", err)
	}
	for _, u := range []time.Time{
		time.Date(2026, 3, 8, 7, 30, 0, 0, time.UTC),
		// 2026-12-31 20:00 EST is 2027-01-01 01:00 UTC: 2027's constants.
		time.Date(2026, 12, 31, 20, 0, 0, 0, ny),
	} {
		a, err := s.Height(u.UTC(), "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		b, err := s.Height(u.In(ny), "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		if a != b {
			t.Errorf("%s: Height depends on location: %v vs %v", u, a, b)
		}
	}
	// The New York clock still reads 2026, but the instant is in 2027.
	inNY := time.Date(2026, 12, 31, 20, 0, 0, 0, ny)
	got, _ := s.Height(inNY, "MLLW")
	want, _, _ := s.harmonic(yearConstants(2027), inNY.UTC())
	off, _ := s.DatumOffset("MLLW")
	if got != want-off {
		t.Errorf("Height at 2026-12-31 20:00 EST = %v, want 2027 constants' %v", got, want-off)
	}
	old, _, _ := s.harmonic(yearConstants(2026), inNY.UTC())
	if got == old-off {
		t.Error("Height used 2026's constants for an instant in 2027")
	}
}

func TestHeightErrors(t *testing.T) {
	tm := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := Stamford()
	if _, err := s.Height(tm, "NAVD"); err == nil || !strings.Contains(err.Error(), `"NAVD"`) {
		t.Errorf("unknown datum: err = %v, want one naming \"NAVD\"", err)
	}
	s.Constituents = append(s.Constituents, Constituent{Name: "XYZ9", Amplitude: 0.1, Speed: 12.3})
	if _, err := s.Height(tm, "MLLW"); err == nil || !strings.Contains(err.Error(), `"XYZ9"`) {
		t.Errorf("unknown constituent: err = %v, want one naming \"XYZ9\"", err)
	}
}

// Every NOAA constituent at Stamford is in the nodal table, and the speed
// implied by its Doodson numbers matches NOAA's published speed. This catches
// a wrong row in the table even where the amplitude is too small to show in
// the NOAA comparison.
func TestNodalTableSpeeds(t *testing.T) { checkTableSpeeds(t, Stamford()) }

// checkTableSpeeds checks every constituent of s against the nodal table's
// speed. NOAA publishes speeds at float32 precision (M6 is 86.95232, not
// 3×M2 = 86.9523127) printed to at most 7 decimals, so it allows two float32
// ulps or 1e-7 °/h, whichever is larger.
func checkTableSpeeds(t *testing.T, s *Station) {
	t.Helper()
	for _, c := range s.Constituents {
		n, ok := nodalTable[c.Name]
		if !ok {
			t.Errorf("%s: not in nodal table", c.Name)
			continue
		}
		f := float32(c.Speed)
		tol := math.Max(2*float64(math.Nextafter32(f, math.MaxFloat32)-f), 1e-7)
		if got := n.speed(); math.Abs(got-c.Speed) > tol {
			t.Errorf("%s: Doodson speed %.7f, NOAA %.7f", c.Name, got, c.Speed)
		}
	}
}

// Concurrent first use of a year must be safe and yield one shared table
// (run with -race).
func TestYearConstantsConcurrent(t *testing.T) {
	const year = 2061
	var wg sync.WaitGroup
	got := make([]*yearTable, 16)
	for i := range got {
		wg.Add(1)
		go func() { defer wg.Done(); got[i] = yearConstants(year) }()
	}
	wg.Wait()
	for _, g := range got {
		if g != got[0] {
			t.Fatal("yearConstants returned different tables for one year")
		}
	}
}

// At an extreme's own time, and a millisecond either side, Prev and Next must
// straddle t and Rising must follow the sign of the rate.
func TestStateAtExtremeTimes(t *testing.T) {
	s := Stamford()
	from := time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)
	evs, err := s.Extremes(from, from.Add(36*time.Hour), "MLLW")
	if err != nil || len(evs) < 5 {
		t.Fatalf("%d extremes, err %v", len(evs), err)
	}
	for _, e := range evs[1 : len(evs)-1] {
		for _, d := range []time.Duration{-time.Millisecond, 0, time.Millisecond} {
			tm := e.Time.Add(d)
			st, err := s.State(tm, "MLLW")
			if err != nil {
				t.Fatal(err)
			}
			if st.Prev.Time.After(tm) || !st.Next.Time.After(tm) {
				t.Errorf("%s (extreme %s %+v): Prev %v, Next %v do not straddle", tm.Format(time.RFC3339Nano), e.Kind, d, st.Prev.Time, st.Next.Time)
			}
			if st.Rising != (st.RateMPerHour > 0) {
				t.Errorf("%s: Rising = %v, rate = %v", tm.Format(time.RFC3339Nano), st.Rising, st.RateMPerHour)
			}
			if st.Prev.Kind == st.Next.Kind {
				t.Errorf("%s: Prev and Next are both %v", tm.Format(time.RFC3339Nano), st.Prev.Kind)
			}
			switch {
			case d < 0 && st.Next.Kind != e.Kind, d > 0 && st.Prev.Kind != e.Kind:
				t.Errorf("%s: %+v around a %v: Prev %v, Next %v", tm.Format(time.RFC3339Nano), d, e.Kind, st.Prev.Kind, st.Next.Kind)
			case d == 0 && !st.Prev.Time.Equal(e.Time):
				t.Errorf("at the %v itself, Prev = %v, want that extreme", e.Kind, st.Prev.Time)
			}
		}
	}
}

// The empty datum name means MLLW, the default datum.
func TestEmptyDatumIsMLLW(t *testing.T) {
	s := Stamford()
	tm := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
	offE, errE := s.DatumOffset("")
	offM, errM := s.DatumOffset(MLLW)
	if errE != nil || errM != nil || offE != offM {
		t.Errorf("DatumOffset: %q gives %v, %v; MLLW gives %v, %v", "", offE, errE, offM, errM)
	}
	hE, errE := s.Height(tm, "")
	hM, _ := s.Height(tm, MLLW)
	if errE != nil || hE != hM {
		t.Errorf("Height: %q gives %v, %v; MLLW gives %v", "", hE, errE, hM)
	}
	sE, errE := s.State(tm, "")
	sM, _ := s.State(tm, MLLW)
	if errE != nil || sE != sM {
		t.Errorf("State: %q gives %+v, %v; MLLW gives %+v", "", sE, errE, sM)
	}
	eE, errE := s.Extremes(tm, tm.Add(24*time.Hour), "")
	eM, _ := s.Extremes(tm, tm.Add(24*time.Hour), MLLW)
	if errE != nil || len(eE) != len(eM) || len(eE) == 0 || eE[0] != eM[0] {
		t.Errorf("Extremes: %q gives %v, %v; MLLW gives %v", "", eE, errE, eM)
	}
}

// Predictions cover the years the astronomical arguments are evaluated for, -3000 to 6999. An
// instant outside them is an error that names it, not a number from arguments held at the limit.
func TestPredictionYearRange(t *testing.T) {
	s := Stamford()
	for _, at := range []time.Time{
		time.Date(-3001, 12, 31, 23, 59, 59, 0, time.UTC),
		time.Date(7000, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(9000, 6, 1, 12, 0, 0, 0, time.UTC),
		time.Date(20000, 6, 1, 12, 0, 0, 0, time.UTC),
	} {
		want := at.Format(time.RFC3339)
		if h, err := s.Height(at, ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Height(%s) = %v, %v; want an error naming the instant", want, h, err)
		}
		if st, err := s.State(at, ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("State(%s) = %+v, %v; want an error naming the instant", want, st, err)
		}
		if evs, err := s.Extremes(at, at.Add(24*time.Hour), ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Extremes from %s = %d events, %v; want an error naming the instant", want, len(evs), err)
		}
		if evs, err := s.Extremes(at.Add(-24*time.Hour), at.Add(time.Second), ""); err == nil {
			t.Errorf("Extremes to %s = %d events; want an error", at.Add(time.Second).Format(time.RFC3339), len(evs))
		}
	}
	// The first and the last instants covered, and a day at each end.
	first := time.Date(-3000, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(7000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{first, time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), end.Add(-time.Nanosecond)} {
		if _, err := s.Height(at, ""); err != nil {
			t.Errorf("Height(%s): %v", at.Format(time.RFC3339), err)
		}
		if st, err := s.State(at, ""); err != nil || st.Prev.Time.After(at) || !st.Next.Time.After(at) {
			t.Errorf("State(%s) = %+v, %v", at.Format(time.RFC3339), st, err)
		}
	}
	for _, from := range []time.Time{first, end.Add(-24 * time.Hour)} {
		if evs, err := s.Extremes(from, from.Add(24*time.Hour), ""); err != nil || len(evs) < 3 {
			t.Errorf("Extremes for the day from %s = %d events, %v", from.Format(time.RFC3339), len(evs), err)
		}
	}
}

// Extremes scans every ten minutes of its range, so a range of centuries, which is a mistake
// more often than a request, is an error instead of minutes of work.
func TestExtremesSpanLimit(t *testing.T) {
	s := Stamford()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, to := range []time.Time{from.AddDate(101, 0, 0), time.Date(6999, 1, 1, 0, 0, 0, 0, time.UTC)} {
		if evs, err := s.Extremes(from, to, ""); err == nil || !strings.Contains(err.Error(), "100 years") {
			t.Errorf("Extremes over %s to %s = %d events, %v; want an error giving the 100-year limit",
				from.Format(time.RFC3339), to.Format(time.RFC3339), len(evs), err)
		}
	}
	if evs, err := s.Extremes(from, from.AddDate(1, 0, 0), ""); err != nil || len(evs) < 1400 {
		t.Errorf("Extremes over a year = %d events, %v", len(evs), err)
	}
}
