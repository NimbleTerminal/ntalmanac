// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"math"
	"testing"
	"time"
)

// noaaWindow returns the NOAA hilo rows with from <= T < to.
func noaaWindow(rows []noaaPrediction, from, to time.Time) []noaaPrediction {
	var out []noaaPrediction
	for _, r := range rows {
		if !r.T.Before(from) && r.T.Before(to) {
			out = append(out, r)
		}
	}
	return out
}

// compareExtremes checks got against NOAA hilo rows: same count, and for each
// pair the same kind, |Δt| <= 6 min and |Δh| <= 0.03 m (spec accuracy).
func compareExtremes(t *testing.T, label string, got []Event, want []noaaPrediction) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %d extremes, NOAA has %d", label, len(got), len(want))
		n := min(len(got), len(want))
		for i := 0; i < n; i++ {
			if got[i].Time.Sub(want[i].T).Abs() > 30*time.Minute {
				t.Logf("%s: first mismatch at index %d: got %s, NOAA %s", label, i, got[i].Time.Format(time.RFC3339), want[i].T.Format(time.RFC3339))
				break
			}
		}
		return
	}
	var maxDt time.Duration
	var maxDh float64
	for i, w := range want {
		g := got[i]
		wantKind := High
		if w.Type == "L" {
			wantKind = Low
		}
		if g.Kind != wantKind {
			t.Errorf("%s: event %d at %s: kind %v, NOAA %v", label, i, w.T.Format(time.RFC3339), g.Kind, wantKind)
		}
		if g.Time.Location() != time.UTC {
			t.Errorf("%s: event %d time is not UTC: %v", label, i, g.Time.Location())
		}
		dt := g.Time.Sub(w.T).Abs()
		dh := math.Abs(g.Height - w.V)
		maxDt, maxDh = max(maxDt, dt), max(maxDh, dh)
		if dt > 6*time.Minute {
			t.Errorf("%s: event %d: time %s vs NOAA %s (Δt %v > 6m)", label, i, g.Time.Format(time.RFC3339), w.T.Format(time.RFC3339), dt)
		}
		if dh > 0.03 {
			t.Errorf("%s: event %d at %s: height %.3f vs NOAA %.3f (Δh %.3f > 0.03)", label, i, w.T.Format(time.RFC3339), g.Height, w.V, dh)
		}
	}
	t.Logf("%s: %d extremes, max |Δt| %v, max |Δh| %.4f m", label, len(want), maxDt, maxDh)
}

func testExtremesYear(t *testing.T, year int, name string) {
	rows := loadNOAAPredictions(t, name)
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(year+1, 1, 1, 0, 0, 0, 0, time.UTC)
	got, err := Stamford().Extremes(from, to, "MLLW")
	if err != nil {
		t.Fatal(err)
	}
	compareExtremes(t, name, got, noaaWindow(rows, from, to))
}

func TestExtremesMatchNOAA2026(t *testing.T) { testExtremesYear(t, 2026, "hilo-2026.json") }
func TestExtremesMatchNOAA2031(t *testing.T) { testExtremesYear(t, 2031, "hilo-2031.json") }

// NOAA's per-year constants make Height step at 00:00 UTC on January 1
// (3.3 mm into 2027, -13.8 mm into 2038). That step must not appear as an
// extreme; each side of the boundary uses its own year's curve. 2037/2038 is
// the hard case: a high water falls three minutes before the boundary.
func TestExtremesAcrossNewYear(t *testing.T) {
	cases := []struct {
		files    []string
		from, to time.Time
		minWant  int
	}{
		{[]string{"hilo-2026.json", "hilo-2027-01.json"},
			time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC), 8},
		{[]string{"hilo-2037-12-to-2038-01.json"},
			time.Date(2037, 12, 30, 0, 0, 0, 0, time.UTC), time.Date(2038, 1, 3, 0, 0, 0, 0, time.UTC), 10},
	}
	for _, c := range cases {
		var rows []noaaPrediction
		for _, f := range c.files {
			rows = append(rows, loadNOAAPredictions(t, f)...)
		}
		got, err := Stamford().Extremes(c.from, c.to, "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		want := noaaWindow(rows, c.from, c.to)
		if len(want) < c.minWant {
			t.Fatalf("%s: oracle window has only %d events", c.files, len(want))
		}
		compareExtremes(t, c.from.Format("2006-01-02")+".."+c.to.Format("2006-01-02"), got, want)
	}

	// A narrow range straddling 2027-01-01 00:00Z, in which NOAA has no
	// event, must be empty too.
	got, err := Stamford().Extremes(time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC), "MLLW")
	if err != nil || len(got) != 0 {
		t.Errorf("range straddling 2027-01-01 00:00Z: got %v, %v; want no events", got, err)
	}
}

func TestExtremesRangeEdges(t *testing.T) {
	s := Stamford()
	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	evs, err := s.Extremes(day, day.Add(48*time.Hour), "MLLW")
	if err != nil || len(evs) < 6 {
		t.Fatalf("Extremes over two days: %d events, err %v", len(evs), err)
	}
	for i := 1; i < len(evs); i++ {
		if !evs[i].Time.After(evs[i-1].Time) || evs[i].Kind == evs[i-1].Kind {
			t.Fatalf("events %d, %d not strictly increasing and alternating: %v, %v", i-1, i, evs[i-1], evs[i])
		}
	}
	prev, e, next := evs[2], evs[3], evs[4]

	// from == event time: included.
	got, err := s.Extremes(e.Time, next.Time.Add(-time.Minute), "MLLW")
	if err != nil || len(got) != 1 || !got[0].Time.Equal(e.Time) {
		t.Errorf("from == event: got %v, %v; want exactly %v", got, err, e)
	}
	// to == event time: excluded.
	got, err = s.Extremes(prev.Time.Add(time.Minute), e.Time, "MLLW")
	if err != nil || len(got) != 0 {
		t.Errorf("to == event: got %v, %v; want none", got, err)
	}
	got, err = s.Extremes(prev.Time, e.Time, "MLLW")
	if err != nil || len(got) != 1 || !got[0].Time.Equal(prev.Time) {
		t.Errorf("[prev, e): got %v, %v; want exactly %v", got, err, prev)
	}
	// A 3-hour window with no extreme: empty, no error.
	got, err = s.Extremes(e.Time.Add(time.Hour), e.Time.Add(4*time.Hour), "MLLW")
	if err != nil || len(got) != 0 {
		t.Errorf("3 h window between events: got %v, %v; want none", got, err)
	}
	// from == to: empty. from > to: error.
	got, err = s.Extremes(e.Time, e.Time, "MLLW")
	if err != nil || len(got) != 0 {
		t.Errorf("from == to: got %v, %v; want none", got, err)
	}
	if _, err := s.Extremes(day.Add(time.Hour), day, "MLLW"); err == nil {
		t.Error("from > to: want an error")
	}
	if _, err := s.Extremes(day, day.Add(time.Hour), "NAVD"); err == nil {
		t.Error("unknown datum: want an error")
	}
	// Non-UTC input gives the same events, in UTC.
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tz database:", err)
	}
	got, err = s.Extremes(day.In(ny), day.Add(48*time.Hour).In(ny), "MLLW")
	if err != nil || len(got) != len(evs) || !got[0].Time.Equal(evs[0].Time) || got[0].Time.Location() != time.UTC {
		t.Errorf("non-UTC range: %d events (want %d), err %v", len(got), len(evs), err)
	}
}

func TestExtremesDatum(t *testing.T) {
	s := Stamford()
	from := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	a, err := s.Extremes(from, from.Add(24*time.Hour), "MLLW")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Extremes(from, from.Add(24*time.Hour), "MHW")
	if err != nil || len(a) != len(b) {
		t.Fatalf("MHW: %d events, err %v; MLLW has %d", len(b), err, len(a))
	}
	off := s.Datums["MHW"] - s.Datums["MLLW"]
	for i := range a {
		if !a[i].Time.Equal(b[i].Time) || math.Abs(a[i].Height-off-b[i].Height) > 1e-9 {
			t.Errorf("event %d: MLLW %v, MHW %v, offset %v", i, a[i], b[i], off)
		}
	}
}

func TestEventKindString(t *testing.T) {
	var zero EventKind
	if zero != Unknown || Unknown.String() != "unknown" || High.String() != "high" || Low.String() != "low" {
		t.Errorf("String: zero %q, Unknown %q, High %q, Low %q", zero, Unknown, High, Low)
	}
	if High == Unknown || Low == Unknown || High == Low {
		t.Errorf("kinds collide: Unknown %d, High %d, Low %d", Unknown, High, Low)
	}
	if got := EventKind(9).String(); got != "EventKind(9)" {
		t.Errorf("EventKind(9).String() = %q", got)
	}
	// A zero Event is not a high water.
	if (Event{}).Kind == High {
		t.Error("zero Event has Kind High")
	}
}

// 2026-06-12 15:27 EDT, the photo moment: it falls on a low water, so the
// rate is near zero and Next is the low half a minute later.
func TestStatePhotoMoment(t *testing.T) {
	s := Stamford()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tz database:", err)
	}
	tm := time.Date(2026, 6, 12, 15, 27, 0, 0, ny)
	st, err := s.State(tm, "MLLW")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", st)
	if !st.Time.Equal(tm) || st.Time.Location() != time.UTC {
		t.Errorf("State.Time = %v, want %v in UTC", st.Time, tm)
	}
	// NOAA 6-minute values at 15:24 and 15:30 EDT (19:24 and 19:30 UTC).
	var noaa []float64
	for _, r := range loadNOAAPredictions(t, "6min-2026-06.json") {
		if r.T.Equal(time.Date(2026, 6, 12, 19, 24, 0, 0, time.UTC)) || r.T.Equal(time.Date(2026, 6, 12, 19, 30, 0, 0, time.UTC)) {
			noaa = append(noaa, r.V)
		}
	}
	if len(noaa) != 2 {
		t.Fatalf("found %d NOAA rows around 15:27 EDT, want 2", len(noaa))
	}
	if want := (noaa[0] + noaa[1]) / 2; math.Abs(st.Height-want) > 0.03 {
		t.Errorf("Height %.3f, NOAA mid %.3f (rows %v)", st.Height, want, noaa)
	}
	if !st.Prev.Time.Before(st.Time) && !st.Prev.Time.Equal(st.Time) || !st.Next.Time.After(st.Time) {
		t.Errorf("Prev %v / Next %v do not straddle %v", st.Prev.Time, st.Next.Time, st.Time)
	}
	if st.Prev.Kind == st.Next.Kind {
		t.Errorf("Prev and Next are both %v", st.Prev.Kind)
	}
	if st.Rising != (st.RateMPerHour > 0) {
		t.Errorf("Rising = %v but rate = %v", st.Rising, st.RateMPerHour)
	}
	if st.Rising != (st.Next.Kind == High) {
		t.Errorf("Rising = %v but Next is a %v", st.Rising, st.Next.Kind)
	}
}

// The rate is the analytic derivative of Height; check it against a
// central difference, and Prev/Next/Rising for consistency over a day.
func TestStateRateAndNeighbors(t *testing.T) {
	s := Stamford()
	start := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	for m := 0; m < 24*60; m += 37 {
		tm := start.Add(time.Duration(m) * time.Minute)
		st, err := s.State(tm, "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		h, _ := s.Height(tm, "MLLW")
		if st.Height != h {
			t.Errorf("%s: State.Height %v != Height %v", tm, st.Height, h)
		}
		lo, _ := s.Height(tm.Add(-time.Minute), "MLLW")
		hi, _ := s.Height(tm.Add(time.Minute), "MLLW")
		if fd := (hi - lo) / (2.0 / 60); math.Abs(fd-st.RateMPerHour) > 1e-4 {
			t.Errorf("%s: rate %.6f m/h, central difference %.6f", tm, st.RateMPerHour, fd)
		}
		if st.Prev.Time.After(tm) || !st.Next.Time.After(tm) || st.Prev.Kind == st.Next.Kind {
			t.Errorf("%s: Prev %v, Next %v", tm, st.Prev, st.Next)
		}
		if st.Rising != (st.Next.Kind == High) {
			t.Errorf("%s: Rising = %v, Next %v", tm, st.Rising, st.Next.Kind)
		}
		if st.Rising && (st.Prev.Height > st.Height || st.Next.Height < st.Height) ||
			!st.Rising && (st.Prev.Height < st.Height || st.Next.Height > st.Height) {
			t.Errorf("%s: height %.3f not between Prev %.3f and Next %.3f", tm, st.Height, st.Prev.Height, st.Next.Height)
		}
	}
}

func TestStateAcrossNewYear(t *testing.T) {
	s := Stamford()
	tm := time.Date(2026, 12, 31, 23, 50, 0, 0, time.UTC)
	st, err := s.State(tm, "MLLW")
	if err != nil {
		t.Fatal(err)
	}
	// NOAA: high 2026-12-31 22:42 (1.939), low 2027-01-01 04:52 (0.127).
	if d := st.Prev.Time.Sub(time.Date(2026, 12, 31, 22, 42, 0, 0, time.UTC)).Abs(); d > 6*time.Minute || st.Prev.Kind != High {
		t.Errorf("Prev = %v, want the 22:42 high", st.Prev)
	}
	if d := st.Next.Time.Sub(time.Date(2027, 1, 1, 4, 52, 0, 0, time.UTC)).Abs(); d > 6*time.Minute || st.Next.Kind != Low {
		t.Errorf("Next = %v, want the 04:52 low", st.Next)
	}
	if st.Rising {
		t.Error("falling after a high: Rising = true")
	}
}

func TestStateErrors(t *testing.T) {
	tm := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := Stamford().State(tm, "NAVD"); err == nil {
		t.Error("unknown datum: want an error")
	}
	s := Stamford()
	s.Constituents = append(s.Constituents, Constituent{Name: "XYZ9", Amplitude: 0.1, Speed: 12.3})
	if _, err := s.State(tm, "MLLW"); err == nil {
		t.Error("unknown constituent: want an error")
	}
	if _, err := s.Extremes(tm, tm.Add(24*time.Hour), "MLLW"); err == nil {
		t.Error("Extremes with unknown constituent: want an error")
	}
}

// doubleLowStation is M2 plus an M4 whose effective amplitude is 0.2501 of
// M2's, in phase. The curve is cos(θ) + 0.2501·cos(2θ) with θ the M2 angle;
// its derivative is -sin(θ)·(1 + 1.0004·cos(θ)), so near θ = π a high water
// is flanked by two lows only about 3.4 minutes either side (a double low
// with three extremes inside one ten-minute sample step).
func doubleLowStation() *Station {
	f2 := yearConstants(2026).args["M2"].f
	m2 := nodalTable["M2"].speed()
	return &Station{
		ID:     "synthetic",
		Datums: map[string]float64{"MSL": 0, "MLLW": 0},
		Constituents: []Constituent{
			{Name: "M2", Amplitude: 1, Speed: m2},
			{Name: "M4", Amplitude: 0.2501 / f2, Speed: 2 * m2},
		},
	}
}

func TestExtremesCloseTogether(t *testing.T) {
	s := doubleLowStation()
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(3 * 24 * time.Hour)
	got, err := s.Extremes(from, to, "MLLW")
	if err != nil {
		t.Fatal(err)
	}

	// Independent oracle: sign changes of the rate sampled every 5 seconds.
	yt := yearConstants(2026)
	var want []time.Time
	prevT := from
	_, prev, _ := s.harmonic(yt, prevT)
	for tm := from.Add(5 * time.Second); tm.Before(to); tm = tm.Add(5 * time.Second) {
		_, r, _ := s.harmonic(yt, tm)
		if (prev > 0 && r <= 0) || (prev < 0 && r >= 0) {
			want = append(want, tm)
		}
		prev = r
	}
	if len(got) != len(want) {
		t.Fatalf("%d extremes, brute force finds %d", len(got), len(want))
	}
	minGap := 24 * time.Hour
	for i := range got {
		if d := got[i].Time.Sub(want[i]).Abs(); d > 5*time.Second {
			t.Errorf("event %d at %s, brute force %s", i, got[i].Time.Format(time.RFC3339), want[i].Format(time.RFC3339))
		}
		if i > 0 {
			minGap = min(minGap, got[i].Time.Sub(got[i-1].Time))
			if got[i].Kind == got[i-1].Kind {
				t.Errorf("events %d and %d are both %v", i-1, i, got[i].Kind)
			}
		}
	}
	if minGap > 8*time.Minute || minGap < 2*time.Minute {
		t.Errorf("closest extremes %v apart; the fixture should give ~3.4 min", minGap)
	}
	t.Logf("%d extremes over 3 days, closest pair %v apart", len(got), minGap)

	// And through State: it must straddle the close triple correctly.
	mid := got[len(got)/2]
	st, err := s.State(mid.Time.Add(time.Second), "MLLW")
	if err != nil || !st.Prev.Time.Equal(mid.Time) {
		t.Errorf("State just after %v: Prev %v, err %v", mid, st.Prev, err)
	}
}

// A turning point within a couple of minutes of 00:00 UTC on January 1 is
// placed on opposite sides of the boundary by the two years' constants, so a
// naive scan sees it in both years (1922: two lows 72 s apart) or in neither
// (182: the high vanishes). Exactly one must be reported, whatever the range.
func TestExtremesTurningPointAtNewYear(t *testing.T) {
	s := Stamford()
	for _, year := range []int{1922, 182} {
		b := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		evs, err := s.Extremes(b.Add(-12*time.Hour), b.Add(12*time.Hour), "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		if len(evs) != 3 {
			t.Errorf("%d: %d extremes in 24 h, want 3: %v", year, len(evs), evs)
		}
		near := 0
		for i, ev := range evs {
			if i > 0 && (ev.Kind == evs[i-1].Kind || ev.Time.Sub(evs[i-1].Time) < 4*time.Hour) {
				t.Errorf("%d: extremes %d,%d not alternating about six hours apart: %v, %v", year, i-1, i, evs[i-1], ev)
			}
			if ev.Time.Sub(b).Abs() <= 10*time.Minute {
				near++
			}
		}
		if near != 1 {
			t.Errorf("%d: %d extremes within 10 min of the boundary, want 1: %v", year, near, evs)
		}

		// The same events come back from any range, however it cuts the boundary.
		var all []Event
		for _, cut := range []time.Duration{-5 * time.Minute, -30 * time.Second, 0, 10 * time.Second, time.Minute, 10 * time.Minute, 15 * time.Minute} {
			lo, err := s.Extremes(b.Add(-12*time.Hour), b.Add(cut), "MLLW")
			if err != nil {
				t.Fatal(err)
			}
			hi, err := s.Extremes(b.Add(cut), b.Add(12*time.Hour), "MLLW")
			if err != nil {
				t.Fatal(err)
			}
			all = append(append(all[:0], lo...), hi...)
			if len(all) != len(evs) {
				t.Errorf("%d: split at %v gives %v, want %v", year, cut, all, evs)
				continue
			}
			for i := range all {
				if all[i] != evs[i] {
					t.Errorf("%d: split at %v: event %d = %v, want %v", year, cut, i, all[i], evs[i])
				}
			}
		}

		st, err := s.State(b, "MLLW")
		if err != nil {
			t.Fatal(err)
		}
		if st.Prev.Kind == st.Next.Kind || st.Next.Time.Sub(st.Prev.Time) < 4*time.Hour {
			t.Errorf("%d: State at the boundary has Prev %v, Next %v", year, st.Prev, st.Next)
		}
	}
}
