// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestSkyDomeNorthAndSouthHemispheres(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})

	northImg := drawSkyDome(sites[0], m.at, 5.5, 1) // Stamford
	southImg := drawSkyDome(sites[3], m.at, 5.5, 1) // Sydney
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

	m.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	if !strings.Contains(m.Summary(), "SkyDome [PAUSED]:") {
		t.Fatalf("summary after pause = %q", m.Summary())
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
