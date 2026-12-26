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

// Every star a click can select has a key: j and k walk all the stars that are up and within the
// magnitude limit, named or not, from the brightest, where tab walks only the named ones.
func TestSkyDomeKeyboardReachesEveryStar(t *testing.T) {
	m := newModel()
	press := func(r rune) { m.Update(tea.KeyPressMsg{Code: r, Text: string(r)}) }

	// A star with no name that a click selects.
	var clicked skySelection
	frame := astro.NewStarFrame(m.at, m.site().Lat, m.site().Lon)
	up := 0
	frame.ForEachCatalogStar(m.limitMag(), func(s astro.Star, east, north, alt float64) {
		if alt <= 0 {
			return
		}
		up++
		if clicked.active() || s.Name != "" {
			return
		}
		px, py := projectDome(east, north, alt, domeCX, domeCY, domeR)
		if hit := hitTestDome(m.site(), m.at, m.limitMag(), px, py); hit.kind == "star" && hit.star.Name == "" {
			clicked = hit
		}
	})
	if !clicked.active() {
		t.Fatal("no click selects a star without a name")
	}
	for _, s := range selectableTargets(m.site(), m.at, m.limitMag()) {
		if s.key() == clicked.key() {
			t.Fatalf("tab reaches %s: the fixture wants a star it does not", clicked.shortLabel())
		}
	}

	press('j')
	if m.sel.kind != "star" {
		t.Fatalf("j selected %q, want the brightest star that is up", m.sel.key())
	}
	brightest := m.sel
	seen := map[string]bool{brightest.key(): true}
	for range up - 1 {
		press('j')
		if m.sel.kind != "star" || m.sel.star.Vmag < brightest.star.Vmag {
			t.Fatalf("j selected %q (V %.2f) after the brightest (V %.2f)", m.sel.key(), m.sel.star.Vmag, brightest.star.Vmag)
		}
		seen[m.sel.key()] = true
	}
	if len(seen) != up {
		t.Errorf("j reached %d stars, want each of the %d that are up once", len(seen), up)
	}
	if !seen[clicked.key()] {
		t.Errorf("j never reached %s, which a click selects", clicked.shortLabel())
	}
	press('j')
	if m.sel.key() != brightest.key() {
		t.Errorf("j past the faintest selected %q, want the brightest again, %q", m.sel.key(), brightest.key())
	}
	press('j')
	second := m.sel
	press('k')
	if m.sel.key() != brightest.key() {
		t.Errorf("k from %q selected %q, want %q", second.key(), m.sel.key(), brightest.key())
	}
}
