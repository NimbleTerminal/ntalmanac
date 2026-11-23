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

	sights, triad := m.computeSights()
	if len(sights) < 5 {
		t.Fatalf("expected >= 5 sextant-band stars at civil dusk, got %d", len(sights))
	}
	if triad[0].star.Name == "" || triad[1].star.Name == "" || triad[2].star.Name == "" {
		t.Fatalf("expected valid 3-star fix triad, got %+v", triad)
	}

	m.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	if !strings.Contains(m.Summary(), "CelNav [PAUSED]:") {
		t.Fatalf("summary after pause = %q", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	if !strings.Contains(m.Summary(), "filter=horizon") {
		t.Fatalf("summary after filter cycle = %q", m.Summary())
	}

	// Move to noon, then press 't' to jump to evening civil dusk (Sun ≈ -6°).
	m.at = time.Date(2026, 10, 15, 16, 0, 0, 0, time.UTC)
	m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	sun := astro.Sun(m.at, m.station.Lat, m.station.Lon)
	if math.Abs(sun.Altitude-(-6)) > 0.2 {
		t.Errorf("jump to civil dusk landed at Sun altitude %.2f°, want ≈ -6°", sun.Altitude)
	}

	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "Recommended 3-Star Fix Triad:") || !strings.Contains(plain, "Venus") {
		t.Errorf("unexpected view output:\n%s", plain)
	}
}
