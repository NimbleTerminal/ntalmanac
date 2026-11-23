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

func TestCelNavTriadAndControls(t *testing.T) {
	m := newModel()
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

	// Clicking header row pauses; clicking starHeaderRow cycles filter; clicking first star row selects it.
	m.Update(tea.MouseClickMsg{X: 10, Y: 0, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "CelNav [PAUSED]:") {
		t.Fatalf("summary after header click = %q", m.Summary())
	}
	m.Update(tea.MouseClickMsg{X: 10, Y: starHeaderRow, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "filter=horizon") {
		t.Fatalf("summary after filter header click = %q", m.Summary())
	}
	m.Update(tea.MouseClickMsg{X: 10, Y: starHeaderRow + 1, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "sel=") {
		t.Fatalf("expected star selection in summary, got %q", m.Summary())
	}
	m.Update(tea.MouseWheelMsg{X: 10, Y: starHeaderRow + 2, Button: tea.MouseWheelDown})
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
