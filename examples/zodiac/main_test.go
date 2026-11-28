// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"nimbleterminal.dev/ntalmanac/astro"
)

// renderedRow returns the 0-based row of the first rendered line containing text.
func renderedRow(t *testing.T, m *model, text string) int {
	t.Helper()
	content, _ := m.render()
	for i, line := range strings.Split(ansi.Strip(content), "\n") {
		if strings.Contains(line, text) {
			return i
		}
	}
	t.Fatalf("no rendered line contains %q", text)
	return -1
}

func TestZodiacViewAndControls(t *testing.T) {
	m := newModel()
	m.band = true
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("expected MouseModeCellMotion, got %v", m.View().MouseMode)
	}
	content, lay := m.render()
	plain := ansi.Strip(content)
	for _, want := range []string{"☉ Sun", "Gemini 21.8°", "Taurus 27.6°", "June solstice Jun 21 04:24", "new moon Jun 14 22:55", "perigee Jun 14 19:20 at 357204 km"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the view does not contain %q:\n%s", want, plain)
		}
	}
	for i, line := range strings.Split(plain, "\n") {
		if w := ansi.StringWidth(line); w > 110 {
			t.Errorf("line %d is %d cells wide, over the 110-cell terminal", i, w)
		}
	}
	if lay.bodies != 7 || lay.tableHeader != renderedRow(t, m, "Longitude") {
		t.Errorf("layout %+v does not match the rendered table at row %d", lay, renderedRow(t, m, "Longitude"))
	}

	// Clicking the header pauses; clicking the band cycles the zodiac; clicking a row selects.
	m.Update(tea.MouseClickMsg{X: 10, Y: 0, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "Zodiac [PAUSED]: zodiac=tropical view=band sun=Gemini") {
		t.Fatalf("summary after header click = %q", m.Summary())
	}
	m.Update(tea.MouseClickMsg{X: 10, Y: lay.bandTop + 1, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "zodiac=sidereal-Lahiri view=band sun=Taurus") {
		t.Fatalf("summary after band click = %q", m.Summary())
	}
	m.Update(tea.MouseClickMsg{X: 10, Y: lay.bandTop + 1, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "zodiac=tropical view=band sun=Gemini") {
		t.Fatalf("summary after second band click = %q", m.Summary())
	}
	_, lay = m.render()
	m.Update(tea.MouseClickMsg{X: 10, Y: lay.tableHeader + 2, Button: tea.MouseLeft})
	if !strings.HasSuffix(m.Summary(), "sel=Moon") {
		t.Fatalf("summary after clicking the second body row = %q", m.Summary())
	}
	content, _ = m.render()
	if !strings.Contains(ansi.Strip(content), "Moon: tropical Taurus") {
		t.Errorf("no detail line for the selected Moon:\n%s", ansi.Strip(content))
	}

	// Keys: the ayanamsa, a day's step, and the jumps.
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if !strings.Contains(m.Summary(), "zodiac=sidereal-Fagan-Bradley") {
		t.Fatalf("summary after a = %q", m.Summary())
	}
	before := m.at
	m.Update(tea.KeyPressMsg{Code: '.', Text: "."})
	if got := m.at.Sub(before); got != 24*time.Hour {
		t.Errorf(". moved %s, want a day", got)
	}
	m.Update(tea.MouseWheelMsg{X: 10, Y: 10, Button: tea.MouseWheelUp})
	if !m.at.Equal(before) {
		t.Errorf("wheel up did not step back a day: %v", m.at)
	}
	m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if got := m.at.UTC().Format("2006-01-02T15:04"); got != "2026-06-21T08:24" {
		t.Errorf("n jumped to %s, want the June solstice", got)
	}
	m.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	if got := m.at.UTC().Format("2006-01-02T15:04"); got != "2026-06-21T21:56" {
		t.Errorf("m jumped to %s, want the first quarter of 21 June", got)
	}
}

// The band marks where each division starts, in every scheme, and is always the same width.
func TestZodiacBand(t *testing.T) {
	m := newModel()
	table, err := astro.ParseConstellationTable([]byte("0 24 -90 Tau"))
	if err != nil {
		t.Fatal(err)
	}
	m.boundaries = table
	m.scheme = sidereal
	m.cycleScheme()
	if m.scheme != constellations || m.label(astro.SunEcliptic(m.at)) != "Taurus" {
		t.Fatal("supplied boundaries not applied")
	}
	for s := tropical; s < numSchemes; s++ {
		m.scheme = s
		rows := m.bandRows(m.bodies())
		ticks := strings.Count(ansi.Strip(rows[1]), "┼")
		want := 12
		if s == constellations {
			want = 1 // synthetic table covers the whole sky with one constellation
		}
		if ticks != want {
			t.Errorf("%s: %d divisions on the band, want %d", schemeNames[s], ticks, want)
		}
		for _, r := range rows[2:] {
			if w := ansi.StringWidth(ansi.Strip(r)); w != bandCells {
				t.Errorf("%s: a band row is %d cells, want %d", schemeNames[s], w, bandCells)
			}
		}
		got := strings.Join(strings.Fields(ansi.Strip(rows[2])+ansi.Strip(rows[3])), "")
		if n := len([]rune(got)); n < 6 || n > 7 { // two bodies in one cell twice over would lose one
			t.Errorf("%s: %d body marks on the band (%q), want 7", schemeNames[s], n, got)
		}
	}
}

// Playing advances a day a second.
func TestZodiacTick(t *testing.T) {
	m := newModel()
	start := m.at
	t0 := time.Unix(1000, 0)
	m.Update(tickMsg(t0))
	m.Update(tickMsg(t0.Add(100 * time.Millisecond)))
	if got := m.at.Sub(start); got != 144*time.Minute {
		t.Errorf("0.1 s of play moved %s, want 2h24m", got)
	}
}

// The guide's Demos page shows the top of this view; it must be what the demo draws.
func TestZodiacGuideSample(t *testing.T) {
	page, err := os.ReadFile("../../docs/hugo/content/guide/demos.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(page), "## Zodiac\n\n```\n")
	sample, _, ok2 := strings.Cut(rest, "```")
	if !ok || !ok2 {
		t.Fatal("no code block under the Demos page's Zodiac heading")
	}
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	content, _ := m.render() // the wheel, the view the demo opens in
	var view []string
	for _, line := range strings.Split(ansi.Strip(content), "\n") {
		view = append(view, strings.TrimRight(line, " "))
	}
	want := strings.Split(strings.TrimRight(sample, "\n"), "\n")
	if len(want) < 8 {
		t.Fatalf("the sample has %d lines", len(want))
	}
	for i, line := range want {
		if i >= len(view) || view[i] != line {
			t.Fatalf("line %d of the guide's sample is not what the demo draws:\nguide: %q\ndemo:  %q", i+1, line, view[min(i, len(view)-1)])
		}
	}
}

// Everything the mouse does has a key: tab and shift+tab walk the bodies, esc clears.
func TestZodiacKeyboardSelection(t *testing.T) {
	m := newModel()
	press := func(code rune, text string, mod tea.KeyMod) {
		m.Update(tea.KeyPressMsg{Code: code, Text: text, Mod: mod})
	}
	press(tea.KeyTab, "", 0)
	if m.selected != "Sun" {
		t.Fatalf("tab selected %q, want Sun", m.selected)
	}
	press(tea.KeyTab, "", 0)
	if m.selected != "Moon" {
		t.Fatalf("second tab selected %q, want Moon", m.selected)
	}
	press(tea.KeyTab, "", tea.ModShift)
	press(tea.KeyTab, "", tea.ModShift)
	if m.selected != "Saturn" {
		t.Fatalf("shift+tab from the Sun selected %q, want Saturn (wrapping)", m.selected)
	}
	press(tea.KeyEscape, "", 0)
	if m.selected != "" {
		t.Fatalf("esc left %q selected", m.selected)
	}
	press(tea.KeyTab, "", tea.ModShift)
	if m.selected != "Saturn" {
		t.Fatalf("shift+tab from nothing selected %q, want Saturn", m.selected)
	}
	before := m.at
	press(tea.KeyRight, "", 0)
	press(tea.KeyRight, "", 0)
	press(tea.KeyLeft, "", 0)
	if got := m.at.Sub(before); got != 24*time.Hour {
		t.Errorf("right, right, left moved %s, want a day", got)
	}
	press('z', "z", 0)
	if m.scheme != sidereal {
		t.Errorf("z left the scheme at %v", schemeNames[m.scheme])
	}
}

// The chart wheel: a ring with a mark where each division starts, a diamond at each equinox and
// solstice, and the seven bodies inside it; clicking it cycles the zodiac and clicking a row
// beside it selects a body.
func TestZodiacWheel(t *testing.T) {
	m := newModel()
	table, err := astro.ParseConstellationTable([]byte("0 24 -90 Tau"))
	if err != nil {
		t.Fatal(err)
	}
	m.boundaries = table
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	if m.band || !strings.Contains(m.Summary(), "view=wheel") {
		t.Fatalf("the demo does not open on the wheel: %q", m.Summary())
	}
	bodies := m.bodies()
	for s := tropical; s < numSchemes; s++ {
		m.scheme = s
		rows := m.wheel(bodies)
		if len(rows) != wheelH {
			t.Fatalf("%s: %d wheel rows, want %d", schemeNames[s], len(rows), wheelH)
		}
		plain := ""
		for y, r := range rows {
			line := ansi.Strip(r)
			if w := ansi.StringWidth(line); w != wheelW {
				t.Errorf("%s: wheel row %d is %d cells, want %d", schemeNames[s], y, w, wheelW)
			}
			plain += line + "\n"
		}
		if n := strings.Count(plain, "◆"); n != 4 {
			t.Errorf("%s: %d season marks, want 4\n%s", schemeNames[s], n, plain)
		}
		for _, b := range bodies {
			if strings.Count(plain, b.glyph) != 1 {
				t.Errorf("%s: %s (%s) is on the wheel %d times, want once\n%s", schemeNames[s], b.name, b.glyph, strings.Count(plain, b.glyph), plain)
			}
		}
		// In the tropical zodiac the four seasons are four of the twelve sign boundaries.
		wantTicks := map[scheme]int{tropical: 8, sidereal: 12}
		if want, ok := wantTicks[s]; ok && strings.Count(plain, "┼") != want {
			t.Errorf("%s: %d division marks, want %d\n%s", schemeNames[s], strings.Count(plain, "┼"), want, plain)
		}
	}
	m.scheme = tropical

	content, lay := m.render()
	lines := strings.Split(ansi.Strip(content), "\n")
	for i, line := range lines {
		if w := ansi.StringWidth(line); w > 110 {
			t.Errorf("line %d is %d cells wide, over the 110-cell terminal", i, w)
		}
	}
	if len(lines) > 32 {
		t.Errorf("the wheel view is %d lines, over the 32-row terminal", len(lines))
	}
	if !strings.Contains(lines[lay.tableHeader], "Longitude") || !strings.Contains(lines[lay.tableHeader+2], "Moon") {
		t.Fatalf("layout %+v does not match the rendered rows %q and %q", lay, lines[lay.tableHeader], lines[lay.tableHeader+2])
	}
	for _, want := range []string{"Moon     Mars     conjunction, 0.5° off", "◆ June solstice Jun 21 04:24", "next new moon Jun 14 22:55", "next perigee Jun 14 19:20 at 357204 km"} {
		if !strings.Contains(ansi.Strip(content), want) {
			t.Errorf("the wheel view does not contain %q", want)
		}
	}

	// A click on the wheel cycles the zodiac; the same row to its right selects the Moon.
	m.Update(tea.MouseClickMsg{X: 10, Y: lay.tableHeader + 2, Button: tea.MouseLeft})
	if m.scheme != sidereal || m.selected != "" {
		t.Fatalf("a click on the wheel: scheme %s, selected %q", schemeNames[m.scheme], m.selected)
	}
	m.Update(tea.MouseClickMsg{X: lay.tableLeft + 5, Y: lay.tableHeader + 2, Button: tea.MouseLeft})
	if m.scheme != sidereal || m.selected != "Moon" {
		t.Fatalf("a click on the Moon's row: scheme %s, selected %q", schemeNames[m.scheme], m.selected)
	}

	// g switches to the band and back; s swaps the signs' names for their symbols.
	m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if !m.band || !strings.Contains(m.Summary(), "view=band") {
		t.Fatalf("g: %q", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	m.scheme = tropical
	if content, _ := m.render(); !strings.Contains(ansi.Strip(content), "Gem") || strings.Contains(content, "♊") {
		t.Error("the wheel does not name the signs by default")
	}
	m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	if content, _ := m.render(); !strings.Contains(content, "♊") {
		t.Error("s did not put the signs' symbols on the wheel")
	}
}

func TestAspects(t *testing.T) {
	m := newModel()
	got := aspects(m.bodies())
	if len(got) < 5 {
		t.Fatalf("%d aspects on 12 June 2026, want at least 5", len(got))
	}
	// The Moon passes Mars that afternoon.
	if a := got[0]; a.a.name != "Moon" || a.b.name != "Mars" || a.name != "conjunction" || a.orb > 1 {
		t.Errorf("the closest aspect is %s %s %s, %.2f° off", a.a.name, a.name, a.b.name, a.orb)
	}
	for i, a := range got {
		if i > 0 && a.orb < got[i-1].orb {
			t.Errorf("aspects are not in order of orb at %d", i)
		}
	}
}
