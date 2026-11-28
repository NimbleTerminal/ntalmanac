// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func utc(y int, m time.Month, d, h, min, s int) time.Time {
	return time.Date(y, m, d, h, min, s, 0, time.UTC)
}

// Meeus, Astronomical Algorithms, example 27.a: the June solstice of 1962 is at
// JDE 2437837.39245 by this method.
func TestSeasonsMeeusExample(t *testing.T) {
	if got, want := seasonJDE(1962, 1), 2437837.39245; math.Abs(got-want) > 0.000005 {
		t.Errorf("June solstice 1962: JDE %.5f, want %.5f", got, want)
	}
}

// The seasons come from Meeus's dedicated series, not from the library's Sun, so the two are
// independent: at each instant the Sun's apparent longitude must be a multiple of 90°.
func TestSeasonsAgreeWithSun(t *testing.T) {
	worst := 0.0
	for year := 1990; year <= 2060; year++ {
		s, err := Seasons(year)
		if err != nil {
			t.Fatal(err)
		}
		for k, x := range s {
			if x.Kind != SeasonKind(k+1) || x.Time.Year() != year || x.Time.Location() != time.UTC {
				t.Fatalf("%d: season %d is %v at %v", year, k, x.Kind, x.Time)
			}
			if k > 0 && !x.Time.After(s[k-1].Time) {
				t.Fatalf("%d: %v is not after %v", year, x.Kind, s[k-1].Kind)
			}
			e := math.Abs(norm360(SunEcliptic(x.Time).Longitude-float64(k)*90+180) - 180)
			worst = math.Max(worst, e)
			// The Sun moves 0.041° an hour, so 0.012° is about a quarter of an hour: the
			// low-precision Sun's error, not the season's.
			if e > 0.012 {
				t.Errorf("%v %d at %s: Sun's longitude is %.4f° from %d°", x.Kind, year, x.Time.Format(time.RFC3339), e, k*90)
			}
		}
	}
	t.Logf("Sun's longitude at 284 seasons, 1990-2060: at most %.4f° from the multiple of 90°", worst)
}

func TestSeasons2026(t *testing.T) {
	s, err := Seasons(2026)
	if err != nil {
		t.Fatal(err)
	}
	// Not an oracle: these pin today's output so a change to the series is noticed.
	want := []string{"2026-03-20T14:45:36Z", "2026-06-21T08:24:56Z", "2026-09-23T00:05:31Z", "2026-12-21T20:50:13Z"}
	for k, x := range s {
		if got := x.Time.Format(time.RFC3339); got != want[k] {
			t.Errorf("%v 2026: %s, want %s", x.Kind, got, want[k])
		}
	}
}

func TestSeasonsRangeAndNames(t *testing.T) {
	for _, y := range []int{999, 3001, -5} {
		if _, err := Seasons(y); err == nil || !strings.Contains(err.Error(), fmt.Sprint(y)) {
			t.Errorf("Seasons(%d): error %v, want one naming the year", y, err)
		}
	}
	for y := 1000; y <= 3000; y++ {
		events, err := Seasons(y)
		if err != nil {
			t.Fatal(err)
		}
		for i, month := range [...]time.Month{time.March, time.June, time.September, time.December} {
			e := events[i]
			if e.Time.Year() != y || e.Time.Month() != month || e.Time.Location() != time.UTC || e.Kind != SeasonKind(i+1) {
				t.Fatalf("Seasons(%d)[%d] = %+v, want %s of %d in UTC", y, i, e, month, y)
			}
		}
	}
	names := map[SeasonKind]string{UnknownSeason: "unknown", MarchEquinox: "March equinox", JuneSolstice: "June solstice",
		SeptemberEquinox: "September equinox", DecemberSolstice: "December solstice", 9: "SeasonKind(9)"}
	for k, want := range names {
		if k.String() != want {
			t.Errorf("SeasonKind(%d).String() = %q, want %q", int(k), k.String(), want)
		}
	}
	if (Season{}).Kind != UnknownSeason {
		t.Error("the zero Season is not UnknownSeason")
	}
}

// Every primary phase of 2026 against USNO (testdata/moon-phases-2026.json, to the minute).
func TestMoonPhasesReference(t *testing.T) {
	b, err := os.ReadFile("testdata/moon-phases-2026.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Phasedata []struct {
			Year, Month, Day int
			Phase, Time      string
		}
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	got, err := MoonPhases(utc(2026, 1, 1, 0, 0, 0), utc(2027, 1, 1, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(raw.Phasedata) || len(got) != 50 {
		t.Fatalf("%d phases, USNO lists %d, want 50", len(got), len(raw.Phasedata))
	}
	var worst time.Duration
	for i, p := range raw.Phasedata {
		var h, m int
		if _, err := fmt.Sscanf(p.Time, "%d:%d", &h, &m); err != nil {
			t.Fatal(err)
		}
		want := utc(p.Year, time.Month(p.Month), p.Day, h, m, 0)
		if got[i].Name != strings.ToLower(p.Phase) {
			t.Errorf("phase %d: %q, USNO has %q", i, got[i].Name, p.Phase)
		}
		// USNO rounds to the minute, which is up to 30 s of the difference.
		if d := within(t, got[i].Name, got[i].Time, want, 3*time.Minute); d > worst {
			worst = d
		}
		if at := MoonPhase(got[i].Time); at.Name != got[i].Name {
			t.Errorf("MoonPhase at the %s of %s is %q", got[i].Name, got[i].Time.Format(time.RFC3339), at.Name)
		}
	}
	t.Logf("50 primary phases of 2026 vs USNO: max %s", worst)
}

func TestMoonPhasesRange(t *testing.T) {
	year, err := MoonPhases(utc(2026, 1, 1, 0, 0, 0), utc(2027, 1, 1, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	// The range only selects: a phase is in [from, to) or it is not, and splitting the range at
	// a phase's own instant puts it in the later half.
	at := year[7].Time
	before, _ := MoonPhases(utc(2026, 1, 1, 0, 0, 0), at)
	after, _ := MoonPhases(at, utc(2027, 1, 1, 0, 0, 0))
	if len(before) != 7 || len(after) != len(year)-7 || !after[0].Time.Equal(at) {
		t.Errorf("split at a phase: %d before, %d after, first after %v; want 7, %d, %v", len(before), len(after), after[0].Time, len(year)-7, at)
	}
	if got, err := MoonPhases(at, at); err != nil || len(got) != 0 {
		t.Errorf("empty range: %v, %v", got, err)
	}
	if _, err := MoonPhases(utc(2026, 2, 1, 0, 0, 0), utc(2026, 1, 1, 0, 0, 0)); err == nil {
		t.Error("reversed range: no error")
	}
	if _, err := MoonPhases(utc(1500, 1, 1, 0, 0, 0), utc(2026, 1, 1, 0, 0, 0)); err == nil {
		t.Error("526-year range: no error")
	}
	if _, err := MoonApsides(utc(2026, 2, 1, 0, 0, 0), utc(2026, 1, 1, 0, 0, 0)); err == nil {
		t.Error("MoonApsides reversed range: no error")
	}
}

// Meeus example 50.a: the apogee of October 1988 is on 7 October at 20:30 TD, with an equatorial
// horizontal parallax of 3240.679″.
func TestMoonApsidesMeeusExample(t *testing.T) {
	got, err := MoonApsides(utc(1988, 10, 1, 0, 0, 0), utc(1988, 10, 14, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Kind != Apogee {
		t.Fatalf("got %+v, want one apogee", got)
	}
	// The library's fixed TT − UT turns 20:30 TD into 20:28:51 on its own time scale.
	want := utc(1988, 10, 7, 20, 30, 0).Add(-time.Duration(deltaT * float64(time.Second)))
	d := within(t, "apogee of October 1988", got[0].Time, want, 5*time.Minute)
	wantKm := earthRadius / math.Sin(3240.679/3600*deg2rad)
	if e := math.Abs(got[0].DistanceKm - wantKm); e > 20 {
		t.Errorf("apogee distance %.1f km, want %.1f ± 20", got[0].DistanceKm, wantKm)
	}
	t.Logf("apogee of October 1988 vs Meeus: %s, %.1f km", d, got[0].DistanceKm-wantKm)
}

func TestMoonApsidesAlternate(t *testing.T) {
	got, err := MoonApsides(utc(2020, 1, 1, 0, 0, 0), utc(2030, 1, 1, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) < 264 || len(got) > 267 { // 3653 days / 27.55 days, twice
		t.Errorf("%d apsides in ten years, want about 265", len(got))
	}
	for i, a := range got {
		lo, hi := 356300.0, 370400.0
		if a.Kind == Apogee {
			lo, hi = 404000, 406800
		}
		if a.DistanceKm < lo || a.DistanceKm > hi {
			t.Errorf("%v at %s is %.0f km, outside [%.0f, %.0f]", a.Kind, a.Time.Format(time.RFC3339), a.DistanceKm, lo, hi)
		}
		if math.Abs(MoonDistance(a.Time)-a.DistanceKm) > 1e-6 {
			t.Errorf("%v: DistanceKm differs from MoonDistance at its time", a.Kind)
		}
		if i == 0 {
			continue
		}
		gap := a.Time.Sub(got[i-1].Time)
		if a.Kind == got[i-1].Kind || gap < 11*24*time.Hour || gap > 17*24*time.Hour {
			t.Errorf("%v at %s follows %v by %s", a.Kind, a.Time.Format(time.RFC3339), got[i-1].Kind, gap)
		}
	}
	if Perigee.String() != "perigee" || Apogee.String() != "apogee" || UnknownApsis.String() != "unknown" || ApsisKind(7).String() != "ApsisKind(7)" {
		t.Error("ApsisKind names are wrong")
	}
}

func TestMoonApsidesDE440s(t *testing.T) {
	data, err := os.ReadFile("testdata/moon-apsides-de440s-2026.json")
	if err != nil {
		t.Fatal(err)
	}
	var ref []struct {
		Time time.Time
		Kind string
		Km   float64 `json:"distance_km"`
	}
	if err := json.Unmarshal(data, &ref); err != nil {
		t.Fatal(err)
	}
	start := utc(2026, 1, 1, 0, 0, 0)
	got, err := MoonApsides(start, start.AddDate(1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(ref) != 27 || len(got) != len(ref) {
		t.Fatalf("got %d apsides, DE440s has %d, want 27", len(got), len(ref))
	}
	for i, w := range ref {
		g := got[i]
		if g.Kind.String() != w.Kind || g.Time.Sub(w.Time).Abs() > 9*time.Minute || math.Abs(g.DistanceKm-w.Km) > 26 {
			t.Errorf("event %d: got %+v, DE440s %+v", i, g, w)
		}
	}
}
