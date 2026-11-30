// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntalmanac/astro"
)

func TestSkyDomeNorthAndSouthHemispheres(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("expected MouseModeCellMotion, got %v", m.View().MouseMode)
	}

	northImg := drawSkyDome(sites[0], m.at, 5.5, 1, skySelection{}) // Stamford
	southImg := drawSkyDome(sites[3], m.at, 5.5, 1, skySelection{}) // Sydney
	if northImg.Bounds().Dx() != domeW || northImg.Bounds().Dy() != domeH {
		t.Fatalf("dome bounds = %v, want %dx%d", northImg.Bounds(), domeW, domeH)
	}
	diff := 0
	for i := range northImg.Pix {
		if northImg.Pix[i] != southImg.Pix[i] {
			diff++
		}
	}
	if diff < 10000 {
		t.Fatalf("Stamford vs Sydney sky dome differed by only %d bytes", diff)
	}

	if dir := os.Getenv("ALMANAC_WRITE_PNG"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "skydome.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, northImg); err != nil {
			t.Fatal(err)
		}
	}

	// Verify planisphere hit-testing finds Vega directly from its projected coordinates.
	vega, ok := astro.StarByName("Vega")
	if !ok {
		t.Fatal("missing Vega in catalog")
	}
	vegaPos := astro.StarPosition(vega, m.at, sites[0].Lat, sites[0].Lon)
	vx, vy := projectAltAz(vegaPos.Altitude, vegaPos.Azimuth, domeCX, domeCY, domeR)
	hit := hitTestDome(sites[0], m.at, 5.5, vx, vy)
	if hit.shortLabel() != "Vega" {
		t.Fatalf("hitTestDome at Vega = %+v, want Vega", hit)
	}

	// Mouse wheel scrubs 15m; dragging rotates sky and pauses.
	t0 := m.at
	m.Update(tea.MouseWheelMsg{X: 30, Y: 14, Button: tea.MouseWheelDown})
	if m.at.Sub(t0) != 15*time.Minute {
		t.Fatalf("wheel down delta = %v, want 15m", m.at.Sub(t0))
	}
	m.Update(tea.MouseClickMsg{X: 28, Y: 14, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 38, Y: 14, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 38, Y: 14, Button: tea.MouseLeft})
	if m.playing || !m.at.After(t0.Add(15*time.Minute)) {
		t.Fatalf("expected drag to pause and advance sky time: playing=%v at=%v", m.playing, m.at)
	}

	m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	if !strings.Contains(m.Summary(), "site=Greenwich") {
		t.Fatalf("summary after place cycle = %q", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	if !strings.Contains(m.Summary(), "mag=6.5") {
		t.Fatalf("summary after mag cycle = %q", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "N") || !strings.Contains(m.Summary(), "view=cells") {
		t.Fatalf("cells planisphere missing compass or summary:\n%s", plain)
	}
}

// An object can be selected from the keyboard: tab walks the Sun, Moon, planets and named
// navigational stars that are up, shift+tab walks back, and esc clears.
func TestSkyDomeKeyboardSelection(t *testing.T) {
	m := newModel()
	targets := selectableTargets(m.site(), m.at, m.limitMag())
	if len(targets) < 5 {
		t.Fatalf("only %d selectable objects are up", len(targets))
	}
	for _, s := range targets {
		if !s.active() {
			t.Fatalf("an inactive target in %v", targets)
		}
	}
	tab := func(mod tea.KeyMod) { m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: mod}) }
	tab(0)
	if m.sel.key() != targets[0].key() {
		t.Fatalf("tab selected %q, want %q", m.sel.key(), targets[0].key())
	}
	tab(0)
	if m.sel.key() != targets[1].key() {
		t.Fatalf("second tab selected %q, want %q", m.sel.key(), targets[1].key())
	}
	tab(tea.ModShift)
	tab(tea.ModShift)
	if last := targets[len(targets)-1]; m.sel.key() != last.key() {
		t.Fatalf("shift+tab from the first selected %q, want the last, %q", m.sel.key(), last.key())
	}
	if !strings.Contains(m.Summary(), "sel=") {
		t.Errorf("summary %q lacks the selection", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.sel.active() {
		t.Errorf("esc left %q selected", m.sel.key())
	}
	before := m.at
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if got := before.Sub(m.at); got != 15*time.Minute {
		t.Errorf("left moved back %s, want 15m", got)
	}
}
