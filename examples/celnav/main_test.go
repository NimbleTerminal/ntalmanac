// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"math"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntalmanac/astro"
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

func TestCelNavTriadAndControls(t *testing.T) {
	m := mustNewModel(t)
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("expected MouseModeCellMotion, got %v", m.View().MouseMode)
	}

	sights, triad, _ := m.computeSights()
	if len(sights) < 5 {
		t.Fatalf("expected >= 5 sextant-band stars at civil dusk, got %d", len(sights))
	}
	if triad[0].star.Name == "" || triad[1].star.Name == "" || triad[2].star.Name == "" {
		t.Fatalf("expected valid 3-star fix triad, got %+v", triad)
	}

	// Clicking header row pauses; clicking the star header cycles filter; clicking first star row selects it.
	m.Update(tea.MouseClickMsg{X: 10, Y: 0, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "CelNav [PAUSED]:") {
		t.Fatalf("summary after header click = %q", m.Summary())
	}
	header := renderedRow(t, m, "USNO Navigational Stars")
	m.Update(tea.MouseClickMsg{X: 10, Y: header, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "filter=horizon") {
		t.Fatalf("summary after filter header click = %q", m.Summary())
	}
	m.Update(tea.MouseClickMsg{X: 10, Y: header + 1, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "sel=") {
		t.Fatalf("expected star selection in summary, got %q", m.Summary())
	}
	m.Update(tea.MouseWheelMsg{X: 10, Y: header + 2, Button: tea.MouseWheelDown})
	if m.scroll != 2 {
		t.Fatalf("scroll after wheel down = %d, want 2", m.scroll)
	}

	// Move to noon, then press 't' to jump to evening civil dusk (Sun ≈ -6°).
	m.at = time.Date(2026, 10, 15, 16, 0, 0, 0, time.UTC)
	m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	sun := astro.Sun(m.at, m.station.Lat, m.station.Lon)
	if math.Abs(sun.Altitude-(-6)) > 0.2 {
		t.Errorf("jump to civil dusk landed at Sun altitude %.2f°, want ≈ -6°", sun.Altitude)
	}

	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "Recommended 3-Star Fix Triad:") || !strings.Contains(plain, "SHA") {
		t.Errorf("unexpected view output:\n%s", plain)
	}
}

// renderedRow returns the 0-based line of the rendered view that contains text.
func renderedRow(t *testing.T, m *model, text string) int {
	t.Helper()
	for i, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if strings.Contains(line, text) {
			return i
		}
	}
	t.Fatalf("view has no line containing %q", text)
	return -1
}

// Clicks land on the row that is drawn there at every width: the almanac box wraps to more lines
// on a narrow terminal and pushes everything below it down.
func TestCelNavClickRowsFollowLayout(t *testing.T) {
	for _, width := range []int{80, 110, 126, 140, 200} {
		m := mustNewModel(t)
		m.Update(tea.WindowSizeMsg{Width: width, Height: 32})
		m.playing = false
		sights, _, _ := m.computeSights()
		header := renderedRow(t, m, "USNO Navigational Stars")
		first := header + 1
		lines := strings.Split(ansi.Strip(m.View().Content), "\n")
		if !strings.Contains(lines[first], sights[0].star.Name) || !strings.Contains(lines[first+2], sights[2].star.Name) {
			t.Fatalf("width %d: star rows do not follow the header on row %d:\n%s", width, header, strings.Join(lines, "\n"))
		}
		for i, line := range lines {
			if n := ansi.StringWidth(line); n > max(76, width) {
				t.Errorf("width %d: line %d is %d cells wide and would wrap", width, i, n)
			}
		}

		// A planet row is not a control.
		m.Update(tea.MouseClickMsg{X: 10, Y: renderedRow(t, m, "Saturn"), Button: tea.MouseLeft})
		if m.filterIdx != 0 || m.selectedStar != "" {
			t.Errorf("width %d: planet row click changed filter=%d sel=%q", width, m.filterIdx, m.selectedStar)
		}
		m.Update(tea.MouseClickMsg{X: 10, Y: first, Button: tea.MouseLeft})
		if m.selectedStar != sights[0].star.Name {
			t.Errorf("width %d: first star row click selected %q, want %q", width, m.selectedStar, sights[0].star.Name)
		}
		m.Update(tea.MouseClickMsg{X: 10, Y: first + 2, Button: tea.MouseLeft})
		if m.selectedStar != sights[2].star.Name {
			t.Errorf("width %d: third star row click selected %q, want %q", width, m.selectedStar, sights[2].star.Name)
		}
		m.Update(tea.MouseClickMsg{X: 10, Y: header, Button: tea.MouseLeft})
		if m.filterIdx != 1 {
			t.Errorf("width %d: star header click left filter=%d, want 1", width, m.filterIdx)
		}

		// The whole almanac box, border included, jumps to civil dusk. The box's height depends on
		// the instant shown (the moon phase name wraps), so rows are read at that instant.
		noon := time.Date(2026, 10, 15, 16, 0, 0, 0, time.UTC)
		m.at = noon
		rows := []int{1, renderedRow(t, m, "Twilight:"), renderedRow(t, m, "Body ") - 1}
		for _, y := range rows {
			m.at = noon
			m.Update(tea.MouseClickMsg{X: 10, Y: y, Button: tea.MouseLeft})
			if sun := astro.Sun(m.at, m.station.Lat, m.station.Lon); math.Abs(sun.Altitude-(-6)) > 0.2 {
				t.Errorf("width %d: almanac box row %d click left Sun at %.2f°, want ≈ -6°", width, y, sun.Altitude)
			}
		}
	}
}
