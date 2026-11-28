// Copyright (c) 2026 Neomantra Corp.

// Command zodiac is a year-wheel almanac: the Sun, Moon and naked-eye planets around the ecliptic
// under three zodiacs (tropical, sidereal, and the IAU constellations), drawn as a chart wheel
// with the aspects between the bodies or as a flat band, with the year's equinoxes and solstices
// and the Moon's coming phases, perigees and apogees (ntalmanac/astro).
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/examples/internal/demohelp"
)

const (
	tickEvery = time.Second / 10
	simSpeed  = 24 * time.Hour // one almanac day per real second
	bandCells = 72             // the ecliptic band: 5° of longitude per cell

	// The chart wheel: an ellipse of cells that looks round, since a cell is about twice as tall
	// as it is wide.
	wheelRX = 22
	wheelRY = 10
	wheelW  = 2*wheelRX + 3
	wheelH  = 2*wheelRY + 1
)

// scheme is one way of naming a place on the ecliptic.
type scheme int

const (
	tropical scheme = iota
	sidereal
	constellations
	numSchemes
)

var schemeNames = [numSchemes]string{"tropical", "sidereal", "constellations"}

// signAbbr are the customary three-letter abbreviations of the twelve signs, Aries first.
var signAbbr = [12]string{"Ari", "Tau", "Gem", "Cnc", "Leo", "Vir", "Lib", "Sco", "Sgr", "Cap", "Aqr", "Psc"}

// signGlyphs are the signs' own symbols, each followed by the variation selector that asks for
// the text form and not the color emoji. Terminals differ on how wide they draw them, so they are
// off until asked for.
var signGlyphs = [12]string{"♈\uFE0E", "♉\uFE0E", "♊\uFE0E", "♋\uFE0E", "♌\uFE0E", "♍\uFE0E", "♎\uFE0E", "♏\uFE0E", "♐\uFE0E", "♑\uFE0E", "♒\uFE0E", "♓\uFE0E"}

// aspectKinds are the angles between two bodies that astrology names, with the customary
// allowance (orb) either side of exact.
var aspectKinds = []struct {
	angle, orb  float64
	glyph, name string
}{
	{0, 8, "☌", "conjunction"},
	{60, 4, "⚹", "sextile"},
	{90, 6, "□", "square"},
	{120, 6, "△", "trine"},
	{180, 8, "☍", "opposition"},
}

var ayanamsas = []astro.Ayanamsa{astro.Lahiri, astro.FaganBradley, astro.Raman, astro.Krishnamurti}

type tickMsg time.Time

// body is one marker on the band and one row of the table.
type body struct {
	name  string
	glyph string
	place astro.Ecliptic
}

type model struct {
	boundaries *astro.ConstellationTable
	loc        *time.Location
	at         time.Time
	playing    bool
	lastTick   time.Time
	scheme     scheme
	ayanamsa   int // index into ayanamsas
	selected   string
	band       bool // the flat band in place of the chart wheel
	symbols    bool // the signs' glyphs in place of their three-letter names

	width, height int
}

var (
	stHead   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#e4e8ee"))
	stCyan   = lipgloss.NewStyle().Foreground(lipgloss.Color("#4dd8f0")).Bold(true)
	stGold   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffd166")).Bold(true)
	stGreen  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8de3b6"))
	stSelect = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffd166")).Bold(true)
	stMuted  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b9bb0"))
	stBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#303c4e")).Padding(0, 1)
)

func newModel() *model {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		loc = time.UTC
	}
	return &model{
		loc:     loc,
		at:      time.Date(2026, 6, 12, 15, 27, 0, 0, loc),
		playing: true,
		width:   100,
		height:  30,
	}
}

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd { return tick() }

// bodies returns the Sun, Moon and five planets with their ecliptic places at the model's instant.
func (m *model) bodies() []body {
	out := []body{
		{"Sun", "☉", astro.SunEcliptic(m.at)},
		{"Moon", "☽", astro.MoonEcliptic(m.at)},
	}
	glyphs := map[astro.PlanetName]string{astro.Mercury: "☿", astro.Venus: "♀", astro.Mars: "♂", astro.Jupiter: "♃", astro.Saturn: "♄"}
	for _, name := range []astro.PlanetName{astro.Mercury, astro.Venus, astro.Mars, astro.Jupiter, astro.Saturn} {
		if e, err := astro.PlanetEcliptic(name, m.at); err == nil {
			out = append(out, body{string(name), glyphs[name], e})
		}
	}
	return out
}

// offset returns how far the band's zero lies from the March equinox: the ayanamsa under the
// sidereal scheme, and nothing otherwise.
func (m *model) offset() float64 {
	if m.scheme != sidereal {
		return 0
	}
	off, err := ayanamsas[m.ayanamsa].Offset(m.at)
	if err != nil {
		return 0
	}
	return off
}

// label names the place of e under the model's scheme.
func (m *model) label(e astro.Ecliptic) string {
	switch m.scheme {
	case sidereal:
		if s, err := e.SiderealSign(ayanamsas[m.ayanamsa], m.at); err == nil {
			return fmt.Sprintf("%s %4.1f°", s.Name, s.Degrees)
		}
		return "?"
	case constellations:
		return m.boundaries.Constellation(e, m.at).Name
	}
	s := e.TropicalSign()
	return fmt.Sprintf("%s %4.1f°", s.Name, s.Degrees)
}

// bandRows draws the ecliptic as three rows: the names of the divisions, a ruler with a tick where
// each division starts, and the bodies at their longitudes (a second row takes a body whose
// cell is already filled).
func (m *model) bandRows(bodies []body) []string {
	const per = 360.0 / bandCells
	off := m.offset()
	names := make([]string, bandCells)
	for i := range names {
		// The division holding the middle of cell i, as a three-letter name.
		lon := (float64(i)+0.5)*per + off
		switch m.scheme {
		case constellations:
			names[i] = m.boundaries.Constellation(astro.Ecliptic{Longitude: lon}, m.at).Abbr
		default:
			names[i] = signAbbr[astro.SignAt(lon-off).Index] // the band's cells are too few for glyphs' uncertain widths
		}
	}
	label := []rune(strings.Repeat(" ", bandCells))
	ruler := []rune(strings.Repeat("─", bandCells))
	for i := range bandCells {
		if i > 0 && names[i] == names[i-1] {
			continue
		}
		ruler[i] = '┼'
		// Write the name if the division is wide enough to hold it.
		run := 1
		for i+run < bandCells && names[i+run] == names[i] {
			run++
		}
		if run >= 4 {
			copy(label[i+1:], []rune(names[i]))
		}
	}
	rows := [2][]rune{[]rune(strings.Repeat(" ", bandCells)), []rune(strings.Repeat(" ", bandCells))}
	for _, b := range bodies {
		lon := b.place.Longitude - off
		for lon < 0 {
			lon += 360
		}
		cell := int(lon/per) % bandCells
		row := 0
		if rows[0][cell] != ' ' {
			row = 1
		}
		rows[row][cell] = []rune(b.glyph)[0]
	}
	return []string{
		stMuted.Render(string(label)),
		stCyan.Render(string(ruler)),
		stGold.Render(string(rows[0])),
		stGold.Render(string(rows[1])),
	}
}

// aspect is two bodies at one of the named angles.
type aspect struct {
	a, b        body
	glyph, name string
	orb         float64 // degrees from exact
}

// aspects returns the named angles between each pair of bodies, the closest to exact first.
// An aspect is the same in every zodiac: it depends only on the difference of two longitudes.
func aspects(bodies []body) []aspect {
	var out []aspect
	for i, a := range bodies {
		for _, b := range bodies[i+1:] {
			sep := math.Abs(a.place.Longitude - b.place.Longitude)
			if sep > 180 {
				sep = 360 - sep
			}
			for _, k := range aspectKinds {
				if orb := math.Abs(sep - k.angle); orb <= k.orb {
					out = append(out, aspect{a, b, k.glyph, k.name, orb})
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].orb < out[j].orb })
	return out
}

// divisionName names the division of the model's scheme that holds scheme longitude lon (degrees
// from the scheme's own zero): a constellation's abbreviation, or a sign's abbreviation or glyph.
func (m *model) divisionName(lon, off float64) string {
	if m.scheme == constellations {
		return m.boundaries.Constellation(astro.Ecliptic{Longitude: lon + off}, m.at).Abbr
	}
	i := astro.SignAt(lon).Index
	if m.symbols {
		return signGlyphs[i]
	}
	return signAbbr[i]
}

// wheel draws the zodiac as a chart wheel, wheelH rows of wheelW cells: the ecliptic as a ring,
// 0° of the scheme at the left and longitude increasing counter-clockwise as charts are drawn,
// with a tick and a name for each division, a diamond at each equinox and solstice, the bodies
// inside the ring at their longitudes, and the Earth at the center.
func (m *model) wheel(bodies []body) []string {
	type cell struct {
		s     string
		style lipgloss.Style
		taken bool // the right half of a two-cell glyph
	}
	grid := make([][]cell, wheelH)
	for y := range grid {
		grid[y] = make([]cell, wheelW)
	}
	cx, cy := wheelW/2, wheelH/2
	at := func(lon, frac float64) (int, int) {
		return cx - int(math.Round(wheelRX*frac*cosd(lon))), cy + int(math.Round(wheelRY*frac*sind(lon)))
	}
	free := func(x, y, w int) bool {
		for i := range w {
			if x+i >= wheelW || grid[y][x+i].s != "" || grid[y][x+i].taken {
				return false
			}
		}
		return true
	}
	put := func(x, y int, s string, style lipgloss.Style) {
		w := lipgloss.Width(s)
		x = max(0, min(wheelW-w, x))
		for i := range w {
			grid[y][x+i] = cell{taken: i > 0}
		}
		grid[y][x] = cell{s: s, style: style}
	}

	off := m.offset()
	names := make([]string, 360)
	for d := range names {
		names[d] = m.divisionName(float64(d)+0.5, off)
	}
	for d := range 360 {
		x, y := at(float64(d), 1)
		put(x, y, "·", stMuted)
	}
	for d := range 360 {
		if names[d] == names[(d+359)%360] {
			continue
		}
		x, y := at(float64(d), 1)
		put(x, y, "┼", stCyan)
		run := 1
		for run < 360 && names[(d+run)%360] == names[d] {
			run++
		}
		if run >= 12 { // too narrow a division has no room for its name
			w := lipgloss.Width(names[d])
			x, y := at(float64(d)+float64(run)/2, 0.82)
			x -= w / 2
			if x >= 0 && free(x, y, w) {
				put(x, y, names[d], stMuted)
			}
		}
	}
	for _, tropicalLon := range []float64{0, 90, 180, 270} {
		x, y := at(tropicalLon-off, 1)
		put(x, y, "◆", stGreen)
	}
	put(cx, cy, "⊕", stMuted)
	for _, b := range bodies {
		style := stGold
		if b.name == m.selected {
			style = stSelect.Reverse(true)
		}
		// Step inward, then outward, from the usual radius until a cell is free.
		for _, frac := range []float64{0.58, 0.44, 0.3, 0.7, 0.16} {
			x, y := at(b.place.Longitude-off, frac)
			if free(x, y, 1) {
				put(x, y, b.glyph, style)
				break
			}
		}
	}

	rows := make([]string, wheelH)
	for y, line := range grid {
		var sb strings.Builder
		for _, c := range line {
			switch {
			case c.taken:
			case c.s == "":
				sb.WriteByte(' ')
			default:
				sb.WriteString(c.style.Render(c.s))
			}
		}
		rows[y] = sb.String()
	}
	return rows
}

func sind(x float64) float64 { return math.Sin(x * math.Pi / 180) }
func cosd(x float64) float64 { return math.Cos(x * math.Pi / 180) }

// until formats the time from the model's instant to t as days and hours.
func (m *model) until(t time.Time) string {
	d := t.Sub(m.at)
	if d < 0 {
		return "passed"
	}
	return fmt.Sprintf("in %dd %02dh", int(d.Hours())/24, int(d.Hours())%24)
}

// nextSeason returns the first equinox or solstice after the model's instant.
func (m *model) nextSeason() (astro.Season, bool) {
	for _, year := range []int{m.at.UTC().Year(), m.at.UTC().Year() + 1} {
		seasons, err := astro.Seasons(year)
		if err != nil {
			return astro.Season{}, false
		}
		for _, s := range seasons {
			if s.Time.After(m.at) {
				return s, true
			}
		}
	}
	return astro.Season{}, false
}

// layout is where the clickable blocks of the rendered view sit, as 0-based terminal rows.
type layout struct {
	bandTop, bandBottom int // the ecliptic band or wheel: clicking it cycles the scheme
	bandRight           int // the first column right of the wheel; 0 when the band spans the width
	tableHeader         int // the body table's header; body rows follow it
	tableLeft           int // the body table's first column
	bodies              int // how many body rows there are
}

func (m *model) cycleScheme() {
	m.scheme = (m.scheme + 1) % numSchemes
	if m.scheme == constellations && m.boundaries == nil {
		m.scheme = tropical
	}
}

// stepSelection moves the selected body by d rows, starting from the first (or last) row when
// nothing is selected, and wrapping.
func (m *model) stepSelection(d int) {
	bodies := m.bodies()
	at := -1
	for i, b := range bodies {
		if b.name == m.selected {
			at = i
		}
	}
	switch {
	case at < 0 && d > 0:
		at = 0
	case at < 0:
		at = len(bodies) - 1
	default:
		at = (at + d + len(bodies)) % len(bodies)
	}
	m.selected = bodies[at].name
}

func (m *model) handleMouse(msg tea.MouseMsg) {
	ev := msg.Mouse()
	_, lay := m.render()
	switch v := msg.(type) {
	case tea.MouseWheelMsg:
		switch v.Button {
		case tea.MouseWheelUp, tea.MouseWheelLeft:
			m.at = m.at.AddDate(0, 0, -1)
		case tea.MouseWheelDown, tea.MouseWheelRight:
			m.at = m.at.AddDate(0, 0, 1)
		}
	case tea.MouseClickMsg:
		if v.Button == tea.MouseRight || (v.Button == tea.MouseLeft && ev.Y == 0) {
			m.playing = !m.playing
			m.lastTick = time.Time{}
			return
		}
		if v.Button != tea.MouseLeft {
			return
		}
		if ev.Y >= lay.bandTop && ev.Y <= lay.bandBottom && (lay.bandRight == 0 || ev.X < lay.bandRight) {
			m.cycleScheme()
			return
		}
		if row := ev.Y - (lay.tableHeader + 1); row >= 0 && row < lay.bodies && ev.X >= lay.tableLeft {
			name := m.bodies()[row].name
			if m.selected == name {
				m.selected = ""
			} else {
				m.selected = name
			}
		}
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		if demohelp.Quit(v) {
			return m, tea.Quit
		}
		switch v.String() {
		case " ", "space":
			m.playing = !m.playing
			m.lastTick = time.Time{}
		case "esc", "escape":
			m.selected = ""
		case "tab", "down", "j":
			m.stepSelection(1)
		case "shift+tab", "up", "k":
			m.stepSelection(-1)
		case ".", "right":
			m.at = m.at.AddDate(0, 0, 1)
		case ",", "left":
			m.at = m.at.AddDate(0, 0, -1)
		case "]":
			m.at = m.at.AddDate(0, 1, 0)
		case "[":
			m.at = m.at.AddDate(0, -1, 0)
		case "z":
			m.cycleScheme()
		case "g":
			m.band = !m.band
		case "s":
			m.symbols = !m.symbols
		case "a":
			m.ayanamsa = (m.ayanamsa + 1) % len(ayanamsas)
			m.scheme = sidereal
		case "n":
			if s, ok := m.nextSeason(); ok {
				m.at = s.Time
				m.playing = false
				m.lastTick = time.Time{}
			}
		case "m":
			if p, err := astro.MoonPhases(m.at.Add(time.Second), m.at.AddDate(0, 0, 9)); err == nil && len(p) > 0 {
				m.at = p[0].Time
				m.playing = false
				m.lastTick = time.Time{}
			}
		}
	case tea.MouseMsg:
		m.handleMouse(v)
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case tickMsg:
		now := time.Time(v)
		if m.playing {
			if !m.lastTick.IsZero() {
				dt := min(now.Sub(m.lastTick), 250*time.Millisecond)
				m.at = m.at.Add(time.Duration(dt.Seconds() * float64(simSpeed)))
			}
			m.lastTick = now
		}
		return m, tick()
	}
	return m, nil
}

// Help lists the main keys. The browser's action bar carries the whole list, with the summary, in
// one message of at most 2048 bytes (about 150 an entry), so it stops at twelve: the arrow keys
// and j/k, [ for a month back, and esc to clear the selection work but are not listed.
func (m *model) Help() []key.Binding {
	playLabel := "Pause"
	if !m.playing {
		playLabel = "Play"
	}
	return []key.Binding{
		demohelp.Key(playLabel, "space"),
		demohelp.Key("+1 day", "."),
		demohelp.Key("-1 day", ","),
		demohelp.Key("+1 month", "]"),
		demohelp.Key("Select", "tab"),
		demohelp.Key("Zodiac", "z"),
		demohelp.Key("View", "g"),
		demohelp.Key("Symbols", "s"),
		demohelp.Key("Ayanamsa", "a"),
		demohelp.Key("Next season", "n"),
		demohelp.Key("Next phase", "m"),
		demohelp.Key("Quit", "q", "ctrl+c"),
	}
}

// schemeTitle names the scheme in use, with the ayanamsa when it is the sidereal one.
func (m *model) schemeTitle() string {
	if m.scheme == sidereal {
		return "sidereal-" + ayanamsas[m.ayanamsa].String()
	}
	return schemeNames[m.scheme]
}

func (m *model) Summary() string {
	mode := "PLAYING"
	if !m.playing {
		mode = "PAUSED"
	}
	view := "wheel"
	if m.band {
		view = "band"
	}
	base := fmt.Sprintf("Zodiac [%s]: zodiac=%s view=%s sun=%s", mode, m.schemeTitle(), view, strings.Fields(m.label(astro.SunEcliptic(m.at)))[0])
	if m.selected != "" {
		return base + " sel=" + m.selected
	}
	return base
}

func (m *model) View() tea.View {
	content, _ := m.render()
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// render returns the view's content and the rows its clickable blocks occupy.
func (m *model) render() (string, layout) {
	if m.band {
		return m.renderBand()
	}
	return m.renderWheel()
}

// header returns the title line and the line naming the zodiac in use.
func (m *model) header() (head, zodiac string) {
	local := m.at.In(m.loc)
	head = stHead.Render("ntalmanac · Zodiac, Seasons & Moon Almanac") + "  " +
		stCyan.Render(fmt.Sprintf("%s  (%s)", local.Format("2006-01-02 15:04 MST"), m.at.UTC().Format("15:04 UTC")))
	explain := map[scheme]string{
		tropical:       "tropical: twelve equal signs from the March equinox (Western astrology)",
		constellations: "constellations: the IAU's boundaries, thirteen on the Sun's path",
	}[m.scheme]
	if m.scheme == sidereal {
		explain = fmt.Sprintf("sidereal (%s, %.2f° behind tropical): twelve equal signs fixed to the stars", ayanamsas[m.ayanamsa], m.offset())
	}
	return head, stGold.Render("Zodiac · "+explain) + stMuted.Render("  (z: change)")
}

// detail returns the last line: the selected body's sign in every scheme, or the keys.
func (m *model) detail(bodies []body) string {
	for _, b := range bodies {
		if b.name != m.selected {
			continue
		}
		var offs []string
		for _, a := range ayanamsas {
			if s, err := b.place.SiderealSign(a, m.at); err == nil {
				offs = append(offs, fmt.Sprintf("%s %s %.1f°", a, s.Name, s.Degrees))
			}
		}
		if m.boundaries != nil {
			c := m.boundaries.Constellation(b.place, m.at)
			offs = append(offs, fmt.Sprintf("in %s (%s)", c.Name, c.Abbr))
		}
		return stSelect.Render(fmt.Sprintf("%s: tropical %s · %s", b.name, m.labelTropical(b.place), strings.Join(offs, " · ")))
	}
	return stMuted.Render("z: zodiac · a: ayanamsa · g: view · s: symbols · tab: select · , . day · [ ] month · n: season · m: phase")
}

// renderWheel draws the chart wheel with the bodies, their aspects and the coming events beside it.
func (m *model) renderWheel() (string, layout) {
	w := max(76, m.width)
	clock := func(t time.Time) string { return t.In(m.loc).Format("Jan _2 15:04") }
	bodies := m.bodies()
	head, zodiac := m.header()

	side := []string{stCyan.Render(fmt.Sprintf("  %-9s %9s   %s", "Body", "Longitude", schemeNames[m.scheme]))}
	for _, b := range bodies {
		prefix := "  "
		if b.name == m.selected {
			prefix = "▸ "
		}
		row := fmt.Sprintf("%s%s %-7s %8.2f°   %s", prefix, b.glyph, b.name, b.place.Longitude, m.label(b.place))
		if b.name == m.selected {
			row = stSelect.Render(row)
		}
		side = append(side, row)
	}
	side = append(side, "", stGold.Render("Aspects")+stMuted.Render("  ☌ 0°  ⚹ 60°  □ 90°  △ 120°  ☍ 180°"))
	asp := aspects(bodies)
	for i := range 5 {
		line := ""
		if i < len(asp) {
			a := asp[i]
			line = fmt.Sprintf("  %s %s %s  %-8s %-8s %s, %.1f° off", a.a.glyph, a.glyph, a.b.glyph, a.a.name, a.b.name, a.name, a.orb)
			if a.a.name == m.selected || a.b.name == m.selected {
				line = stSelect.Render(line)
			}
		} else if i == 0 {
			line = stMuted.Render("  none within orb")
		}
		side = append(side, line)
	}
	side = append(side, "")
	if s, ok := m.nextSeason(); ok {
		side = append(side, stGreen.Render(fmt.Sprintf("◆ %s %s (%s)", s.Kind, clock(s.Time), m.until(s.Time))))
	}
	phase := astro.MoonPhase(m.at)
	side = append(side, stGold.Render(fmt.Sprintf("☽ %s, %.0f%% lit, %.0f km", phase.Name, phase.Illumination*100, astro.MoonDistance(m.at))))
	if phases, err := astro.MoonPhases(m.at, m.at.AddDate(0, 0, 9)); err == nil && len(phases) > 0 {
		side = append(side, fmt.Sprintf("  next %s %s", phases[0].Name, clock(phases[0].Time)))
	}
	if apsides, err := astro.MoonApsides(m.at, m.at.AddDate(0, 0, 16)); err == nil && len(apsides) > 0 {
		side = append(side, fmt.Sprintf("  next %s %s at %.0f km", apsides[0].Kind, clock(apsides[0].Time), apsides[0].DistanceKm))
	}

	wheel := m.wheel(bodies)
	sideW := lipgloss.NewStyle().MaxWidth(max(20, w-wheelW-2))
	lines := make([]string, wheelH)
	for y := range lines {
		lines[y] = wheel[y]
		if y < len(side) && side[y] != "" {
			lines[y] += "  " + sideW.Render(side[y])
		}
	}

	clip := lipgloss.NewStyle().MaxWidth(w)
	blocks := []string{clip.Render(head), clip.Render(zodiac), strings.Join(lines, "\n"), clip.Render(m.detail(bodies))}
	lay := layout{bandTop: 2, bandBottom: 2 + wheelH - 1, bandRight: wheelW, tableHeader: 2, tableLeft: wheelW + 2, bodies: len(bodies)}
	return strings.Join(blocks, "\n"), lay
}

// renderBand draws the flat band with the full table and the year's events below it.
func (m *model) renderBand() (string, layout) {
	w := max(76, m.width)
	clock := func(t time.Time) string { return t.In(m.loc).Format("Jan _2 15:04") }
	bodies := m.bodies()
	head, zodiac := m.header()
	bandBlock := strings.Join(m.bandRows(bodies), "\n")

	heading := fmt.Sprintf("  %-9s %9s %9s   %-18s %-18s", "Body", "Longitude", "Latitude", "Tropical", "Sidereal")
	if m.boundaries != nil {
		heading += " Constellation"
	}
	tLines := []string{stCyan.Render(heading)}
	for _, b := range bodies {
		trop := b.place.TropicalSign()
		sid, _ := b.place.SiderealSign(ayanamsas[m.ayanamsa], m.at)
		prefix := "  "
		if b.name == m.selected {
			prefix = "▸ "
		}
		row := fmt.Sprintf("%s%s %-7s %8.2f° %+8.2f°   %-18s %-18s", prefix, b.glyph, b.name, b.place.Longitude, b.place.Latitude,
			fmt.Sprintf("%s %4.1f°", trop.Name, trop.Degrees), fmt.Sprintf("%s %4.1f°", sid.Name, sid.Degrees))
		if m.boundaries != nil {
			row += " " + m.boundaries.Constellation(b.place, m.at).Name
		}
		if b.name == m.selected {
			row = stSelect.Render(row)
		}
		tLines = append(tLines, row)
	}

	// The year's seasons, and the Moon's coming phases and apsides.
	var eLines []string
	if seasons, err := astro.Seasons(m.at.UTC().Year()); err == nil {
		var parts []string
		for _, s := range seasons {
			part := fmt.Sprintf("%s %s", s.Kind, clock(s.Time))
			if s.Time.After(m.at) {
				part = stGreen.Render(part + " (" + m.until(s.Time) + ")")
			} else {
				part = stMuted.Render(part)
			}
			parts = append(parts, part)
		}
		eLines = append(eLines, stGold.Render(fmt.Sprintf("Seasons %d", m.at.UTC().Year())), "  "+strings.Join(parts[:2], "   "), "  "+strings.Join(parts[2:], "   "))
	}
	phase := astro.MoonPhase(m.at)
	eLines = append(eLines, stGold.Render(fmt.Sprintf("Moon: %s, %.0f%% lit, %.0f km away", phase.Name, phase.Illumination*100, astro.MoonDistance(m.at))))
	if phases, err := astro.MoonPhases(m.at, m.at.AddDate(0, 0, 30)); err == nil {
		var parts []string
		for i, p := range phases {
			if i == 4 {
				break
			}
			parts = append(parts, fmt.Sprintf("%s %s", p.Name, clock(p.Time)))
		}
		for len(parts) > 0 { // two to a line, so the box does not wrap them
			n := min(2, len(parts))
			eLines = append(eLines, "  "+strings.Join(parts[:n], "   "))
			parts = parts[n:]
		}
	}
	if apsides, err := astro.MoonApsides(m.at, m.at.AddDate(0, 0, 30)); err == nil {
		var parts []string
		for i, a := range apsides {
			if i == 2 {
				break
			}
			parts = append(parts, fmt.Sprintf("%s %s at %.0f km", a.Kind, clock(a.Time), a.DistanceKm))
		}
		eLines = append(eLines, "  "+strings.Join(parts, "   "))
	}

	clip := lipgloss.NewStyle().MaxWidth(w)
	blocks := []string{
		clip.Render(head),
		clip.Render(zodiac),
		clip.Render(bandBlock),
		clip.Render(strings.Join(tLines, "\n")),
		stBorder.Width(max(40, w-2)).Render(strings.Join(eLines, "\n")),
		clip.Render(m.detail(bodies)),
	}
	var lay layout
	lay.bandTop = 2
	lay.bandBottom = lay.bandTop + lipgloss.Height(blocks[2]) - 1
	lay.tableHeader = lay.bandBottom + 1
	lay.bodies = len(bodies)
	return strings.Join(blocks, "\n"), lay
}

func (m *model) labelTropical(e astro.Ecliptic) string {
	s := e.TropicalSign()
	return fmt.Sprintf("%s %.1f°", s.Name, s.Degrees)
}

func main() {
	path := flag.String("boundaries", "", "optional local CDS VI/42 data.dat for IAU lookup")
	flag.Parse()
	m := newModel()
	if *path != "" {
		data, err := os.ReadFile(*path)
		if err == nil {
			m.boundaries, err = astro.ParseConstellationTable(data)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := demohelp.Run(m); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
