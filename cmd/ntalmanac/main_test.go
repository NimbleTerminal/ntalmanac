// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"nimbleterminal.dev/ntalmanac/tide"
	"nimbleterminal.dev/ntalmanac/tide/noaa"
)

// fixedNow must never be consulted when -date is given.
func fixedNow() time.Time { panic("time.Now used despite -date") }

func loadZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// runCLI runs the CLI as if the system time zone were America/New_York.
func runCLI(t *testing.T, args ...string) (out, errOut string, code int) {
	t.Helper()
	return runCLIIn(t, loadZone(t, "America/New_York"), args...)
}

// runCLIIn runs the CLI as if the system time zone were local.
func runCLIIn(t *testing.T, local *time.Location, args ...string) (out, errOut string, code int) {
	t.Helper()
	var so, se bytes.Buffer
	code = run(args, &so, &se, fixedNow, local)
	return so.String(), se.String(), code
}

// outLines splits output into its lines, without the final newline.
func outLines(out string) []string { return strings.Split(strings.TrimRight(out, "\n"), "\n") }

var tideRowRe = regexp.MustCompile(`^  \d\d:\d\d  (high|low) `)

// tideRows returns the high and low water rows of out.
func tideRows(out string) []string {
	var rows []string
	for _, l := range outLines(out) {
		if tideRowRe.MatchString(l) {
			rows = append(rows, l)
		}
	}
	return rows
}

// blocks splits out into its day blocks, which blank lines separate.
func blocks(out string) []string { return strings.Split(strings.TrimRight(out, "\n"), "\n\n") }

// extremeRows returns station id's extremes in [from, to), about its default datum, as the CLI
// prints them in loc.
func extremeRows(t *testing.T, id string, from, to time.Time, loc *time.Location) []string {
	t.Helper()
	st, err := noaa.Station(id)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := st.Extremes(from, to, st.DefaultDatum())
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, e := range evs {
		rows = append(rows, fmt.Sprintf("  %s  %-4s %5.2f", minute(e.Time, loc), e.Kind, e.Height))
	}
	return rows
}

// gapZone loads name and checks that its clocks skip midnight on y-m-d (the fixture these tests
// rely on), so that time.Date's midnight there falls on another date.
func gapZone(t *testing.T, name string, y int, m time.Month, d int) *time.Location {
	t.Helper()
	loc := loadZone(t, name)
	if got := time.Date(y, m, d, 0, 0, 0, 0, loc); got.Day() == d {
		t.Fatalf("%s: midnight exists on %d-%02d-%02d (%s); want a daylight-saving gap", name, y, m, d, got)
	}
	return loc
}

// America/Santiago's clocks go from 00:00 to 01:00 on 2026-09-06, so that day runs from 01:00 to
// the next midnight; it must not turn into the day before.
func TestCLIMidnightInGap(t *testing.T) {
	santiago := gapZone(t, "America/Santiago", 2026, 9, 6)
	out, errOut, code := runCLI(t, "-tz", "America/Santiago", "-date", "2026-09-06")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if header := outLines(out)[0]; !strings.Contains(header, "2026-09-06 (Sun)") {
		t.Errorf("header %q, want 2026-09-06 (Sun)", header)
	}
	want := extremeRows(t, defaultStation, time.Date(2026, 9, 6, 1, 0, 0, 0, santiago), time.Date(2026, 9, 7, 0, 0, 0, 0, santiago), santiago)
	if got := tideRows(out); len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("tide rows\n%s\nwant the extremes from 01:00 on 2026-09-06 to the next midnight\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Asia/Amman's clocks went from 01:00 back to 00:00 on 2021-10-29, so that day has two midnights
// and starts at the first: an extreme in its first hour belongs to it, not to the day before.
func TestCLIRepeatedMidnight(t *testing.T) {
	amman := loadZone(t, "Asia/Amman")
	first := time.Date(2021, 10, 28, 21, 0, 0, 0, time.UTC)  // 00:00 +03:00, the day's first midnight
	second := time.Date(2021, 10, 28, 22, 0, 0, 0, time.UTC) // 00:00 +02:00, an hour into the day
	for _, at := range []time.Time{first, second} {
		if got := at.In(amman).Format("2006-01-02 15:04"); got != "2021-10-29 00:00" {
			t.Fatalf("Asia/Amman: %s is %s, want 2021-10-29 00:00 (a repeated midnight)", at, got)
		}
	}
	out, errOut, code := runCLI(t, "-tz", "Asia/Amman", "-date", "2021-10-28", "-days", "2")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	bs := blocks(out)
	if len(bs) != 2 {
		t.Fatalf("%d day blocks, want 2:\n%s", len(bs), out)
	}
	bounds := []time.Time{first.Add(-24 * time.Hour), first, time.Date(2021, 10, 30, 0, 0, 0, 0, amman)}
	inFirstHour := extremeRows(t, defaultStation, first, second, amman)
	if len(inFirstHour) == 0 {
		t.Fatal("no extreme in the repeated hour: the fixture does not test the day's start")
	}
	for i, b := range bs {
		want := extremeRows(t, defaultStation, bounds[i], bounds[i+1], amman)
		if got := tideRows(b); !reflect.DeepEqual(got, want) {
			t.Errorf("block %d tide rows\n%s\nwant the extremes from %s to %s\n%s", i, strings.Join(got, "\n"),
				bounds[i].In(amman), bounds[i+1].In(amman), strings.Join(want, "\n"))
		}
	}
}

// A table that would run past the years predictions cover prints none of it.
func TestCLIDatesOutsidePredictionYears(t *testing.T) {
	for _, args := range [][]string{
		{"-date", "7000-01-01"},
		{"-date", "6999-12-31", "-days", "2"},
		{"-date", "6999-12-31", "-days", "2", "-at", "12:00"},
	} {
		out, errOut, code := runCLIIn(t, time.UTC, args...)
		if code == 0 || out != "" || !strings.Contains(errOut, "-3000 to 6999") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want an error giving the years covered and no table", args, code, out, errOut)
		}
	}
	if out, errOut, code := runCLIIn(t, time.UTC, "-date", "6999-12-31"); code != 0 || errOut != "" || len(tideRows(out)) < 3 {
		t.Errorf("the last day covered: exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

// Days either side of a skipped midnight each get their own block, and together they list every
// extreme once.
func TestCLIDaysAcrossMidnightGap(t *testing.T) {
	santiago := gapZone(t, "America/Santiago", 2026, 9, 6)
	out, errOut, code := runCLI(t, "-tz", "America/Santiago", "-date", "2026-09-05", "-days", "3")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	days := []string{"2026-09-05 (Sat)", "2026-09-06 (Sun)", "2026-09-07 (Mon)"}
	bs := blocks(out)
	if len(bs) != len(days) {
		t.Fatalf("%d day blocks, want %d:\n%s", len(bs), len(days), out)
	}
	var got []string
	for i, d := range days {
		if header := outLines(bs[i])[0]; !strings.Contains(header, d) {
			t.Errorf("block %d header %q, want %s", i, header, d)
		}
		rows := tideRows(bs[i])
		if len(rows) == 0 {
			t.Errorf("block %d (%s) has no tide rows:\n%s", i, d, bs[i])
		}
		got = append(got, rows...)
	}
	want := extremeRows(t, defaultStation, time.Date(2026, 9, 5, 0, 0, 0, 0, santiago), time.Date(2026, 9, 8, 0, 0, 0, 0, santiago), santiago)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tide rows of the three blocks\n%s\nwant each extreme from 2026-09-05 to 2026-09-08 once\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Atlantic/Azores skips 00:00-01:00 on 2026-03-29.
func TestCLIMidnightInGapAzores(t *testing.T) {
	gapZone(t, "Atlantic/Azores", 2026, 3, 29)
	out, errOut, code := runCLI(t, "-tz", "Atlantic/Azores", "-date", "2026-03-29")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if header := outLines(out)[0]; !strings.Contains(header, "2026-03-29 (Sun)") {
		t.Errorf("header %q, want 2026-03-29 (Sun)", header)
	}
}

// America/Havana skips 00:00-01:00 on 2026-03-08, so 00:30 does not exist that day.
func TestCLISightInMidnightGap(t *testing.T) {
	gapZone(t, "America/Havana", 2026, 3, 8)
	out, errOut, code := runCLI(t, "-tz", "America/Havana", "-date", "2026-03-08", "-at", "00:30")
	if code != 2 || out != "" || !strings.Contains(errOut, "-at 00:30 does not exist on 2026-03-08 in America/Havana") {
		t.Errorf("exit %d, stdout %q, stderr %q; want 2, nothing, and that 00:30 does not exist on 2026-03-08", code, out, errOut)
	}
}

// Today is the system zone's date even on a day whose midnight it skips.
func TestCLIDefaultDateInGap(t *testing.T) {
	santiago := gapZone(t, "America/Santiago", 2026, 9, 6)
	var so, se bytes.Buffer
	now := func() time.Time { return time.Date(2026, 9, 6, 1, 30, 0, 0, santiago).UTC() }
	if code := run(nil, &so, &se, now, santiago); code != 0 {
		t.Fatalf("exit %d: %s", code, se.String())
	}
	if header := outLines(so.String())[0]; !strings.Contains(header, "2026-09-06 (Sun)") {
		t.Errorf("header %q, want today, 2026-09-06 (Sun)", header)
	}
}

func TestCLIGoldenDay(t *testing.T) {
	out, errOut, code := runCLI(t, "-date", "2026-06-12")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	want, err := os.ReadFile("testdata/2026-06-12.golden")
	if err != nil {
		t.Fatal(err)
	}
	if out != string(want) {
		t.Errorf("output differs from testdata/2026-06-12.golden\ngot:\n%s\nwant:\n%s", out, want)
	}
}

var timeRe = regexp.MustCompile(`\b\d\d:\d\d\b`)

func TestCLIDSTDays(t *testing.T) {
	for _, tc := range []struct {
		date string
		// local clock times that must not repeat: 02:00 is skipped on spring-forward
		// and 01:00-02:00 occurs twice on fall-back, but no event may print twice.
		hours int
	}{{"2026-03-08", 23}, {"2026-11-01", 25}} {
		out, errOut, code := runCLI(t, "-date", tc.date)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: exit %d, stderr %q", tc.date, code, errOut)
		}
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if !strings.HasPrefix(lines[0], "Stamford Harbor (8469198) · "+tc.date) {
			t.Fatalf("%s: bad header in\n%s", tc.date, out)
		}
		var tides int
		var tideTimes []string
		for _, l := range lines[1:] {
			if strings.HasPrefix(l, "  sunrise") || strings.HasPrefix(l, "  moon:") {
				continue
			}
			tides++
			tideTimes = append(tideTimes, timeRe.FindString(l))
		}
		// The semidiurnal period is 12.42 h, so a 23 to 25 hour day holds 4 or 5 extremes
		// at most and normally 4.
		if tides < 4 || tides > 5 {
			t.Errorf("%s (%d h): %d tide events:\n%s", tc.date, tc.hours, tides, out)
		}
		seen := map[string]bool{}
		for _, ts := range tideTimes {
			if seen[ts] {
				t.Errorf("%s: tide time %s printed twice:\n%s", tc.date, ts, out)
			}
			seen[ts] = true
		}
		// Exactly one sun line and one moon line, each with one rise and one set.
		for _, prefix := range []string{"  sunrise ", "  moon: "} {
			if n := strings.Count(out, "\n"+prefix); n != 1 {
				t.Errorf("%s: %d lines starting %q:\n%s", tc.date, n, prefix, out)
			}
		}
		if n := strings.Count(out, "sunrise"); n != 1 || strings.Count(out, "sunset") != 1 {
			t.Errorf("%s: sunrise/sunset not once each:\n%s", tc.date, out)
		}
	}
}

func TestCLIDSTOffsets(t *testing.T) {
	// Sunrise falls after the 02:00 change on both days, so it prints in the new offset.
	// USNO: 2026-03-08 sunrise 07:17 EDT, 2026-11-01 sunrise 06:25 EST. Also the moon is
	// absent in one half of each day: no rise on 03-08, and the 11-01 rise is at 23:11.
	for _, tc := range []struct{ date, sunrise, moon string }{
		{"2026-03-08", "sunrise 07:17", "rise —  set 09:20"},
		{"2026-11-01", "sunrise 06:25", "rise 23:11  set 13:06"},
	} {
		out, _, _ := runCLI(t, "-date", tc.date)
		if !strings.Contains(out, tc.sunrise) || !strings.Contains(out, tc.moon) {
			t.Errorf("%s: want %q and %q, got\n%s", tc.date, tc.sunrise, tc.moon, out)
		}
	}
}

func TestCLIDays(t *testing.T) {
	out, _, code := runCLI(t, "-date", "2026-06-12", "-days", "3")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, d := range []string{"2026-06-12 (Fri)", "2026-06-13 (Sat)", "2026-06-14 (Sun)"} {
		if !strings.Contains(out, d) {
			t.Errorf("missing %s in\n%s", d, out)
		}
	}
}

func TestCLIDefaultDate(t *testing.T) {
	var so, se bytes.Buffer
	now := func() time.Time { return time.Date(2026, 6, 13, 3, 0, 0, 0, time.UTC) } // 23:00 on 06-12 in New York
	if code := run(nil, &so, &se, now, loadZone(t, "America/New_York")); code != 0 {
		t.Fatalf("exit %d: %s", code, se.String())
	}
	if !strings.Contains(so.String(), "2026-06-12 (Fri)") {
		t.Errorf("default date not today in New York:\n%s", so.String())
	}
}

func TestCLIBadDatum(t *testing.T) {
	// LWI is an interval in hours from NOAA's datums payload, not a level.
	for _, datum := range []string{"NAVD", "LWI"} {
		out, errOut, code := runCLI(t, "-date", "2026-06-12", "-datum", datum)
		if code != 1 || out != "" {
			t.Fatalf("-datum %s: exit %d, stdout %q", datum, code, out)
		}
		for _, want := range []string{`"` + datum + `"`, "MLLW", "MSL", "MHHW"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("-datum %s: stderr missing %s: %q", datum, want, errOut)
			}
		}
	}
}

func TestCLIBadArgs(t *testing.T) {
	for _, args := range [][]string{
		{"-date", "June 12"},
		{"-date", "2026-06-12", "-at", "25:00"},
		{"-days", "0"},
		{"-harcon", "x.json"},
		{"-bogus"},
		{"-harcon", "h", "-datums", "d", "-lat", "41"},  // lat without lon
		{"-harcon", "h", "-datums", "d", "-lon", "-73"}, // lon without lat
		{"-harcon", "h", "-datums", "d", "-lat", "91", "-lon", "0"},
		{"-harcon", "h", "-datums", "d", "-lat", "0", "-lon", "181"},
		{"-lat", "41", "-lon", "-73"}, // no custom station
	} {
		if _, _, code := runCLI(t, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}

func TestCLIUnknownStation(t *testing.T) {
	out, errOut, code := runCLI(t, "-station", "0000000")
	if code != 1 || out != "" || !strings.Contains(errOut, `station "0000000" is not in the embedded NOAA pack`) ||
		!strings.Contains(errOut, `tide: pack has no station "0000000"`) || !strings.Contains(errOut, "-harcon") {
		t.Errorf("unknown station: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// A pack station shown in its own time zone has no zone label.
func TestCLIPackStation(t *testing.T) {
	out, errOut, code := runCLI(t, "-station", "1612340", "-date", "2026-06-12", "-tz", "Pacific/Honolulu")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	header := outLines(out)[0]
	if !strings.Contains(header, "(1612340)") || !strings.Contains(header, "2026-06-12 (Fri)") || strings.Contains(header, "· times") {
		t.Errorf("header %q: want (1612340), 2026-06-12 (Fri) and no zone label", header)
	}
	if n := len(tideRows(out)); n < 3 || n > 4 {
		t.Errorf("%d tide rows, want 3 or 4:\n%s", n, out)
	}
	if !strings.Contains(out, "\n  sunrise ") {
		t.Errorf("no sunrise line:\n%s", out)
	}
}

// The display zone, not the station's, sets the day: Honolulu shown in New York lists the
// extremes of the New York calendar day, in New York time, and the header names the zone.
func TestCLIDisplayZoneFarFromStation(t *testing.T) {
	out, errOut, code := runCLI(t, "-station", "1612340", "-date", "2026-06-12")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if header := outLines(out)[0]; !strings.HasSuffix(header, "· times America/New_York") {
		t.Errorf("header %q does not end with the zone label", header)
	}
	st, err := noaa.Station("1612340")
	if err != nil {
		t.Fatal(err)
	}
	ny := loadZone(t, "America/New_York")
	evs, err := st.Extremes(time.Date(2026, 6, 12, 0, 0, 0, 0, ny), time.Date(2026, 6, 13, 0, 0, 0, 0, ny), st.DefaultDatum())
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, e := range evs {
		want = append(want, fmt.Sprintf("  %s  %-4s %5.2f", minute(e.Time, ny), e.Kind, e.Height))
	}
	if got := tideRows(out); !reflect.DeepEqual(got, want) {
		t.Errorf("tide rows\n%s\nwant the New York day's extremes\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// With no -tz the system zone is the display zone; an empty -tz means it too.
func TestCLISystemZone(t *testing.T) {
	want, _, code := runCLI(t, "-date", "2026-06-12", "-tz", "Pacific/Honolulu")
	if code != 0 || !strings.HasSuffix(outLines(want)[0], "· times Pacific/Honolulu") {
		t.Fatalf("-tz Pacific/Honolulu: exit %d, output\n%s", code, want)
	}
	honolulu := loadZone(t, "Pacific/Honolulu")
	for _, args := range [][]string{{"-date", "2026-06-12"}, {"-date", "2026-06-12", "-tz", ""}} {
		out, errOut, code := runCLIIn(t, honolulu, args...)
		if code != 0 || errOut != "" || out != want {
			t.Errorf("%q with the system zone Pacific/Honolulu: exit %d, stderr %q, output\n%s\nwant\n%s", args, code, errOut, out, want)
		}
	}
}

// renamedLocal returns New York's current daylight-saving rule (from 2007 on) as a zone named
// "Local", the name Go gives the system zone it reads from /etc/localtime. Go cannot rename a
// loaded zone or hand out its tzdata, so this builds a minimal TZif version 2 file: one zone
// type, EST, no transitions, and the POSIX rule as the footer that Go applies after them.
func renamedLocal(t *testing.T) *time.Location {
	t.Helper()
	var b []byte
	est := int32(-5 * 3600)
	for range 2 { // the version 1 header and data, then the version 2 ones: the same without transitions
		b = append(b, "TZif2"...)
		b = append(b, make([]byte, 15)...)
		for _, n := range []uint32{0, 0, 0, 0, 1, 4} { // isutcnt, isstdcnt, leapcnt, timecnt, typecnt, charcnt
			b = binary.BigEndian.AppendUint32(b, n)
		}
		b = binary.BigEndian.AppendUint32(b, uint32(est))
		b = append(b, 0, 0) // not daylight saving; designation at index 0
		b = append(b, "EST\x00"...)
	}
	b = append(b, "\nEST5EDT,M3.2.0,M11.1.0\n"...)
	loc, err := time.LoadLocationFromTZData("Local", b)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestZoneName(t *testing.T) {
	local := renamedLocal(t)
	for _, tc := range []struct {
		loc  *time.Location
		at   time.Time
		want string
	}{
		{loadZone(t, "America/New_York"), time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC), "America/New_York"},
		{loadZone(t, "Pacific/Honolulu"), time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC), "Pacific/Honolulu"},
		{time.UTC, time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC), "UTC"},
		{local, time.Date(2026, 1, 15, 0, 0, 0, 0, local), "EST (UTC-05:00)"},
		{local, time.Date(2026, 7, 1, 0, 0, 0, 0, local), "EDT (UTC-04:00)"},
		{time.FixedZone("Local", -8*3600), time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC), "Local (UTC-08:00)"},
		{time.FixedZone("Local", 5*3600+30*60), time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC), "Local (UTC+05:30)"},
	} {
		if got := zoneName(tc.loc, tc.at); got != tc.want {
			t.Errorf("zoneName(%s, %s) = %q, want %q", tc.loc, tc.at.Format(time.RFC3339), got, tc.want)
		}
	}
}

// A system zone Go names "Local" is shown by its abbreviation and offset at the local midnight that
// starts each printed day, never as "Local"; whether the label appears is unchanged.
func TestCLILocalZoneName(t *testing.T) {
	local := renamedLocal(t)
	for _, tc := range []struct {
		local *time.Location
		args  []string
		want  string // the header's end
	}{
		{time.FixedZone("Local", -8*3600), []string{"-date", "2026-06-12"}, "heights m above MLLW · times Local (UTC-08:00)"},
		{local, []string{"-station", "1612340", "-date", "2026-06-12"}, "heights m above MLLW · times EDT (UTC-04:00)"},
		{local, []string{"-station", "1612340", "-date", "2026-01-15"}, "heights m above MLLW · times EST (UTC-05:00)"},
		{local, []string{"-date", "2026-06-12"}, "heights m above MLLW"}, // Stamford in its own zone: no label
		{local, append([]string{"-date", "2026-06-12"}, stamfordFiles...), "heights m above MLLW · times EDT (UTC-04:00)"},
	} {
		out, errOut, code := runCLIIn(t, tc.local, tc.args...)
		if code != 0 || errOut != "" {
			t.Errorf("%q in %s: exit %d, stderr %q", tc.args, tc.local, code, errOut)
			continue
		}
		if header := outLines(out)[0]; !strings.HasSuffix(header, tc.want) || strings.HasSuffix(header, "· times Local") {
			t.Errorf("%q in %s: header %q, want it to end %q", tc.args, tc.local, header, tc.want)
		}
	}
	// The same day under the IANA name keeps it.
	out, _, _ := runCLIIn(t, loadZone(t, "America/New_York"), "-station", "1612340", "-date", "2026-06-12")
	if header := outLines(out)[0]; !strings.HasSuffix(header, "· times America/New_York") {
		t.Errorf("IANA zone: header %q", header)
	}
	// The skipped -at time names the zone as it is at the start of that day.
	out, errOut, code := runCLIIn(t, local, "-date", "2026-03-07", "-days", "2", "-at", "02:30")
	if code != 2 || out != "" || !strings.Contains(errOut, "-at 02:30 does not exist on 2026-03-08 in EST (UTC-05:00)") {
		t.Errorf("skipped -at in Local: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// zoneLabel's rule: no label when the display zone's standard offset that year, the smaller of
// its January 1 and July 1 offsets, is the station's, and the zone changes offset that year
// exactly when the station observes daylight saving; a custom station's zone is unknown.
func TestZoneLabel(t *testing.T) {
	sydney, honolulu, ny := loadZone(t, "Australia/Sydney"), loadZone(t, "Pacific/Honolulu"), loadZone(t, "America/New_York")
	panama, adak := loadZone(t, "America/Panama"), loadZone(t, "America/Adak")
	for _, tc := range []struct {
		name   string
		offset time.Duration
		dst    bool
		known  bool
		day    time.Time
		want   string
	}{
		{"Sydney in its summer", 10 * time.Hour, true, true, time.Date(2026, 1, 15, 0, 0, 0, 0, sydney), ""},
		{"Sydney in its winter", 10 * time.Hour, true, true, time.Date(2026, 7, 15, 0, 0, 0, 0, sydney), ""},
		{"Honolulu against -5 h", -5 * time.Hour, false, true, time.Date(2026, 6, 12, 0, 0, 0, 0, honolulu), " · times Pacific/Honolulu"},
		{"Honolulu against -10 h", -10 * time.Hour, false, true, time.Date(2026, 6, 12, 0, 0, 0, 0, honolulu), ""},
		{"New York in winter", -5 * time.Hour, true, true, time.Date(2026, 1, 15, 0, 0, 0, 0, ny), ""},
		{"New York in summer", -5 * time.Hour, true, true, time.Date(2026, 6, 12, 0, 0, 0, 0, ny), ""},
		// The same standard offset, but one clock keeps daylight saving and the other does not.
		{"Panama against Stamford (-5 h, daylight saving)", -5 * time.Hour, true, true, time.Date(2026, 1, 15, 0, 0, 0, 0, panama), " · times America/Panama"},
		{"Panama against -5 h without daylight saving", -5 * time.Hour, false, true, time.Date(2026, 6, 12, 0, 0, 0, 0, panama), ""},
		{"Adak against Honolulu (-10 h, no daylight saving)", -10 * time.Hour, false, true, time.Date(2026, 1, 15, 0, 0, 0, 0, adak), " · times America/Adak"},
		{"New York, custom station", -5 * time.Hour, true, false, time.Date(2026, 6, 12, 0, 0, 0, 0, ny), " · times America/New_York"},
		{"UTC, custom station", 0, false, false, time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC), " · times UTC"},
	} {
		if got := zoneLabel(&tide.Station{UTCOffset: tc.offset, ObservesDST: tc.dst}, tc.known, tc.day); got != tc.want {
			t.Errorf("%s: zoneLabel = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A pack station shown in a zone whose clock can differ from its own is labelled, even when the
// standard offsets agree.
func TestCLIZoneLabelDaylightSaving(t *testing.T) {
	for _, tc := range []struct{ args []string }{
		{[]string{"-date", "2026-06-12", "-tz", "America/Panama"}},                      // Stamford keeps daylight saving
		{[]string{"-station", "1612340", "-date", "2026-06-12", "-tz", "America/Adak"}}, // Honolulu does not
	} {
		out, errOut, code := runCLI(t, tc.args...)
		if code != 0 || errOut != "" {
			t.Errorf("%q: exit %d, stderr %q", tc.args, code, errOut)
			continue
		}
		if header, zone := outLines(out)[0], tc.args[len(tc.args)-1]; !strings.HasSuffix(header, " · times "+zone) {
			t.Errorf("%q: header %q, want it to end with the zone label for %s", tc.args, header, zone)
		}
	}
}

// -station names a pack station and -harcon with -datums a custom one; both at once is an error.
func TestCLIStationWithCustomFiles(t *testing.T) {
	for _, args := range [][]string{
		append([]string{"-station", "8469198", "-date", "2026-06-12"}, stamfordFiles...),
		{"-station", "9455920", "-date", "2026-06-12", "-harcon", stamfordFiles[1]},
		{"-station", "9455920", "-date", "2026-06-12", "-datums", stamfordFiles[3]},
	} {
		out, errOut, code := runCLI(t, args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "-station") || !strings.Contains(errOut, "one or the other") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want 2, nothing, and to give one or the other", args, code, out, errOut)
		}
	}
}

func TestCLIBadTZ(t *testing.T) {
	out, errOut, code := runCLI(t, "-tz", "Mars/Olympus")
	if code != 2 || out != "" || !strings.Contains(errOut, "Mars/Olympus") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// Without -datum an MSL-only station's heights are about MSL; asking it for MLLW is an error.
func TestCLIMSLOnlyStation(t *testing.T) {
	out, errOut, code := runCLI(t, "-station", "8454658", "-date", "2026-06-12", "-tz", "America/New_York")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if header := outLines(out)[0]; !strings.HasSuffix(header, "heights m above MSL") {
		t.Errorf("header %q does not end with %q", header, "heights m above MSL")
	}
	out, errOut, code = runCLI(t, "-station", "8454658", "-date", "2026-06-12", "-tz", "America/New_York", "-datum", "MLLW")
	if code != 1 || out != "" || !strings.Contains(errOut, "MLLW") {
		t.Errorf("-datum MLLW: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestCLICustomStation(t *testing.T) {
	// The Stamford test payloads, loaded through the -harcon/-datums path.
	out, errOut, code := runCLI(t, append([]string{"-date", "2026-06-12"}, stamfordFiles...)...)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	// No position in the payload: tides only.
	if !strings.HasPrefix(out, "Custom station (8469198) · 2026-06-12 (Fri)") || strings.Contains(out, "sunrise") {
		t.Errorf("unexpected output:\n%s", out)
	}
	out, _, _ = runCLI(t, append([]string{"-date", "2026-06-12", "-lat", "41.0386", "-lon", "-73.5409"}, stamfordFiles...)...)
	if !strings.Contains(out, "sunrise 05:2") {
		t.Errorf("-lat/-lon not used:\n%s", out)
	}
}

// A custom station's time zone is unknown, so its header always names the display zone.
func TestCLICustomStationZoneLabel(t *testing.T) {
	out, errOut, code := runCLI(t, append([]string{"-date", "2026-06-12"}, stamfordFiles...)...)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if header := outLines(out)[0]; !strings.HasSuffix(header, "· times America/New_York") {
		t.Errorf("header %q does not end with the zone label", header)
	}
}

func TestMinute(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	d := func(h, m, s, ns int) time.Time { return time.Date(2026, 6, 12, h, m, s, ns, loc) }
	for _, tc := range []struct {
		t    time.Time
		want string
	}{
		{d(23, 59, 29, 0), "23:59"},
		{d(23, 59, 30, 0), "24:00"},
		{d(23, 59, 59, 0), "24:00"},
		{d(0, 0, 29, 0), "00:00"},
		{d(0, 0, 30, 0), "00:01"},
		{d(12, 34, 29, 999), "12:34"},
		{d(12, 34, 30, 0).UTC(), "12:35"}, // any zone in, New York out
	} {
		if got := minute(tc.t, loc); got != tc.want {
			t.Errorf("minute(%s) = %s, want %s", tc.t.Format("15:04:05.999"), got, tc.want)
		}
	}
}

// TestCLIDSTGolden pins the whole day table across a daylight-saving change. Each line was checked
// against NOAA hilo-2026.json (converted to America/New_York; NOAA rounds to the minute) and
// USNO rstt-2026-*.json. Two tide rows fall within two seconds of the half minute and print one
// minute from NOAA's: 21:45 on 2026-03-08 (NOAA 21:46) and 10:13 on 2026-11-01 (NOAA 10:12).
func TestCLIDSTGolden(t *testing.T) {
	for _, date := range []string{"2026-03-08", "2026-11-01"} {
		out, errOut, code := runCLI(t, "-date", date)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: exit %d, stderr %q", date, code, errOut)
		}
		want, err := os.ReadFile("testdata/" + date + ".golden")
		if err != nil {
			t.Fatal(err)
		}
		if out != string(want) {
			t.Errorf("%s: output differs from golden\ngot:\n%s\nwant:\n%s", date, out, want)
		}
	}
}

func TestCLISightTable(t *testing.T) {
	out, errOut, code := runCLI(t, "-date", "2026-06-12", "-at", "22:30")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"sight 22:30 EDT", "Aries GHA", "Vega", "Arcturus"} {
		if !strings.Contains(out, want) {
			t.Errorf("sight output missing %q:\n%s", want, out)
		}
	}
}

func TestCLISkippedSightTime(t *testing.T) {
	for _, args := range [][]string{
		{"-date", "2026-03-08", "-at", "02:30"},
		{"-date", "2026-03-07", "-days", "2", "-at", "02:30"},
	} {
		out, errOut, code := runCLI(t, args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "02:30 does not exist on 2026-03-08 in America/New_York") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	out, errOut, code := runCLI(t, "-date", "2026-03-08", "-at", "03:00")
	if code != 0 || errOut != "" || !strings.Contains(out, "sight 03:00 EDT") {
		t.Errorf("first valid time: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

var stamfordFiles = []string{"-harcon", "../../tide/testdata/stations/8469198/harcon.json", "-datums", "../../tide/testdata/stations/8469198/datums.json"}

// -at needs a position; without one it must be rejected, not silently dropped.
func TestCLISightNeedsPosition(t *testing.T) {
	args := append([]string{"-date", "2026-06-12", "-at", "22:30"}, stamfordFiles...)
	out, errOut, code := runCLI(t, args...)
	if code != 2 || out != "" || !strings.Contains(errOut, "-lat") {
		t.Errorf("-at without a position: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// An explicit -lat 0 -lon 0 is a position (the Gulf of Guinea), not "none".
func TestCLIZeroPosition(t *testing.T) {
	args := append([]string{"-date", "2026-06-12", "-at", "22:30", "-lat", "0", "-lon", "0"}, stamfordFiles...)
	out, errOut, code := runCLI(t, args...)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"sunrise", "moon:", "sight 22:30 EDT"} {
		if !strings.Contains(out, want) {
			t.Errorf("-lat 0 -lon 0 output missing %q:\n%s", want, out)
		}
	}
}

// A sight whose tide state cannot be computed fails before anything is printed.
func TestCLISightErrorPrintsNothing(t *testing.T) {
	dir := t.TempDir()
	harcon := dir + "/harcon.json"
	datums := dir + "/datums.json"
	if err := os.WriteFile(harcon, []byte(`{"units":"meters","HarmonicConstituents":[{"name":"SA","amplitude":0.05,"phase_GMT":130,"speed":0.0410686}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(datums, []byte(`{"units":"meters","datums":[{"name":"MSL","value":3.175},{"name":"MLLW","value":2.004}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runCLI(t, "-date", "2026-06-12", "-days", "2", "-at", "22:30", "-lat", "41", "-lon", "-73.5", "-harcon", harcon, "-datums", datums)
	if code != 1 || out != "" || !strings.Contains(errOut, "no tidal extremes") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// A custom station whose tide has no high or low water that day prints the header and no rows.
func TestCLINoExtremesStation(t *testing.T) {
	dir := t.TempDir()
	harcon := dir + "/harcon.json"
	datums := dir + "/datums.json"
	if err := os.WriteFile(harcon, []byte(`{"units":"meters","HarmonicConstituents":[{"name":"SA","amplitude":0.05,"phase_GMT":130,"speed":0.0410686}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(datums, []byte(`{"units":"meters","datums":[{"name":"MSL","value":3.175},{"name":"MLLW","value":2.004}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runCLI(t, "-date", "2026-06-12", "-harcon", harcon, "-datums", datums)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if l := outLines(out); len(l) != 1 || !strings.HasPrefix(l[0], "Custom station · 2026-06-12 (Fri) · heights m above MLLW") {
		t.Errorf("want only the header, got\n%s", out)
	}
}

func TestCLIEmptyDatum(t *testing.T) {
	out, errOut, code := runCLI(t, "-date", "2026-06-12", "-datum", "")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	want, err := os.ReadFile("testdata/2026-06-12.golden")
	if err != nil {
		t.Fatal(err)
	}
	if out != string(want) {
		t.Errorf("-datum \"\" differs from the MLLW golden:\n%s", out)
	}
}
