// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

// Stamford, CT: the reference location for every pinned USNO value (testdata/SOURCE.md).
const (
	stamfordLat = 41.0534
	stamfordLon = -73.5387
)

// Reference dates with pinned USNO oneday files (testdata/rstt-DATE.json).
var referenceDates = []string{
	"2026-01-10", // no moonrise
	"2026-03-08", // DST start, 23-hour day; no moonrise
	"2026-06-12",
	"2026-06-21",
	"2026-11-01", // DST end, 25-hour day
	"2026-12-17", // no moonset
	"2026-12-21",
}

func newYork(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// usnoDay is one parsed rstt/oneday response: each phenomenon name maps to its local time.
type usnoDay struct {
	sun, moon map[string]time.Time
	fracillum float64
}

// parseUSNOTime parses "HH:MM  DT" / "HH:MM  ST" on the given date. ST is UTC−5, DT is UTC−4.
func parseUSNOTime(t *testing.T, date time.Time, s string) time.Time {
	t.Helper()
	f := strings.Fields(s)
	if len(f) != 2 {
		t.Fatalf("bad USNO time %q", s)
	}
	hm, err := time.Parse("15:04", f[0])
	if err != nil {
		t.Fatal(err)
	}
	var off int
	switch f[1] {
	case "ST":
		off = -5
	case "DT":
		off = -4
	default:
		t.Fatalf("bad USNO zone in %q", s)
	}
	zone := time.FixedZone(f[1], off*3600)
	return time.Date(date.Year(), date.Month(), date.Day(), hm.Hour(), hm.Minute(), 0, 0, zone)
}

func loadUSNODay(t *testing.T, date string) usnoDay {
	t.Helper()
	b, err := os.ReadFile("testdata/rstt-" + date + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Properties struct {
			Data struct {
				Fracillum string `json:"fracillum"`
				Sundata   []struct{ Phen, Time string }
				Moondata  []struct{ Phen, Time string }
			} `json:"data"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		t.Fatal(err)
	}
	out := usnoDay{sun: map[string]time.Time{}, moon: map[string]time.Time{}}
	for _, p := range raw.Properties.Data.Sundata {
		out.sun[p.Phen] = parseUSNOTime(t, d, p.Time)
	}
	for _, p := range raw.Properties.Data.Moondata {
		out.moon[p.Phen] = parseUSNOTime(t, d, p.Time)
	}
	pct, err := strconv.ParseFloat(strings.TrimSuffix(raw.Properties.Data.Fracillum, "%"), 64)
	if err != nil {
		t.Fatal(err)
	}
	out.fracillum = pct / 100
	return out
}

// loadUSNOYearTable parses a USNO one-year begin/end table (testdata/*-twilight-2026.html).
// The table is in UTC−5 all year. The result maps "MM-DD" to [begin, end].
func loadUSNOYearTable(t *testing.T, name string) map[string][2]time.Time {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)<pre[^>]*>(.*?)</pre>`).FindSubmatch(b)
	if m == nil {
		t.Fatalf("%s: no <pre> table", name)
	}
	est := time.FixedZone("EST", -5*3600)
	hhmm := func(s string, month, day int) time.Time {
		h, err1 := strconv.Atoi(s[:2])
		mi, err2 := strconv.Atoi(s[2:])
		if err1 != nil || err2 != nil {
			t.Fatalf("%s: bad time %q", name, s)
		}
		return time.Date(2026, time.Month(month), day, h, mi, 0, 0, est)
	}
	out := map[string][2]time.Time{}
	dayLine := regexp.MustCompile(`^\d\d  `)
	for _, line := range strings.Split(string(m[1]), "\n") {
		if !dayLine.MatchString(line) {
			continue
		}
		day, _ := strconv.Atoi(line[:2])
		for month := 1; month <= 12; month++ {
			col := 4 + 11*(month-1)
			if len(line) < col+9 {
				continue
			}
			begin, end := line[col:col+4], line[col+5:col+9]
			if strings.TrimSpace(begin) == "" || strings.TrimSpace(end) == "" {
				continue
			}
			out[fmt.Sprintf("%02d-%02d", month, day)] = [2]time.Time{hhmm(begin, month, day), hhmm(end, month, day)}
		}
	}
	if len(out) < 360 {
		t.Fatalf("%s: parsed only %d days", name, len(out))
	}
	return out
}

func within(t *testing.T, what string, got, want time.Time, tol time.Duration) time.Duration {
	t.Helper()
	d := got.Sub(want)
	if d < 0 {
		d = -d
	}
	if d > tol {
		t.Errorf("%s: got %s, want %s (off by %s, tolerance %s)", what, got.Format(time.RFC3339), want.Format(time.RFC3339), d, tol)
	}
	return d
}

func TestSunEventsReference(t *testing.T) {
	ny := newYork(t)
	nautical := loadUSNOYearTable(t, "nautical-twilight-2026.html")
	astronomical := loadUSNOYearTable(t, "astronomical-twilight-2026.html")
	var worst time.Duration
	for _, date := range referenceDates {
		t.Run(date, func(t *testing.T) {
			ref := loadUSNODay(t, date)
			d, _ := time.ParseInLocation("2006-01-02", date, ny)
			st := SunEvents(d.Add(12*time.Hour).UTC(), ny, stamfordLat, stamfordLon)

			if !st.HasRise || !st.HasSet {
				t.Fatalf("HasRise=%v HasSet=%v, want both true", st.HasRise, st.HasSet)
			}
			check := func(what string, got, want time.Time) {
				if e := within(t, what, got, want, 60*time.Second); e > worst {
					worst = e
				}
			}
			check("Rise", st.Rise, ref.sun["Rise"])
			check("Set", st.Set, ref.sun["Set"])
			check("Noon", st.Noon, ref.sun["Upper Transit"])
			check("CivilDawn", st.CivilDawn, ref.sun["Begin Civil Twilight"])
			check("CivilDusk", st.CivilDusk, ref.sun["End Civil Twilight"])
			key := date[5:]
			check("NauticalDawn", st.NauticalDawn, nautical[key][0])
			check("NauticalDusk", st.NauticalDusk, nautical[key][1])
			check("AstroDawn", st.AstroDawn, astronomical[key][0])
			check("AstroDusk", st.AstroDusk, astronomical[key][1])

			events := []struct {
				name string
				t    time.Time
				alt  float64 // apparent altitude at the event; NaN for rise/set/noon
			}{
				{"AstroDawn", st.AstroDawn, -18},
				{"NauticalDawn", st.NauticalDawn, -12},
				{"CivilDawn", st.CivilDawn, -6},
				{"Rise", st.Rise, math.NaN()},
				{"Noon", st.Noon, math.NaN()},
				{"Set", st.Set, math.NaN()},
				{"CivilDusk", st.CivilDusk, -6},
				{"NauticalDusk", st.NauticalDusk, -12},
				{"AstroDusk", st.AstroDusk, -18},
			}
			for i, e := range events {
				if e.t.Location() != time.UTC {
					t.Errorf("%s: location %v, want UTC", e.name, e.t.Location())
				}
				if y, m, dd := e.t.In(ny).Date(); y != d.Year() || m != d.Month() || dd != d.Day() {
					t.Errorf("%s: local date %d-%02d-%02d, want %s", e.name, y, m, dd, date)
				}
				if i > 0 && !e.t.After(events[i-1].t) {
					t.Errorf("%s (%s) not after %s (%s)", e.name, e.t, events[i-1].name, events[i-1].t)
				}
				// Below −1° no refraction is applied, so the apparent altitude is the threshold.
				if !math.IsNaN(e.alt) {
					if got := Sun(e.t, stamfordLat, stamfordLon).Altitude; math.Abs(got-e.alt) > 0.05 {
						t.Errorf("%s: Sun altitude %.4f°, want %.0f° ± 0.05°", e.name, got, e.alt)
					}
				}
			}
		})
	}
	t.Logf("worst sun event error vs USNO: %s", worst)
}

// The local calendar day of `day` in loc decides the result, whatever instant or zone `day` carries.
func TestLocalDayAtMidnightTransition(t *testing.T) {
	for _, tc := range []struct {
		zone, date, startUTC, endUTC string
	}{
		{"America/Santiago", "2017-08-12", "2017-08-12T04:00:00Z", "2017-08-13T04:00:00Z"},
		{"America/Santiago", "2017-08-13", "2017-08-13T04:00:00Z", "2017-08-14T03:00:00Z"},
		{"America/Havana", "2020-11-01", "2020-11-01T04:00:00Z", "2020-11-02T05:00:00Z"},
		{"Pacific/Apia", "2011-12-29", "2011-12-29T10:00:00Z", "2011-12-30T10:00:00Z"},
	} {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		day, err := time.ParseInLocation("2006-01-02 15:04", tc.date+" 12:00", loc)
		if err != nil {
			t.Fatal(err)
		}
		start, end := localDay(day, loc)
		if start.UTC().Format(time.RFC3339) != tc.startUTC || end.UTC().Format(time.RFC3339) != tc.endUTC {
			t.Errorf("%s %s: got [%s, %s), want [%s, %s)", tc.zone, tc.date, start.UTC(), end.UTC(), tc.startUTC, tc.endUTC)
		}
	}
}

// LocalDay bounds a calendar date by its numbers: from its first midnight where the clocks repeat
// midnight, from where they resume where they skip it, and to where the next date starts.
func TestLocalDay(t *testing.T) {
	for _, tc := range []struct {
		zone             string
		y                int
		m                time.Month
		d                int
		startUTC, endUTC string
	}{
		{"America/New_York", 2026, 6, 12, "2026-06-12T04:00:00Z", "2026-06-13T04:00:00Z"},
		{"America/New_York", 2026, 3, 8, "2026-03-08T05:00:00Z", "2026-03-09T04:00:00Z"},   // 23 hours
		{"America/New_York", 2026, 11, 1, "2026-11-01T04:00:00Z", "2026-11-02T05:00:00Z"},  // 25 hours
		{"Asia/Amman", 2021, 10, 29, "2021-10-28T21:00:00Z", "2021-10-29T22:00:00Z"},       // 01:00 back to 00:00: the first midnight
		{"America/Santiago", 2026, 9, 6, "2026-09-06T04:00:00Z", "2026-09-07T03:00:00Z"},   // 00:00 on to 01:00
		{"Pacific/Apia", 2011, 12, 30, "2011-12-30T10:00:00Z", "2011-12-30T10:00:00Z"},     // the date was skipped: empty
		{"America/New_York", 2026, 12, 32, "2027-01-01T05:00:00Z", "2027-01-02T05:00:00Z"}, // normalised, as time.Date does
	} {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		start, end := LocalDay(tc.y, tc.m, tc.d, loc)
		if got, want := start.UTC().Format(time.RFC3339), tc.startUTC; got != want {
			t.Errorf("%s %d-%02d-%02d starts %s, want %s", tc.zone, tc.y, tc.m, tc.d, got, want)
		}
		if got, want := end.UTC().Format(time.RFC3339), tc.endUTC; got != want {
			t.Errorf("%s %d-%02d-%02d ends %s, want %s", tc.zone, tc.y, tc.m, tc.d, got, want)
		}
		if next, _ := LocalDay(tc.y, tc.m, tc.d+1, loc); !next.Equal(end) {
			t.Errorf("%s %d-%02d-%02d ends %s, but the next date starts %s", tc.zone, tc.y, tc.m, tc.d, end, next)
		}
		if start.Location() != time.UTC || end.Location() != time.UTC {
			t.Errorf("%s: LocalDay returned times in %s and %s, want UTC", tc.zone, start.Location(), end.Location())
		}
	}
}

// It is the day SunEvents and MoonEvents report on.
func TestLocalDayIsTheEventsDay(t *testing.T) {
	amman, err := time.LoadLocation("Asia/Amman")
	if err != nil {
		t.Fatal(err)
	}
	start, end := LocalDay(2021, 10, 29, amman)
	// Any instant of the day, its first hour included, gives the same events, and they lie in it.
	want := SunEvents(start, amman, 31.95, 35.93)
	for _, at := range []time.Time{start.Add(30 * time.Minute), start.Add(90 * time.Minute), end.Add(-time.Second)} {
		if got := SunEvents(at, amman, 31.95, 35.93); got != want {
			t.Errorf("SunEvents(%s) = %+v, want the day's, %+v", at.In(amman), got, want)
		}
	}
	if !want.HasRise || want.Rise.Before(start) || !want.Rise.Before(end) || !want.HasSet || want.Set.Before(start) || !want.Set.Before(end) {
		t.Errorf("sunrise %s and sunset %s are not both in [%s, %s)", want.Rise, want.Set, start, end)
	}
}

// A nil location means UTC, as it does to the time package's Location methods.
func TestNilLocationIsUTC(t *testing.T) {
	day := time.Date(2026, 6, 12, 15, 0, 0, 0, time.UTC)
	if got, want := SunEvents(day, nil, stamfordLat, stamfordLon), SunEvents(day, time.UTC, stamfordLat, stamfordLon); got != want {
		t.Errorf("SunEvents with a nil location = %+v, want UTC's %+v", got, want)
	}
	if got, want := MoonEvents(day, nil, stamfordLat, stamfordLon), MoonEvents(day, time.UTC, stamfordLat, stamfordLon); got != want {
		t.Errorf("MoonEvents with a nil location = %+v, want UTC's %+v", got, want)
	}
	gs, ge := LocalDay(2026, 6, 12, nil)
	if ws, we := LocalDay(2026, 6, 12, time.UTC); !gs.Equal(ws) || !ge.Equal(we) {
		t.Errorf("LocalDay with a nil location = [%s, %s), want UTC's [%s, %s)", gs, ge, ws, we)
	}
}

func TestMoonriseAcrossSkippedMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	// The Moon rose at about 23:13 on August 12, before the jump to 01:00.
	day := time.Date(2017, 8, 12, 12, 0, 0, 0, loc)
	prev := MoonEvents(day, loc, -33.45, -70.67)
	next := MoonEvents(day.AddDate(0, 0, 1), loc, -33.45, -70.67)
	if !prev.HasRise || prev.Rise.In(loc).Hour() != 23 || prev.Rise.In(loc).Day() != 12 {
		t.Errorf("August 12 moonrise = %v", prev.Rise.In(loc))
	}
	if next.HasRise && next.Rise.In(loc).Day() != 13 {
		t.Errorf("August 13 moonrise = %v", next.Rise.In(loc))
	}
}

func TestSunEventsDaySelection(t *testing.T) {
	ny := newYork(t)
	for _, date := range []string{"2026-03-08", "2026-11-01"} {
		d, _ := time.ParseInLocation("2006-01-02", date, ny)
		want := SunEvents(d, ny, stamfordLat, stamfordLon)
		next := time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, ny)
		for _, day := range []time.Time{d.UTC(), next.Add(-time.Second), next.Add(-time.Second).UTC()} {
			if got := SunEvents(day, ny, stamfordLat, stamfordLon); got != want {
				t.Errorf("%s: SunEvents(%s) = %+v, want %+v", date, day, got, want)
			}
		}
	}
}

func TestSunPositionPhotoMoment(t *testing.T) {
	// 2026-06-12 15:27 EDT. Reference: USNO celnav, apparent altitude = hc − refr − pa (testdata/SOURCE.md).
	at := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
	p := Sun(at, stamfordLat, stamfordLon)
	const wantAlt, wantAz = 53.440110, 252.684673
	t.Logf("Sun alt %.4f° (err %.4f°), az %.4f° (err %.4f°)", p.Altitude, p.Altitude-wantAlt, p.Azimuth, p.Azimuth-wantAz)
	if math.Abs(p.Altitude-wantAlt) > 0.1 || math.Abs(p.Azimuth-wantAz) > 0.1 {
		t.Errorf("Sun = %+v, want alt %.4f az %.4f within 0.1°", p, wantAlt, wantAz)
	}
}

func TestMoonPositionPhotoMoment(t *testing.T) {
	// Spec target: moon position within 0.5°. Same USNO celnav reference as the Sun.
	at := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
	p := Moon(at, stamfordLat, stamfordLon)
	const wantAlt, wantAz = 25.002469, 277.655513
	t.Logf("Moon alt %.4f° (err %.4f°), az %.4f° (err %.4f°)", p.Altitude, p.Altitude-wantAlt, p.Azimuth, p.Azimuth-wantAz)
	if math.Abs(p.Altitude-wantAlt) > 0.5 || math.Abs(p.Azimuth-wantAz) > 0.5 {
		t.Errorf("Moon = %+v, want alt %.4f az %.4f within 0.5°", p, wantAlt, wantAz)
	}
}

// Meeus, Astronomical Algorithms (2nd ed.), Example 47.a: 1992 April 12, 0h TD.
func TestMoonEclipticMeeusExample(t *testing.T) {
	lambda, beta, dist := moonEcliptic(2448724.5)
	if math.Abs(lambda-133.162655) > 0.01 || math.Abs(beta-(-3.229126)) > 0.01 || math.Abs(dist-368409.7) > 50 {
		t.Errorf("moonEcliptic = λ %.6f β %.6f Δ %.1f, want 133.162655 -3.229126 368409.7", lambda, beta, dist)
	}
}

func TestMoonEventsReference(t *testing.T) {
	ny := newYork(t)
	var worst time.Duration
	for _, date := range referenceDates {
		t.Run(date, func(t *testing.T) {
			ref := loadUSNODay(t, date)
			d, _ := time.ParseInLocation("2006-01-02", date, ny)
			mt := MoonEvents(d.Add(12*time.Hour), ny, stamfordLat, stamfordLon)
			check := func(what string, has bool, got time.Time, want time.Time, wantOK bool) {
				if has != wantOK {
					t.Errorf("Has%s = %v, want %v", what, has, wantOK)
				}
				if !wantOK {
					if !got.IsZero() {
						t.Errorf("%s = %s, want zero time when absent", what, got)
					}
					return
				}
				if got.Location() != time.UTC {
					t.Errorf("%s: location %v, want UTC", what, got.Location())
				}
				if y, m, dd := got.In(ny).Date(); y != d.Year() || m != d.Month() || dd != d.Day() {
					t.Errorf("%s: local date %d-%02d-%02d, want %s", what, y, m, dd, date)
				}
				if e := within(t, what, got, want, 5*time.Minute); e > worst {
					worst = e
				}
			}
			rise, hasRise := ref.moon["Rise"]
			set, hasSet := ref.moon["Set"]
			check("Rise", mt.HasRise, mt.Rise, rise, hasRise)
			check("Set", mt.HasSet, mt.Set, set, hasSet)
		})
	}
	t.Logf("worst moon event error vs USNO: %s", worst)
}

func TestMoonEventsAbsentDays(t *testing.T) {
	// Guard that the reference set really exercises absence (USNO shows these missing).
	ny := newYork(t)
	for _, c := range []struct {
		date            string
		hasRise, hasSet bool
	}{{"2026-01-10", false, true}, {"2026-03-08", false, true}, {"2026-12-17", true, false}} {
		d, _ := time.ParseInLocation("2006-01-02", c.date, ny)
		mt := MoonEvents(d, ny, stamfordLat, stamfordLon)
		if mt.HasRise != c.hasRise || mt.HasSet != c.hasSet || mt.Rise.IsZero() == c.hasRise || mt.Set.IsZero() == c.hasSet {
			t.Errorf("%s: %+v, want HasRise=%v HasSet=%v with zero times for absent events", c.date, mt, c.hasRise, c.hasSet)
		}
	}
}

func TestMoonPhaseReference(t *testing.T) {
	// Illumination at 0h UT for every day of 2026 (USNO fraction table, two decimals).
	b, err := os.ReadFile("testdata/moon-fraction-2026.html")
	if err != nil {
		t.Fatal(err)
	}
	rows := regexp.MustCompile(`(?s)<tr><td>(\d+)</td>(.*?)</tr>`).FindAllSubmatch(b, -1)
	cell := regexp.MustCompile(`<td>([^<]*)</td>`)
	n, worst := 0, 0.0
	for _, r := range rows {
		day, _ := strconv.Atoi(string(r[1]))
		for i, c := range cell.FindAllSubmatch(r[2], -1) {
			want, err := strconv.ParseFloat(string(c[1]), 64)
			if err != nil {
				continue // "--": no such date
			}
			at := time.Date(2026, time.Month(i+1), day, 0, 0, 0, 0, time.UTC)
			got := MoonPhase(at).Illumination
			if e := math.Abs(got - want); e > worst {
				worst = e
			}
			if math.Abs(got-want) > 0.02 {
				t.Errorf("%s: illumination %.4f, want %.2f ± 0.02", at.Format("2006-01-02"), got, want)
			}
			n++
		}
	}
	if n != 365 {
		t.Fatalf("parsed %d days from the fraction table, want 365", n)
	}
	t.Logf("illumination vs USNO, 365 days: max error %.4f", worst)

	// Names, waxing and illumination at every primary phase of 2026.
	b, err = os.ReadFile("testdata/moon-phases-2026.json")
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
	want := map[string]struct {
		name          string
		illum         float64
		waxing        bool
		before, after string // Name 24 h before and after the instant
	}{
		"New Moon":      {"new moon", 0, false, "waning crescent", "waxing crescent"},
		"First Quarter": {"first quarter", 0.5, true, "waxing crescent", "waxing gibbous"},
		"Full Moon":     {"full moon", 1, false, "waxing gibbous", "waning gibbous"},
		"Last Quarter":  {"last quarter", 0.5, false, "waning gibbous", "waning crescent"},
	}
	seen := map[string]int{}
	for _, p := range raw.Phasedata {
		if p.Year != 2026 {
			continue
		}
		hm, err := time.Parse("15:04", p.Time)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(p.Year, time.Month(p.Month), p.Day, hm.Hour(), hm.Minute(), 0, 0, time.UTC)
		w, ok := want[p.Phase]
		if !ok {
			t.Fatalf("unknown USNO phase %q", p.Phase)
		}
		seen[p.Phase]++
		ph := MoonPhase(at)
		if ph.Name != w.name || math.Abs(ph.Illumination-w.illum) > 0.02 {
			t.Errorf("%s %s: %+v, want name %q illumination %.2f ± 0.02", p.Phase, at, ph, w.name, w.illum)
		}
		// A primary name is reserved for ±6° of elongation (about ±12 h); a day either side the
		// Moon carries the intermediate name, so "full moon" is never shown days early.
		if b, a := MoonPhase(at.Add(-24*time.Hour)).Name, MoonPhase(at.Add(24*time.Hour)).Name; b != w.before || a != w.after {
			t.Errorf("%s %s: names 24 h before/after = %q/%q, want %q/%q", p.Phase, at, b, a, w.before, w.after)
		}
		// Exactly at new and full moon the waxing flag is a coin toss; check it a day after/before.
		switch p.Phase {
		case "First Quarter", "Last Quarter":
			if ph.Waxing != w.waxing {
				t.Errorf("%s %s: Waxing = %v", p.Phase, at, ph.Waxing)
			}
		case "New Moon":
			if after := MoonPhase(at.Add(24 * time.Hour)); !after.Waxing || after.AgeDays < 0.5 || after.AgeDays > 1.5 {
				t.Errorf("day after new moon %s: %+v, want waxing, age ≈ 1 day", at, after)
			}
		case "Full Moon":
			if before := MoonPhase(at.Add(-24 * time.Hour)); !before.Waxing || math.Abs(before.AgeDays-13.77) > 1 {
				t.Errorf("day before full moon %s: %+v, want waxing, age ≈ 13.8 days", at, before)
			}
			if after := MoonPhase(at.Add(24 * time.Hour)); after.Waxing {
				t.Errorf("day after full moon %s: %+v, want waning", at, after)
			}
		}
	}
	if seen["New Moon"] < 12 || seen["Full Moon"] < 12 {
		t.Fatalf("phases seen %v, want at least 12 new and 12 full moons", seen)
	}
}

func TestPositionRanges(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, lat := range []float64{stamfordLat, 0, 89.9, -89.9} {
		for h := 0; h < 365*24; h++ {
			at := start.Add(time.Duration(h) * time.Hour)
			for _, b := range []struct {
				name string
				p    Position
			}{{"Sun", Sun(at, lat, stamfordLon)}, {"Moon", Moon(at, lat, stamfordLon)}} {
				p := b.p
				if !(p.Azimuth >= 0 && p.Azimuth < 360) || !(p.Altitude >= -90 && p.Altitude <= 90) {
					t.Fatalf("%s(%s, lat %v) = %+v out of range", b.name, at, lat, p)
				}
			}
			if ph := MoonPhase(at); !(ph.Illumination >= 0 && ph.Illumination <= 1) || !(ph.AgeDays >= 0 && ph.AgeDays < 29.6) {
				t.Fatalf("MoonPhase(%s) = %+v out of range", at, ph)
			}
		}
	}
}

// Refraction tapers to zero between −1° and −2° geometric altitude, so the apparent altitude
// has no pop at −1° (which the sky renderer would show just after sunset). Sampled every second
// the Sun moves under 0.005°; at the 10 s spacing first suggested its own motion (~0.027°) would
// exceed 0.01°, so 1 s keeps the 0.01° threshold meaningful. The old abrupt cutoff jumped 0.65°.
func TestSunAltitudeContinuousAcrossSunset(t *testing.T) {
	start := time.Date(2026, 6, 13, 0, 20, 0, 0, time.UTC) // 2026-06-12 20:20 EDT, before sunset
	prev := Sun(start, stamfordLat, stamfordLon).Altitude
	worst, lowest := 0.0, prev
	for s := 1; s <= 30*60; s++ {
		alt := Sun(start.Add(time.Duration(s)*time.Second), stamfordLat, stamfordLon).Altitude
		worst = math.Max(worst, math.Abs(alt-prev))
		lowest = math.Min(lowest, alt)
		prev = alt
	}
	if lowest > -2.5 {
		t.Fatalf("window ends at altitude %.2f°, want it to pass below −2°", lowest)
	}
	if worst > 0.01 {
		t.Errorf("Sun altitude jumped %.4f° between 1 s samples across sunset, want ≤ 0.01°", worst)
	}
	t.Logf("largest 1 s altitude step across sunset: %.4f°", worst)
}

// Meeus, Example 25.a: 1992 October 13, 0h TD, low-precision apparent solar coordinates.
func TestSunEquatorialMeeusExample(t *testing.T) {
	ra, dec := sunEquatorial(2448908.5)
	if math.Abs(ra-198.38083) > 0.01 || math.Abs(dec-(-7.78507)) > 0.01 {
		t.Errorf("sunEquatorial = α %.5f δ %.5f, want 198.38083 -7.78507", ra, dec)
	}
}
