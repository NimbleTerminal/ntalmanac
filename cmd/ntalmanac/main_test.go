// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// fixedNow must never be consulted when -date is given.
func fixedNow() time.Time { panic("time.Now used despite -date") }

func runCLI(t *testing.T, args ...string) (out, errOut string, code int) {
	t.Helper()
	var so, se bytes.Buffer
	code = run(args, &so, &se, fixedNow)
	return so.String(), se.String(), code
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
	if code := run(nil, &so, &se, now); code != 0 {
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
	if _, errOut, code := runCLI(t, "-station", "8465705"); code != 1 || !strings.Contains(errOut, "-harcon") {
		t.Errorf("unknown station: exit %d, stderr %q", code, errOut)
	}
}

func TestCLICustomStation(t *testing.T) {
	// The embedded Stamford payloads, loaded through the -harcon/-datums path.
	out, errOut, code := runCLI(t, "-date", "2026-06-12",
		"-harcon", "../../tide/stations/8469198/harcon.json", "-datums", "../../tide/stations/8469198/datums.json")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	// No position in the payload: tides only.
	if !strings.HasPrefix(out, "Custom station (8469198) · 2026-06-12 (Fri)") || strings.Contains(out, "sunrise") {
		t.Errorf("unexpected output:\n%s", out)
	}
	out, _, _ = runCLI(t, "-date", "2026-06-12", "-lat", "41.0386", "-lon", "-73.5409",
		"-harcon", "../../tide/stations/8469198/harcon.json", "-datums", "../../tide/stations/8469198/datums.json")
	if !strings.Contains(out, "sunrise 05:2") {
		t.Errorf("-lat/-lon not used:\n%s", out)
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
// USNO rstt-2026-*.json.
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

var stamfordFiles = []string{"-harcon", "../../tide/stations/8469198/harcon.json", "-datums", "../../tide/stations/8469198/datums.json"}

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
