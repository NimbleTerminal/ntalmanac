// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/NimbleMarkets/ntcharts3d"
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
	if m.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatalf("expected MouseModeAllMotion, got %v", m.View().MouseMode)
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
	header := renderedRow(t, m, "Stars: ")
	m.Update(tea.MouseClickMsg{X: tableX(m), Y: header, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "filter=horizon") {
		t.Fatalf("summary after filter header click = %q", m.Summary())
	}
	m.Update(tea.MouseClickMsg{X: tableX(m), Y: header + 1, Button: tea.MouseLeft})
	if !strings.Contains(m.Summary(), "sel=") {
		t.Fatalf("expected star selection in summary, got %q", m.Summary())
	}
	m.Update(tea.MouseWheelMsg{X: tableX(m), Y: header + 2, Button: tea.MouseWheelDown})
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
	if !strings.Contains(plain, "3-star fix:") || !strings.Contains(plain, "SHA") {
		t.Errorf("unexpected view output:\n%s", plain)
	}
}

// tableX is a column inside the tables beside the chart.
func tableX(m *model) int {
	_, lay := m.render()
	return lay.tableLeft + 5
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
		header := renderedRow(t, m, "Stars: ")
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
		m.Update(tea.MouseClickMsg{X: tableX(m), Y: renderedRow(t, m, "Saturn"), Button: tea.MouseLeft})
		if m.filterIdx != 0 || m.selectedStar != "" {
			t.Errorf("width %d: planet row click changed filter=%d sel=%q", width, m.filterIdx, m.selectedStar)
		}
		m.Update(tea.MouseClickMsg{X: tableX(m), Y: first, Button: tea.MouseLeft})
		if m.selectedStar != sights[0].star.Name {
			t.Errorf("width %d: first star row click selected %q, want %q", width, m.selectedStar, sights[0].star.Name)
		}
		m.Update(tea.MouseClickMsg{X: tableX(m), Y: first + 2, Button: tea.MouseLeft})
		if m.selectedStar != sights[2].star.Name {
			t.Errorf("width %d: third star row click selected %q, want %q", width, m.selectedStar, sights[2].star.Name)
		}
		m.Update(tea.MouseClickMsg{X: tableX(m), Y: header, Button: tea.MouseLeft})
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

// A star can be selected from the keyboard: tab and shift+tab walk the table and keep the
// selection in view, esc clears it.
func TestCelNavKeyboardSelection(t *testing.T) {
	m := mustNewModel(t)
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	m.filterIdx = 2 // all 58, more than fit
	sights, _, _ := m.computeSights()
	rows := m.starRows()
	tab := func(mod tea.KeyMod) { m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: mod}) }

	tab(0)
	if m.selectedStar != sights[0].star.Name {
		t.Fatalf("tab selected %q, want the first row %q", m.selectedStar, sights[0].star.Name)
	}
	for i := 0; i < rows; i++ {
		tab(0)
	}
	if m.selectedStar != sights[rows].star.Name || m.scroll != 1 {
		t.Fatalf("after %d more tabs: selected %q, scroll %d; want %q and 1", rows, m.selectedStar, m.scroll, sights[rows].star.Name)
	}
	for i := 0; i <= rows; i++ { // back to the first row, then one more, which wraps
		tab(tea.ModShift)
	}
	if last := sights[len(sights)-1].star.Name; m.selectedStar != last || m.scroll != len(sights)-rows {
		t.Fatalf("shift+tab past the top: selected %q, scroll %d; want %q and %d", m.selectedStar, m.scroll, last, len(sights)-rows)
	}
	if !strings.Contains(m.Summary(), "sel="+m.selectedStar) {
		t.Errorf("summary %q lacks the selection", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.selectedStar != "" {
		t.Errorf("esc left %q selected", m.selectedStar)
	}
	before := m.at
	m.Update(tea.KeyPressMsg{Code: '.', Text: "."})
	if got := m.at.Sub(before); got != 10*time.Minute {
		t.Errorf(". moved %s, want 10m", got)
	}
}

// snapshot renders the model's 3D chart for a view with the software renderer.
func snapshot(t *testing.T, m *model, v view) image.Image {
	t.Helper()
	m.view = v
	m.hasBuilt = false
	m.chart.SetRenderMode(ntcharts3d.Software)
	m.rebuildChart()
	if err := m.chart.Err(); err != nil {
		t.Fatal(err)
	}
	img, _, err := m.chart.Snapshot(1000, 700)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// near counts the pixels of img within tol of the packed 0xRRGGBBAA color c in every channel.
func near(img image.Image, c uint32, tol int) int {
	want := [3]int{int(c >> 24), int(c >> 16 & 0xff), int(c >> 8 & 0xff)}
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			got := [3]int{int(r >> 8), int(g >> 8), int(bl >> 8)}
			ok := true
			for i := range got {
				if d := got[i] - want[i]; d > tol || d < -tol {
					ok = false
				}
			}
			if ok {
				n++
			}
		}
	}
	return n
}

// The 3D views draw what they say: on the globe, a circle for each star of the fix and the
// observer where they cross; on the sky sphere, the horizon and a line to each star.
func TestCelNavCharts(t *testing.T) {
	m := mustNewModel(t)
	defer m.close()
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	_, triad, _ := m.computeSights()

	for _, v := range []view{viewGlobe, viewSphere} {
		img := snapshot(t, m, v)
		for i, s := range triad {
			if n := near(img, triadColors[i], 12); n < 300 {
				t.Errorf("%s: only %d pixels in %s's color", viewNames[v], n, s.star.Name)
			}
		}
		if n := near(img, 0x0b1018ff, 2); n < 200000 || n > 900000 {
			t.Errorf("%s: %d background pixels of 700,000", viewNames[v], n)
		}
		if v == viewSphere {
			if n := near(img, colHorizon, 12); n < 500 {
				t.Errorf("sphere: only %d pixels of horizon", n)
			}
		}
		if dir := os.Getenv("ALMANAC_WRITE_PNG"); dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, "celnav-"+viewNames[v]+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

// Each circle of equal altitude passes through the observer, and the three stars' geographic
// positions are where the library says the stars are overhead.
func TestCirclesOfEqualAltitude(t *testing.T) {
	m := mustNewModel(t)
	defer m.close()
	_, triad, _ := m.computeSights()
	observer := onSphere(m.station.Lat, m.station.Lon)
	for _, s := range triad {
		gp := geoPosition(s.gha, s.dec)
		lat := math.Asin(gp[2]) * 180 / math.Pi
		lon := math.Atan2(gp[1], gp[0]) * 180 / math.Pi
		// Overhead there: the star's geometric altitude is 90°, to the hundredth of a degree.
		if alt := astro.StarPosition(s.star, m.at, lat, lon).Altitude; alt < 89.98 {
			t.Errorf("%s is at altitude %.3f° at its geographic position %s", s.star.Name, alt, latLonLabel(gp))
		}
		// The circle's radius is the star's zenith distance here; refraction, which the altitude
		// includes and the circle does not, is under 0.07° above 15°.
		zd := math.Acos(dot(gp, observer)) * 180 / math.Pi
		if d := math.Abs((90 - zd) - s.pos.Altitude); d > 0.07 {
			t.Errorf("%s: the circle's altitude %.3f° is %.3f° from the star's %.3f°", s.star.Name, 90-zd, d, s.pos.Altitude)
		}
		best := math.Inf(1)
		for _, p := range smallCircle(gp, zd, 1, 720) {
			d := math.Sqrt(math.Pow(float64(p.X)-observer[0], 2) + math.Pow(float64(p.Y)-observer[1], 2) + math.Pow(float64(p.Z)-observer[2], 2))
			best = math.Min(best, d)
		}
		if best > 0.005 { // half a 720th of the circle is the most the nearest vertex can miss by
			t.Errorf("%s: its circle passes %.4f from the observer", s.star.Name, best)
		}
	}
	// The Sun is overhead at its geographic position.
	sun := sunGeo(m.at)
	if alt := astro.Sun(m.at, math.Asin(sun[2])*180/math.Pi, math.Atan2(sun[1], sun[0])*180/math.Pi).Altitude; alt < 89.9 {
		t.Errorf("the Sun is at altitude %.2f° at %s", alt, latLonLabel(sun))
	}
}

// The chart stands beside the tables and v switches it between the globe and the sky; the arrows
// turn it and do not step time, tab still selects, and a click on a star in it selects that star.
func TestCelNavViews(t *testing.T) {
	m := mustNewModel(t)
	defer m.close()
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	m.playing = false
	press := func(code rune, text string) { m.Update(tea.KeyPressMsg{Code: code, Text: text}) }

	if m.view != viewGlobe || !strings.Contains(m.Summary(), "view=globe") || m.built.view != viewGlobe {
		t.Fatalf("the workbench does not open on the globe: %q", m.Summary())
	}
	content, lay := m.render()
	lines := strings.Split(ansi.Strip(content), "\n")
	if len(lines) != 32 {
		t.Errorf("the view is %d lines in a 32-row terminal", len(lines))
	}
	for i, line := range lines {
		if n := ansi.StringWidth(line); n > 110 {
			t.Errorf("line %d is %d cells wide and would wrap", i, n)
		}
	}
	// The tables are beside the chart, not under it: the stars header is on a row the chart is on.
	cols, rows := m.chartSize()
	if lay.tableLeft != cols+2 || lay.starHeader > lay.boxBottom+rows || !strings.Contains(lines[lay.starHeader], "Stars: sextant") {
		t.Errorf("layout %+v with a %dx%d chart; row %d is %q", lay, cols, rows, lay.starHeader, lines[lay.starHeader])
	}
	// scripts/smoke-demo.mjs clicks these cells in a 110x32 terminal.
	if lay.tableLeft != 60 || lay.starHeader != 13 {
		t.Errorf("layout %+v; the browser smoke test expects the tables at column 60 and the stars header on row 13", lay)
	}
	for _, want := range []string{"Globe (v: sky, e: Earth)", "3-star fix:", "☽ Moon", "Venus", "Stars: sextant"} {
		if !strings.Contains(ansi.Strip(content), want) {
			t.Errorf("the view lacks %q", want)
		}
	}

	before, cam := m.at, m.chart.Camera()
	press(tea.KeyRight, "")
	if !m.at.Equal(before) || m.chart.Camera().Beta == cam.Beta {
		t.Errorf("right arrow: time moved %s, camera azimuth %.1f to %.1f", m.at.Sub(before), cam.Beta, m.chart.Camera().Beta)
	}
	press('.', ".")
	if got := m.at.Sub(before); got != 10*time.Minute {
		t.Errorf(". moved %s, want 10m", got)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.selectedStar == "" || m.built.selected != m.selectedStar {
		t.Errorf("tab: selected %q, chart built for %q", m.selectedStar, m.built.selected)
	}
	m.selectedStar = ""
	m.Update(ntcharts3d.PickMsg{ModelID: m.chart.ID(), Label: "Vega: altitude 49.1°, azimuth 74.7°"})
	if m.selectedStar != "Vega" {
		t.Errorf("a click on Vega selected %q", m.selectedStar)
	}
	m.Update(ntcharts3d.PickMsg{ModelID: m.chart.ID(), Label: "Arcturus is overhead at 19.1°N 146.2°W"})
	if m.selectedStar != "Arcturus" {
		t.Errorf("a click on Arcturus's geographic position selected %q", m.selectedStar)
	}
	m.Update(ntcharts3d.PickMsg{ModelID: m.chart.ID(), Label: "Vega: altitude 49.1° on this circle"})
	m.Update(ntcharts3d.PickMsg{ModelID: m.chart.ID(), Label: "meridian 30°"})
	if m.selectedStar != "Vega" {
		t.Errorf("a click on a meridian changed the selection to %q", m.selectedStar)
	}

	// What the pointer is over is named under the chart, in the terminal's type, and wraps.
	if img := m.chart; img.Emphasis().ShowLabel {
		t.Error("the chart draws hover labels inside the picture")
	}
	m.Update(ntcharts3d.HoverMsg{ModelID: m.chart.ID(), Active: true, Label: "Arcturus is overhead at 19.1°N 146.2°W"})
	if m.hover == "" {
		t.Fatal("a HoverMsg from the chart did not set the caption")
	}
	if n := len(strings.Split(m.chart.View().Content, "\n")); n != rows {
		t.Errorf("the chart draws %d lines for %d rows: its title or footer is showing", n, rows)
	}
	content, _ = m.render()
	if !strings.Contains(ansi.Strip(content), "▸ "+m.hover[:8]) || strings.Contains(ansi.Strip(content), "ntcharts3d ·") {
		t.Errorf("hovering %q: the caption is missing, or the chart's own title line is still shown", m.hover)
	}
	m.Update(ntcharts3d.HoverMsg{ModelID: m.chart.ID()})
	if m.hover != "" {
		t.Errorf("the pointer off every object still names %q", m.hover)
	}
	// The chart's key map leaves the workbench's keys alone: j scrolls the table and does not
	// turn the chart, as it would by default.
	cam = m.chart.Camera()
	m.filterIdx = 2
	press('j', "j")
	if m.scroll != 1 || m.chart.Camera() != cam {
		t.Errorf("j: scroll %d, camera %+v (was %+v)", m.scroll, m.chart.Camera(), cam)
	}
	m.filterIdx, m.scroll = 0, 0

	press('v', "v")
	if m.view != viewSphere || m.built.view != viewSphere || !strings.Contains(m.Summary(), "view=sphere") {
		t.Fatalf("v: view %s, chart built for %s", viewNames[m.view], viewNames[m.built.view])
	}
	if content, _ := m.render(); !strings.Contains(ansi.Strip(content), "Sky (v: globe)") || !strings.Contains(ansi.Strip(content), "Stars: sextant") {
		t.Error("the sky view lacks its legend or the star table")
	}
	press('v', "v")
	if m.view != viewGlobe {
		t.Fatalf("second v: view %s", viewNames[m.view])
	}
}

// n jumps to the wall clock, and the Moon line gives the Moon's distance and size and names a
// supermoon: on 25 November 2026 a 97% Moon is at perigee.
func TestCelNavMoonAndNow(t *testing.T) {
	m := mustNewModel(t)
	defer m.close()
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	m.playing = false
	if line := ansi.Strip(m.moonLine()); !strings.Contains(line, "waning crescent") || strings.Contains(line, "SUPERMOON") {
		t.Errorf("the Moon line on 12 June 2026: %q", line)
	}
	m.now = func() time.Time { return time.Date(2026, 11, 25, 20, 0, 0, 0, m.loc) }
	m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if !m.at.Equal(m.now()) {
		t.Fatalf("n moved to %v", m.at)
	}
	line := ansi.Strip(m.moonLine())
	for _, want := range []string{"waning gibbous 97%", "359,372 km", "(7.0% wider than average)", "perigee Nov 25 16:09", "SUPERMOON"} {
		if !strings.Contains(line, want) {
			t.Errorf("the Moon line on 25 November lacks %q: %q", want, line)
		}
	}
	content, _ := m.render()
	if !strings.Contains(ansi.Strip(content), "SUPERMOON") || !strings.Contains(ansi.Strip(content), "☽ Moon") {
		t.Error("the view does not show the supermoon or the Moon's row")
	}
	// The Moon is overhead at its geographic position, and its dot is drawn larger near perigee.
	gha, dec := moonEquatorial(m.at)
	gp := geoPosition(gha, dec)
	if alt := astro.Moon(m.at, math.Asin(gp[2])*180/math.Pi, math.Atan2(gp[1], gp[0])*180/math.Pi).Altitude; alt < 89.9 {
		t.Errorf("the Moon is at altitude %.2f° at %s", alt, latLonLabel(gp))
	}
	apogee := time.Date(2026, 12, 11, 6, 49, 0, 0, time.UTC)
	if near, far := moonSize(m.at), moonSize(apogee); near < far+4 {
		t.Errorf("the Moon's dot is %.1f at perigee and %.1f at apogee", near, far)
	}
}

// The world pictures are the size the mesh expects and the right way round: land where there is
// land, sea where there is sea. The drawn Earth is in daylight where the Sun is up and dark where
// it is down, with city lights on the night side only.
func TestEarthPictures(t *testing.T) {
	photo, _, err := image.Decode(bytes.NewReader(bluemarbleJPG))
	if err != nil {
		t.Fatal(err)
	}
	if b := photo.Bounds(); b.Dx() != 2048 || b.Dy() != 1024 {
		t.Errorf("photo is %dx%d, want 2048x1024", b.Dx(), b.Dy())
	}
	e, err := loadToon()
	if err != nil {
		t.Fatal(err)
	}
	for name, img := range map[string]image.Image{"toon day": e.day, "toon dusk": e.dusk, "toon lights": e.lights} {
		if b := img.Bounds(); b.Dx() != 1024 || b.Dy() != 512 {
			t.Errorf("%s is %dx%d, want 1024x512", name, b.Dx(), b.Dy())
		}
	}
	// The mesh puts 180° W at the picture's left edge and 90° N at its top.
	pixel := func(img image.Image, lat, lon float64) (x, y int) {
		b := img.Bounds()
		return b.Min.X + int((lon+180)/360*float64(b.Dx())), b.Min.Y + int((90-lat)/180*float64(b.Dy()))
	}
	at := func(img image.Image, lat, lon float64) [3]int {
		x, y := pixel(img, lat, lon)
		r, g, bl, _ := img.At(x, y).RGBA()
		return [3]int{int(r >> 8), int(g >> 8), int(bl >> 8)}
	}
	for _, c := range []struct {
		name     string
		lat, lon float64
		land     bool
	}{
		{"central Australia", -25, 134, true},
		{"the Sahara", 23, 10, true},
		{"Mato Grosso", -12, -56, true},
		{"Siberia", 65, 105, true},
		{"mid-Pacific", 0, -140, false},
		{"South Atlantic", -30, -15, false},
		{"Indian Ocean", -30, 80, false},
	} {
		for name, img := range map[string]image.Image{"toon day": e.day, "toon dusk": e.dusk} {
			// Land is green and the sea blue, in both palettes.
			if got := at(img, c.lat, c.lon); (got[1] > got[2]) != c.land {
				t.Errorf("%s at %s: color %v, land=%v", name, c.name, got, c.land)
			}
		}
	}
	// In the photograph the Sahara is sand and the mid-Pacific is deep blue.
	if c := at(photo, 23, 10); c[0] < 150 || c[0] <= c[2] {
		t.Errorf("photo at the Sahara: color %v, want sand", c)
	}
	if c := at(photo, 0, -140); c[2] <= c[0] || c[0] > 60 {
		t.Errorf("photo at the mid-Pacific: color %v, want deep blue", c)
	}

	// With the Sun over the Gulf of Guinea, the Sahara has the day palette exactly, and the
	// mid-Pacific, where it is night and there is no city, the dusk palette darkened.
	noon := e.compose(onSphere(0, 0))
	if got, want := at(noon, 23, 10), at(e.day, 23, 10); got != want {
		t.Errorf("the Sahara at its noon: color %v, want the day palette's %v", got, want)
	}
	dusk := at(e.dusk, 0, -140)
	for c := range dusk {
		dusk[c] = int(float64(dusk[c])*nightShade + 0.5)
	}
	if got := at(noon, 0, -140); got != dusk {
		t.Errorf("the mid-Pacific at its midnight: color %v, want the darkened dusk palette's %v", got, dusk)
	}
	// A city's light shows at its midnight in full and not at all at its noon.
	lit, cityLat, cityLon := 0, 0.0, 0.0
	lb := e.lights.Bounds()
	for y := lb.Min.Y; y < lb.Max.Y; y++ {
		for x := lb.Min.X; x < lb.Max.X; x++ {
			if a := e.lights.NRGBAAt(x, y).A; a != 0 {
				lit++
				if a == 255 && cityLat == 0 {
					cityLat, cityLon = 90-(float64(y)+0.5)/float64(lb.Dy())*180, (float64(x)+0.5)/float64(lb.Dx())*360-180
				}
			}
		}
	}
	if lit < 500 || lit > lb.Dx()*lb.Dy()/20 || cityLat == 0 {
		t.Fatalf("the lights picture has %d lit pixels of %d", lit, lb.Dx()*lb.Dy())
	}
	x, y := pixel(e.lights, cityLat, cityLon)
	light := e.lights.NRGBAAt(x, y)
	if got, want := at(e.compose(onSphere(-cityLat, cityLon+180)), cityLat, cityLon), [3]int{int(light.R), int(light.G), int(light.B)}; got != want {
		t.Errorf("a city at %.1f, %.1f at its midnight: color %v, want its light %v", cityLat, cityLon, got, want)
	}
	if got, want := at(e.compose(onSphere(cityLat, cityLon)), cityLat, cityLon), at(e.day, cityLat, cityLon); got != want {
		t.Errorf("a city at %.1f, %.1f at its noon: color %v, want the day palette's %v", cityLat, cityLon, got, want)
	}

	// The picture stands until the Sun moves, and the chart's own light is kept off it.
	sun := onSphere(10, 20)
	tex, err := earthTexture(earthToon, sun)
	if err != nil || tex == nil {
		t.Fatalf("toon texture: %v, %v", tex, err)
	}
	if again, _ := earthTexture(earthToon, sun); again != tex {
		t.Error("the toon picture was composed again for the same Sun")
	}
	if moved, _ := earthTexture(earthToon, onSphere(10, 35)); moved == tex || moved == nil {
		t.Error("the toon picture did not change when the Sun moved")
	}
	// The mesh's corners of the picture: its first vertex is the south pole at 180° W.
	g := sphereMesh("earth", 1, earthColor, tex, true).geom
	if len(g.UV) != len(g.Vertices) || g.Material == nil || g.Material.Texture != tex || !g.Material.Unlit {
		t.Fatalf("textured sphere: %d UVs for %d vertices, material %v", len(g.UV), len(g.Vertices), g.Material)
	}
	if v, uv := g.Vertices[0], g.UV[0]; v.Position.Z > -0.999 || uv.U != 0 || uv.V != 1 {
		t.Errorf("first vertex %v has UV %v, want the south pole at the bottom-left", v.Position, uv)
	}
	if plain := sphereMesh("earth", 1, earthColor, nil, false).geom; plain.UV != nil || plain.Material != nil {
		t.Error("the plain sphere has a texture")
	}
	if tex, err := earthTexture(earthPlain, sun); tex != nil || err != nil {
		t.Errorf("plain style: texture %v, error %v", tex, err)
	}
	if tex, err := earthTexture(earthPhoto, sun); tex == nil || err != nil {
		t.Errorf("photo style: texture %v, error %v", tex, err)
	}
}

// Each style of Earth draws a different globe, and e steps through them in the globe view only.
func TestCelNavEarthStyles(t *testing.T) {
	m := mustNewModel(t)
	defer m.close()
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	if m.earth != earthPhoto {
		t.Fatalf("starts with earth=%s", earthNames[m.earth])
	}
	var shots [numEarthStyles]image.Image
	for style := earthStyle(0); style < numEarthStyles; style++ {
		m.earth = style
		shots[style] = snapshot(t, m, viewGlobe)
		if dir := os.Getenv("ALMANAC_WRITE_PNG"); dir != "" && style == earthToon {
			writePNG(t, filepath.Join(dir, "celnav-globe-toon.png"), shots[style])
		}
	}
	// The globe covers about a third of the 700,000 pixels, and each style colors it differently.
	differing := func(a, b image.Image) int {
		n := 0
		for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
			for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
				ar, ag, ab, _ := a.At(x, y).RGBA()
				br, bg, bb, _ := b.At(x, y).RGBA()
				if d := max(ar, br) - min(ar, br) + max(ag, bg) - min(ag, bg) + max(ab, bb) - min(ab, bb); d>>8 > 24 {
					n++
				}
			}
		}
		return n
	}
	for _, pair := range [][2]earthStyle{{earthPhoto, earthPlain}, {earthToon, earthPlain}, {earthPhoto, earthToon}} {
		if n := differing(shots[pair[0]], shots[pair[1]]); n < 40000 {
			t.Errorf("%s and %s globes differ in only %d pixels", earthNames[pair[0]], earthNames[pair[1]], n)
		} else {
			t.Logf("%s and %s globes differ in %d pixels", earthNames[pair[0]], earthNames[pair[1]], n)
		}
	}

	m.earth, m.view = earthPhoto, viewGlobe
	for _, want := range []earthStyle{earthToon, earthPlain, earthPhoto} {
		m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
		if m.earth != want {
			t.Fatalf("after e: earth=%s, want %s", earthNames[m.earth], earthNames[want])
		}
	}
	if !strings.Contains(m.Summary(), "earth=photo") {
		t.Errorf("summary %q does not name the earth style", m.Summary())
	}
	m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	if m.earth != earthPhoto {
		t.Errorf("e in the sky view changed the earth to %s", earthNames[m.earth])
	}
	if strings.Contains(m.Summary(), "earth=") {
		t.Errorf("summary %q names the earth in the sky view", m.Summary())
	}
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
