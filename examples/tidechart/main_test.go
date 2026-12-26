// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/tide"
)

// mustNewModel returns newModel's model, failing the test on its error.
func mustNewModel(t *testing.T) *model {
	t.Helper()
	m, err := newModel()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestDrawAndModelTransitions(t *testing.T) {
	m := mustNewModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("expected MouseModeCellMotion, got %v", m.View().MouseMode)
	}

	img24 := drawTideChart(m.station, m.loc, m.at, tide.MLLW, 24)
	img72 := drawTideChart(m.station, m.loc, m.at, tide.MSL, 72)
	if img24.Bounds().Dx() != chartW || img24.Bounds().Dy() != chartH {
		t.Fatalf("chart bounds = %v, want %dx%d", img24.Bounds(), chartW, chartH)
	}
	diff := 0
	for i := range img24.Pix {
		if img24.Pix[i] != img72.Pix[i] {
			diff++
		}
	}
	if diff < 5000 {
		t.Fatalf("24h MLLW vs 72h MSL differed by only %d bytes", diff)
	}

	if dir := os.Getenv("ALMANAC_WRITE_PNG"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "tidechart.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img24); err != nil {
			t.Fatal(err)
		}
	}

	// Mouse wheel scrubs time by 30m in 24h window.
	beforeWheel := m.at
	m.Update(tea.MouseWheelMsg{X: 50, Y: 14, Button: tea.MouseWheelDown})
	if got := m.at.Sub(beforeWheel); got != 30*time.Minute {
		t.Fatalf("wheel down delta = %v, want 30m", got)
	}

	// Dragging across the plot pauses playback and pans timeline smoothly.
	beforeDrag := m.at
	m.Update(tea.MouseClickMsg{X: 50, Y: 14, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 35, Y: 14, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 35, Y: 14, Button: tea.MouseLeft})
	if m.playing || !m.at.After(beforeDrag) {
		t.Fatalf("expected left-drag to pause and advance timeline: playing=%v at=%v (was %v)", m.playing, m.at, beforeDrag)
	}

	// Clicking without dragging on the left side of the plot jumps earlier.
	beforeClick := m.at
	m.Update(tea.MouseClickMsg{X: 25, Y: 14, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 25, Y: 14, Button: tea.MouseLeft})
	if !m.at.Before(beforeClick) {
		t.Fatalf("expected left-plot click to jump earlier: got %v, was %v", m.at, beforeClick)
	}

	m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if !strings.Contains(m.Summary(), "datum=MSL") {
		t.Fatalf("summary after datum cycle = %q", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: 'w', Text: "w"})
	if !strings.Contains(m.Summary(), "window=72h") {
		t.Fatalf("summary after window toggle = %q", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "◆") || !strings.Contains(m.Summary(), "view=cells") {
		t.Fatalf("cells view missing cursor or summary:\n%s", plain)
	}
}

// Event times are rounded to the minute, as the CLI and NOAA print them, not truncated.
// The time gridlines keep to the clock across a daylight-saving change: every third hour on the
// hour, with each day's midnight among them for its date label.
func TestTimeTicksAcrossDaylightSaving(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name     string
		from     time.Time // the clocks change at 02:00 the next morning
		step     int
		midnight int // the midnights in the three days from from
	}{
		{"spring forward, 3h", time.Date(2026, 3, 7, 12, 0, 0, 0, ny), 3, 3},
		{"fall back, 3h", time.Date(2026, 10, 31, 12, 0, 0, 0, ny), 3, 3},
		{"spring forward, 12h", time.Date(2026, 3, 7, 12, 0, 0, 0, ny), 12, 3},
		{"fall back, 12h", time.Date(2026, 10, 31, 12, 0, 0, 0, ny), 12, 3},
	} {
		ticks := timeTicks(c.from, c.from.Add(72*time.Hour), c.step, ny)
		midnights := 0
		for i, tk := range ticks {
			l := tk.In(ny)
			if l.Hour()%c.step != 0 || l.Minute() != 0 || l.Second() != 0 {
				t.Errorf("%s: tick %d is at %s, not on a %d-hour mark of the clock", c.name, i, l.Format("Jan 02 15:04 MST"), c.step)
			}
			if i > 0 && !tk.After(ticks[i-1]) {
				t.Errorf("%s: tick %d (%s) is not after tick %d (%s)", c.name, i, l, i-1, ticks[i-1].In(ny))
			}
			if l.Hour() == 0 {
				midnights++
			}
		}
		if midnights != c.midnight {
			t.Errorf("%s: %d ticks at midnight in three days, want %d", c.name, midnights, c.midnight)
		}
	}
}

// Each date's gridline, the one labeled with the date, is at the start of that day as
// astro.LocalDay gives it: when the clocks resume where they skip midnight, and the first
// midnight where they repeat it.
func TestTimeTicksMarkEachLocalDay(t *testing.T) {
	for _, c := range []struct {
		zone   string
		y      int
		m      time.Month
		d      int
		label  string
		clocks string
	}{
		{"America/New_York", 2026, 3, 9, "Mar 09", "midnight the day after the clocks go forward"},
		{"America/Santiago", 2026, 9, 6, "Sep 06", "00:00 on to 01:00"},
		{"Asia/Amman", 2021, 10, 29, "Oct 29", "01:00 back to 00:00"},
	} {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		start, _ := astro.LocalDay(c.y, c.m, c.d, loc)
		ticks := timeTicks(start.Add(-30*time.Hour), start.Add(30*time.Hour), 3, loc)
		found := false
		for i, tk := range ticks {
			if i > 0 && !tk.After(ticks[i-1]) {
				t.Errorf("%s: tick %d (%s) is not after tick %d (%s)", c.zone, i, tk, i-1, ticks[i-1])
			}
			if tk.Equal(start) {
				found = true
			}
			if got, isStart := tickLabel(tk, loc), tk.Equal(start); isStart && got != c.label {
				t.Errorf("%s: the tick at the start of the day is labeled %q, want %q", c.zone, got, c.label)
			} else if !isStart && got == c.label {
				t.Errorf("%s: the tick at %s is labeled %q, the date's label", c.zone, tk.In(loc), got)
			}
		}
		if !found {
			t.Errorf("%s (%s): no tick at the start of %d-%02d-%02d, %s", c.zone, c.clocks, c.y, c.m, c.d, start.In(loc))
		}
	}
}

// In the text view the time of the cursor is written under the cursor, and the times of the
// window's two ends under its two ends.
func TestTextChartTimeLabels(t *testing.T) {
	m := mustNewModel(t)
	for _, cols := range []int{70, 100, 140} {
		lines := strings.Split(ansi.Strip(textTideChart(m.station, m.loc, m.at, tide.MLLW, 24, cols, 24)), "\n")
		cursor := -1
		for _, l := range lines {
			if i := strings.Index(l, "◆"); i >= 0 {
				cursor = len([]rune(l[:i]))
			}
		}
		if cursor < 0 {
			t.Fatalf("%d columns: no cursor in\n%s", cols, strings.Join(lines, "\n"))
		}
		axis, labels := lines[len(lines)-2], lines[len(lines)-1]
		left, right := len([]rune(axis[:strings.Index(axis, "└")])), len([]rune(axis))-1
		at := m.at.In(m.loc).Format("15:04")
		i := strings.Index(labels, at)
		if i < 0 {
			t.Fatalf("%d columns: no %s in %q", cols, at, labels)
		}
		if mid := len([]rune(labels[:i])) + len(at)/2; mid != cursor {
			t.Errorf("%d columns: %s is centered on column %d, the cursor is in column %d", cols, at, mid, cursor)
		}
		start := m.at.Add(-12 * time.Hour).In(m.loc).Format("15:04")
		if got := len([]rune(labels[:strings.Index(labels, start)])); got != left+1 {
			t.Errorf("%d columns: the start time begins in column %d, the plot in column %d", cols, got, left+1)
		}
		if got := len([]rune(labels)) - 1; got != right-1 {
			t.Errorf("%d columns: the end time ends in column %d, the plot in column %d", cols, got, right-1)
		}
	}
}

func TestEventClockRounds(t *testing.T) {
	m := mustNewModel(t)
	for _, c := range []struct {
		sec  int
		want string
	}{{0, "09:20"}, {29, "09:20"}, {30, "09:21"}, {59, "09:21"}} {
		at := time.Date(2026, 6, 12, 9, 20, c.sec, 0, m.loc)
		if got := eventClock(at, m.loc); got != c.want {
			t.Errorf("eventClock(09:20:%02d) = %s, want %s", c.sec, got, c.want)
		}
	}
}

// The datum gridline is "0m", never "-0m" from a negative zero.
func TestMeterLabel(t *testing.T) {
	negZero := math.Ceil(-0.45)
	for _, c := range []struct {
		m    float64
		want string
	}{{negZero, "0m"}, {0, "0m"}, {1, "+1m"}, {-1, "-1m"}, {2, "+2m"}} {
		if got := meterLabel(c.m); got != c.want {
			t.Errorf("meterLabel(%v) = %q, want %q", c.m, got, c.want)
		}
	}
}

func TestStationPicker(t *testing.T) {
	m := mustNewModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	initial := m.at
	typeText := func(text string) {
		for _, r := range text {
			m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	typeText("s")
	typeText("qNoMatch")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.picker == nil || !strings.Contains(m.View().Content, "No matching stations") {
		t.Fatal("empty search dismissed picker")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.station.ID != "8469198" || m.picker != nil {
		t.Fatal("cancel changed station")
	}
	typeText("sEugene Island")
	if len(m.picker.matches) == 0 || m.picker.matches[0].ID != "8764311" {
		t.Fatal("station name search")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.at.Equal(initial) || m.station.ID != "8764311" || len(m.datums) != 1 || m.datum() != tide.MSL {
		t.Fatalf("MSL-only selection: %s %v %s", m.station.ID, m.datums, m.at)
	}
	typeText("d")
	if m.datum() != tide.MSL || !strings.Contains(m.View().Content, m.station.Name) {
		t.Fatal("MSL-only chart")
	}
	typeText("s1612340")
	m.Update(tea.MouseClickMsg{Y: 2, Button: tea.MouseLeft})
	if m.station.ID != "1612340" || m.datum() != m.station.DefaultDatum() || len(m.datums) != len(m.station.Datums) {
		t.Fatalf("Honolulu selection: %s %v", m.station.ID, m.datums)
	}
	seen := map[string]bool{}
	for range m.datums {
		name := m.datum()
		if _, ok := m.station.Datums[name]; !ok || seen[name] {
			t.Fatalf("unexpected datum %s", name)
		}
		seen[name] = true
		typeText("d")
	}
	_, off := m.at.In(m.loc).Zone()
	if off != -10*3600 {
		t.Fatalf("Honolulu display offset %d", off)
	}
}
