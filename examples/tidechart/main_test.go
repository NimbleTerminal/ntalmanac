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
