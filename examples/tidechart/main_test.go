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
	"nimbleterminal.dev/ntalmanac/tide"
)

func TestDrawAndModelTransitions(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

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

	m.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	if !strings.Contains(m.Summary(), "TideChart [PAUSED]:") {
		t.Fatalf("summary after pause = %q", m.Summary())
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
