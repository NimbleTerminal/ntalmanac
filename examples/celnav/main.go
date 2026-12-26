// Copyright (c) 2026 Neomantra Corp.

// Command celnav is a coastal sextant-sight and nautical almanac workbench
// combining NOAA harbor tides (ntalmanac/tide) with Aries GHA, the Moon, navigational
// planets, and 3-star fix geometry (ntalmanac/astro). Beside its tables it draws the fix in 3D
// with ntcharts3d: the circles of equal altitude on the Earth, or the sky around the observer.
package main

import (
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
	"github.com/NimbleMarkets/ntcharts3d"
	zone "github.com/lrstanley/bubblezone/v2"
	nt3dmath "nimbleterminal.dev/nt3d/math"
	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/examples/internal/demohelp"
	"nimbleterminal.dev/ntalmanac/tide"
	"nimbleterminal.dev/ntalmanac/tide/noaa"
)

const (
	tickEvery = time.Second / 10
	simSpeed  = time.Minute // 1 almanac minute per real second

	panelW   = 50 // the tables beside the chart
	bodyRows = 6  // the Moon and planet table: a header and five bodies
)

var filterNames = []string{"sextant", "horizon", "all58"}

// view is which 3D graphic stands beside the tables.
type view int

const (
	viewGlobe  view = iota // the Earth, with the fix's circles of equal altitude
	viewSphere             // the sky around the observer, with the fix's sight lines
	numViews
)

var viewNames = [numViews]string{"globe", "sphere"}

// chartKey is what the 3D chart was last built from; it is rebuilt when any of it changes.
type chartKey struct {
	view     view
	earth    earthStyle
	minute   int64
	selected string
}

type tickMsg time.Time

type navSight struct {
	star astro.Star
	gha  float64
	dec  float64
	pos  astro.Position
}

type model struct {
	station      *tide.Station
	loc          *time.Location
	at           time.Time
	now          func() time.Time // the wall clock, for the n key
	playing      bool
	lastTick     time.Time
	filterIdx    int
	scroll       int
	selectedStar string
	hover        string // what the pointer is over in the chart, or ""

	view     view
	earth    earthStyle // what the globe's surface shows
	chart    *ntcharts3d.Model
	zones    *zone.Manager
	built    chartKey
	hasBuilt bool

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

// newModel returns the workbench at Stamford Harbor (NOAA 8469198) from the embedded pack, or the
// error loading it.
func newModel() (*model, error) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		loc = time.UTC
	}
	st, err := noaa.Station("8469198")
	if err != nil {
		return nil, err
	}
	day := time.Date(2026, 6, 12, 12, 0, 0, 0, loc)
	ev := astro.SunEvents(day, loc, st.Lat, st.Lon)
	start := ev.CivilDusk
	if start.IsZero() {
		start = time.Date(2026, 6, 12, 21, 0, 0, 0, loc)
	}
	zones := zone.New()
	hidden := ntcharts3d.Axis{Hidden: true}
	m := &model{
		station: st,
		loc:     loc,
		at:      start,
		now:     time.Now,
		playing: true,
		width:   100,
		height:  30,
		zones:   zones,
	}
	cols, rows := m.chartSize()
	m.chart = ntcharts3d.New(cols, rows,
		ntcharts3d.WithZoneManager(zones),
		ntcharts3d.WithBackground(chartBackground),
		ntcharts3d.WithAxes(ntcharts3d.Axes{X: hidden, Y: hidden, Z: hidden}),
		// The chart rings what the pointer is over and reports it in a HoverMsg; its name goes
		// under the chart in the terminal's own type, where it can wrap, and not inside the
		// picture in the chart's bitmap font.
		ntcharts3d.WithEmphasis(ntcharts3d.Emphasis{}),
		// The workbench has its own header and caption, so the chart is the plot alone.
		ntcharts3d.WithChrome(ntcharts3d.Chrome{HideTitle: true, HideFooter: true}),
		// Only these keys are the chart's; the rest of the keyboard is the workbench's, which also
		// takes the zoom keys before the chart sees them (see zoomTo).
		ntcharts3d.WithKeyMap(ntcharts3d.KeyMap{
			OrbitLeft: []string{"left"}, OrbitRight: []string{"right"}, OrbitUp: []string{"up"}, OrbitDown: []string{"down"},
			ZoomIn: []string{"+", "="}, ZoomOut: []string{"-", "_"}, ToggleProjection: []string{"o"},
		}))
	return m, nil
}

// close releases the chart's renderer and mouse zones; call it after the program has exited.
func (m *model) close() {
	_ = m.chart.Close()
	m.zones.Close()
}

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd { return tea.Batch(tick(), m.chart.Init(), m.rebuildChart()) }

// splitRows is how many rows the chart and the tables beside it share: what is left under the
// header and the almanac box and above the two lines that follow.
func (m *model) splitRows() int {
	return max(bodyRows+6, m.height-1-lipgloss.Height(m.almanacBox())-2)
}

// captionRows is how many rows under the chart say what it shows or what the pointer is over.
const captionRows = 2

// starRows is how many rows of the star table fit under the Moon and planet table.
func (m *model) starRows() int { return m.splitRows() - bodyRows - 2 }

// chartSize is the size of the chart: the width left of the tables, and the rows it shares with
// them less the caption under it.
func (m *model) chartSize() (cols, rows int) {
	return max(20, max(76, m.width)-panelW-2), m.splitRows() - captionRows
}

// rebuildChart refills the 3D chart when the view, the minute or the selection has changed, and
// points the camera at the scene when the view has.
func (m *model) rebuildChart() tea.Cmd {
	key := chartKey{m.view, m.earth, m.at.Unix() / 60, m.selectedStar}
	if m.hasBuilt && key == m.built {
		return nil
	}
	newView := !m.hasBuilt || key.view != m.built.view
	m.built, m.hasBuilt = key, true
	_, triad, all := m.computeSights()
	var cmds []tea.Cmd
	if newView {
		cmds = append(cmds, m.chart.Clear())
		cam := ntcharts3d.DefaultCamera()
		cam.Distance = 2.5
		if m.view == viewGlobe {
			cam.Alpha, cam.Beta = 30, m.station.Lon // the observer's side of the Earth
		} else {
			cam.Alpha, cam.Beta = 28, -150 // from the south-west, so the meridian arches across the view
			cam.Target.Z = 0.3
		}
		cmds = append(cmds, m.chart.SetCamera(cam))
	}
	// The setters only schedule a frame; the commands they return are what draw it.
	if m.view == viewGlobe {
		cmds = append(cmds, buildGlobe(m.chart, m.earth, m.station.Lat, m.station.Lon, m.at, triad, all, m.selectedStar)...)
	} else {
		cmds = append(cmds, buildSphere(m.chart, m.station.Lat, m.station.Lon, m.at, triad, all, m.selectedStar)...)
	}
	return tea.Batch(cmds...)
}

func azSeparation(a, b float64) float64 {
	d := math.Mod(math.Abs(a-b), 360)
	if d > 180 {
		return 360 - d
	}
	return d
}

// bestThreeStarFix selects the strongest 3-star sight triangle in the classic
// 15°..65° sextant altitude band, rewarding ~120° azimuth spacing and bright magnitudes.
func bestThreeStarFix(sights []navSight) [3]navSight {
	var cand []navSight
	for _, s := range sights {
		if s.pos.Altitude >= 15 && s.pos.Altitude <= 65 {
			cand = append(cand, s)
		}
	}
	if len(cand) < 3 {
		return [3]navSight{}
	}
	bestScore := -1e9
	var best [3]navSight
	for i := 0; i < len(cand); i++ {
		for j := i + 1; j < len(cand); j++ {
			for k := j + 1; k < len(cand); k++ {
				d1 := azSeparation(cand[i].pos.Azimuth, cand[j].pos.Azimuth)
				d2 := azSeparation(cand[j].pos.Azimuth, cand[k].pos.Azimuth)
				d3 := azSeparation(cand[k].pos.Azimuth, cand[i].pos.Azimuth)
				minSep := min(d1, min(d2, d3))
				magSum := cand[i].star.Vmag + cand[j].star.Vmag + cand[k].star.Vmag
				score := minSep - 4.0*magSum
				if score > bestScore {
					bestScore = score
					best = [3]navSight{cand[i], cand[j], cand[k]}
				}
			}
		}
	}
	return best
}

func (m *model) computeSights() (filtered []navSight, triad [3]navSight, all []navSight) {
	allNav := astro.NavigationalStars()
	all = make([]navSight, 0, len(allNav))
	frame := astro.NewStarFrame(m.at, m.station.Lat, m.station.Lon)
	for _, s := range allNav {
		_, dec, gha := astro.StarEquatorial(s, m.at)
		pos := frame.Position(s)
		all = append(all, navSight{star: s, gha: gha, dec: dec, pos: pos})
	}
	triad = bestThreeStarFix(all)

	for _, ns := range all {
		switch m.filterIdx {
		case 0: // sextant band 15°..65°
			if ns.pos.Altitude >= 15 && ns.pos.Altitude <= 65 {
				filtered = append(filtered, ns)
			}
		case 1: // all above horizon
			if ns.pos.Altitude > 0 {
				filtered = append(filtered, ns)
			}
		default: // all 58
			filtered = append(filtered, ns)
		}
	}
	if m.filterIdx != 2 {
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].star.Vmag < filtered[j].star.Vmag })
	}
	return filtered, triad, all
}

// layout is where the clickable blocks of the rendered view sit, as 0-based terminal rows and
// columns. The almanac box wraps to more lines on a narrow terminal, so the rows come from the
// rendered blocks and are never assumed.
type layout struct {
	boxTop, boxBottom int // first and last row of the bordered almanac box
	tableLeft         int // the first column of the tables, right of the chart
	starHeader        int // the navigational stars header; star rows follow it
}

func (m *model) togglePlay() {
	m.playing = !m.playing
	m.lastTick = time.Time{}
}

// handleMouse handles the mouse outside the chart, which takes its own drags, to orbit, and
// clicks, to select a star.
func (m *model) handleMouse(msg tea.MouseMsg) {
	ev := msg.Mouse()
	sights, _, _ := m.computeSights()
	_, lay := m.render()
	rows := m.starRows()
	overTable := ev.X >= lay.tableLeft && ev.Y > lay.boxBottom

	switch v := msg.(type) {
	case tea.MouseWheelMsg:
		if !overTable {
			return
		}
		switch v.Button {
		case tea.MouseWheelUp:
			if v.Mod&tea.ModShift != 0 {
				m.at = m.at.Add(-10 * time.Minute)
			} else {
				m.scroll = max(0, m.scroll-2)
			}
		case tea.MouseWheelDown:
			if v.Mod&tea.ModShift != 0 {
				m.at = m.at.Add(10 * time.Minute)
			} else {
				m.scroll = min(max(0, len(sights)-rows), m.scroll+2)
			}
		case tea.MouseWheelLeft:
			m.at = m.at.Add(-10 * time.Minute)
		case tea.MouseWheelRight:
			m.at = m.at.Add(10 * time.Minute)
		}

	case tea.MouseClickMsg:
		if v.Button == tea.MouseRight && overTable || v.Button == tea.MouseLeft && ev.Y == 0 {
			m.togglePlay()
			return
		}
		if v.Button != tea.MouseLeft {
			return
		}
		// Clicking the almanac box jumps to evening civil dusk.
		if ev.Y >= lay.boxTop && ev.Y <= lay.boxBottom {
			sunEv := astro.SunEvents(m.at, m.loc, m.station.Lat, m.station.Lon)
			if !sunEv.CivilDusk.IsZero() {
				m.at = sunEv.CivilDusk
				m.playing = false
				m.lastTick = time.Time{}
			}
			return
		}
		if !overTable {
			return
		}
		// Clicking the navigational stars header cycles the filter.
		if ev.Y == lay.starHeader {
			m.filterIdx = (m.filterIdx + 1) % len(filterNames)
			m.scroll = 0
			return
		}
		// Clicking a star row selects/deselects that sight.
		if row := ev.Y - (lay.starHeader + 1); row >= 0 && row < rows {
			if idx := m.scroll + row; idx < len(sights) {
				m.selectStar(sights[idx].star.Name)
			}
		}
	}
}

// selectStar selects the named star, or clears the selection if it is the one selected.
func (m *model) selectStar(name string) {
	if m.selectedStar == name {
		m.selectedStar = ""
	} else {
		m.selectedStar = name
	}
}

// stepSelection moves the selected star by d rows of the filtered table, starting from the first
// visible row (or the last, going back) when none is selected, wrapping, and scrolling the table
// to keep the selection in view.
func (m *model) stepSelection(d int) {
	sights, _, _ := m.computeSights()
	if len(sights) == 0 {
		return
	}
	rows := m.starRows()
	at := -1
	for i, s := range sights {
		if s.star.Name == m.selectedStar {
			at = i
		}
	}
	switch {
	case at < 0 && d > 0:
		at = min(m.scroll, len(sights)-1)
	case at < 0:
		at = min(m.scroll+rows, len(sights)) - 1
	default:
		at = (at + d + len(sights)) % len(sights)
	}
	m.selectedStar = sights[at].star.Name
	if at < m.scroll {
		m.scroll = at
	} else if at >= m.scroll+rows {
		m.scroll = at - rows + 1
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	toChart := func() {
		_, cmd := m.chart.Update(msg)
		cmds = append(cmds, cmd)
	}
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		if demohelp.Quit(v) {
			// Dispose removes the chart's picture from the terminal before the program quits.
			return m, tea.Sequence(m.chart.Dispose(), tea.Quit)
		}
		switch v.String() {
		case " ", "space":
			m.togglePlay()
		case "esc", "escape":
			m.selectedStar = ""
		case "tab":
			m.stepSelection(1)
		case "shift+tab":
			m.stepSelection(-1)
		case "v":
			m.view = (m.view + 1) % numViews
		case "e":
			if m.view == viewGlobe {
				m.earth = (m.earth + 1) % numEarthStyles
			}
		case ".":
			m.at = m.at.Add(10 * time.Minute)
		case ",":
			m.at = m.at.Add(-10 * time.Minute)
		case "]":
			m.at = m.at.Add(time.Hour)
		case "[":
			m.at = m.at.Add(-time.Hour)
		case "n":
			m.at = m.now()
		case "t":
			ev := astro.SunEvents(m.at, m.loc, m.station.Lat, m.station.Lon)
			if !ev.CivilDusk.IsZero() {
				m.at = ev.CivilDusk
			}
		case "f":
			m.filterIdx = (m.filterIdx + 1) % len(filterNames)
			m.scroll = 0
		case "j":
			m.scroll++
		case "k":
			m.scroll = max(0, m.scroll-1)
		case "+", "=":
			cmds = append(cmds, m.zoom(keyZoom))
		case "-", "_":
			cmds = append(cmds, m.zoom(1/keyZoom))
		case "shift+left":
			cmds = append(cmds, m.pan(-1, 0))
		case "shift+right":
			cmds = append(cmds, m.pan(1, 0))
		case "shift+up":
			cmds = append(cmds, m.pan(0, -1))
		case "shift+down":
			cmds = append(cmds, m.pan(0, 1))
		case "o":
			// The other projection may keep the camera farther off: it backs away first, in the
			// projection it is in, and then the chart changes projection.
			other := ntcharts3d.Perspective
			if m.chart.Camera().Projection == ntcharts3d.Perspective {
				other = ntcharts3d.Orthographic
			}
			cmds = append(cmds, m.zoomTo(m.chart.Camera().Distance, m.minDistance(other)))
			toChart()
		default:
			toChart() // the arrows are bound in the chart's key map; it ignores the rest
		}
	case ntcharts3d.HoverMsg:
		// What the pointer is over in the chart, for the caption under it.
		if v.ModelID == m.chart.ID() {
			m.hover = v.Label
		}
	case ntcharts3d.PickMsg:
		// A click on a star in the chart selects it, as a click on its row does. Its label starts
		// with the star's name: "Vega: altitude …" or "Vega is overhead at …".
		name, _, _ := strings.Cut(v.Label, ":")
		name, _, _ = strings.Cut(name, " is overhead")
		if _, found := astro.StarByName(name); found && v.ModelID == m.chart.ID() {
			m.selectStar(name)
		}
	case tea.MouseMsg:
		m.handleMouse(v)
		if wheel, ok := v.(tea.MouseWheelMsg); ok {
			cmds = append(cmds, m.wheel(wheel)) // the chart is not shown the wheel: see zoomTo
		} else {
			toChart()
		}
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		cols, rows := m.chartSize()
		cmds = append(cmds, m.chart.SetSize(cols, rows))
	case tickMsg:
		now := time.Time(v)
		if m.playing {
			if !m.lastTick.IsZero() {
				dt := min(now.Sub(m.lastTick), 250*time.Millisecond)
				m.at = m.at.Add(time.Duration(dt.Seconds() * float64(simSpeed)))
			}
			m.lastTick = now
		}
		cmds = append(cmds, tick())
	default:
		toChart() // its own messages: terminal replies, frames it has rendered and presented
	}
	cmds = append(cmds, m.rebuildChart())
	return m, tea.Batch(cmds...)
}

// The chart's own zoom is a tenth of the camera's distance for each wheel event, which a
// trackpad sends many of in one stroke, and it stops only at 0.15 and 100: inside the globe, and
// far out of sight of it.
const (
	wheelZoom   = 0.97 // what one wheel event multiplies or divides the distance by
	keyZoom     = 0.9  // and one press of + or -
	maxDistance = 5.0
)

// minDistance is how near the camera may come, in a projection, to the middle of what it is
// looking at. A perspective camera cuts away whatever is nearer its eye than 0.3% of that distance
// (its near clipping plane), while an orthographic one holds its eye outside the scene and uses the
// distance for scale.
func (m *model) minDistance(p ntcharts3d.Projection) float64 {
	switch {
	case m.view == viewSphere:
		return 1.3 // the north tick ends 1.24 from the point the camera looks at
	case p == ntcharts3d.Perspective:
		return 1.2 // nearer than this the picture of the Earth is a blur
	default:
		return 1.05 // the observer's dot, the outermost mark on the globe, is at 1.012
	}
}

// zoomTo moves the camera to a distance, or as near to it as nearest and maxDistance allow. The
// wheel and the zoom keys come here and are not shown to the chart, which would take its own
// step past the limit and draw that before it could be brought back.
func (m *model) zoomTo(distance, nearest float64) tea.Cmd {
	now := m.chart.Camera().Distance
	if distance = min(max(distance, nearest), maxDistance); math.Abs(distance-now) < 1e-9 {
		return nil
	}
	return m.chart.Zoom(distance / now)
}

// zoom multiplies the camera's distance by factor, within the limits.
func (m *model) zoom(factor float64) tea.Cmd {
	c := m.chart.Camera()
	return m.zoomTo(c.Distance*factor, m.minDistance(c.Projection))
}

// panStep is how far one press of shift and an arrow slides the scene, as a part of the height of
// the view.
const panStep = 1.0 / 16

// pan slides the scene panStep to the right (dx) and down (dy) the screen, as a shift-drag that
// way does: the chart slides for the mouse alone, so the workbench gives it keys.
func (m *model) pan(dx, dy float64) tea.Cmd {
	cam := m.chart.Camera()
	// The camera looks at its target from elevation Alpha and azimuth Beta, with z up.
	a, b := rad(cam.Alpha), rad(cam.Beta)
	forward := nt3dmath.Vec3{X: float32(-math.Cos(a) * math.Cos(b)), Y: float32(-math.Cos(a) * math.Sin(b)), Z: float32(-math.Sin(a))}
	right := forward.Cross(nt3dmath.Vec3{Z: 1}).Normalize()
	up := right.Cross(forward)
	height := cam.Distance // of the view, at the target
	if cam.Projection == ntcharts3d.Perspective {
		height *= 2 * math.Tan(math.Pi/8)
	}
	step := float32(height * panStep)
	// The scene goes with the pointer, so the target goes against it across the screen.
	cam.Target = cam.Target.Add(right.Scale(-float32(dx) * step)).Add(up.Scale(float32(dy) * step))
	return m.chart.SetCamera(cam)
}

// wheel zooms the chart for a wheel event over it. A sideways wheel does nothing there.
func (m *model) wheel(msg tea.MouseWheelMsg) tea.Cmd {
	_, lay := m.render()
	cols, rows := m.chartSize()
	if msg.X < 0 || msg.X >= cols || msg.Y <= lay.boxBottom || msg.Y > lay.boxBottom+rows {
		return nil
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		return m.zoom(wheelZoom)
	case tea.MouseWheelDown:
		return m.zoom(1 / wheelZoom)
	}
	return nil
}

// Help lists the main keys. The browser's action bar carries the whole list, with the summary, in
// one message of at most 2048 bytes, so it stops at twelve: the arrow keys, alone and with shift,
// and + - o (the chart), k, and esc work but are not listed, and the globe view lists e (which
// only it uses) where the sky view lists j.
func (m *model) Help() []key.Binding {
	playLabel := "Pause"
	if !m.playing {
		playLabel = "Play"
	}
	eleventh := demohelp.Key("Scroll", "j")
	if m.view == viewGlobe {
		eleventh = demohelp.Key("Earth", "e")
	}
	return []key.Binding{
		demohelp.Key(playLabel, "space"),
		demohelp.Key("+10m", "."),
		demohelp.Key("-10m", ","),
		demohelp.Key("+1h", "]"),
		demohelp.Key("-1h", "["),
		demohelp.Key("Now", "n"),
		demohelp.Key("Civil dusk", "t"),
		demohelp.Key("Globe / sky", "v"),
		demohelp.Key("Select star", "tab"),
		demohelp.Key("Filter", "f"),
		eleventh,
		demohelp.Key("Quit", "q", "ctrl+c"),
	}
}

func (m *model) Summary() string {
	mode := "PLAYING"
	if !m.playing {
		mode = "PAUSED"
	}
	sun := astro.Sun(m.at, m.station.Lat, m.station.Lon)
	base := fmt.Sprintf("CelNav [%s]: view=%s filter=%s sun=%+.1fdeg", mode, viewNames[m.view], filterNames[m.filterIdx], sun.Altitude)
	if m.view == viewGlobe {
		base += " earth=" + earthNames[m.earth]
	}
	if m.selectedStar != "" {
		return base + " sel=" + m.selectedStar
	}
	return base
}

func (m *model) View() tea.View {
	content, _ := m.render()
	// Scan gives the chart its place on the screen, which it needs to read the mouse.
	v := tea.NewView(m.zones.Scan(content))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeAllMotion // the chart shows what the pointer is over
	return v
}

const (
	meanMoonKm = 384400.0
	// supermoonKm is the distance within which a Moon at least 95% lit is called a supermoon
	// here. The word has no official definition.
	supermoonKm = 361000.0
)

// thousands formats a distance in whole kilometers with thousands separators.
func thousands(km float64) string {
	s := fmt.Sprintf("%.0f", km)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// moonLine describes the Moon as an object: its phase, its distance and how large it looks, and
// its nearest perigee or apogee. A nearly full Moon near perigee is called a supermoon.
func (m *model) moonLine() string {
	phase := astro.MoonPhase(m.at)
	dist := astro.MoonDistance(m.at)
	size := (meanMoonKm/dist - 1) * 100
	wider := "wider"
	if size < 0 {
		wider, size = "narrower", -size
	}
	line := fmt.Sprintf("Moon: %s %.0f%%  ·  %s km (%.1f%% %s than average)", phase.Name, phase.Illumination*100, thousands(dist), size, wider)
	if apsides, err := astro.MoonApsides(m.at.AddDate(0, 0, -15), m.at.AddDate(0, 0, 15)); err == nil && len(apsides) > 0 {
		near := apsides[0]
		for _, a := range apsides {
			if a.Time.Sub(m.at).Abs() < near.Time.Sub(m.at).Abs() {
				near = a
			}
		}
		line += fmt.Sprintf("  ·  %s %s", near.Kind, near.Time.In(m.loc).Format("Jan _2 15:04"))
	}
	if phase.Illumination >= 0.95 && dist <= supermoonKm {
		line += "  ·  " + stGold.Render("SUPERMOON")
	}
	return line
}

// almanacBox returns the bordered box of the instant's tide, sidereal time, twilight, Sun and Moon.
func (m *model) almanacBox() string {
	ts, _ := m.station.State(m.at, tide.MLLW)
	mhwLevel, _ := m.station.Height(m.at, tide.MHW)
	gast := astro.SiderealTime(m.at)
	lst := astro.LocalSiderealTime(m.at, m.station.Lon)
	sun := astro.Sun(m.at, m.station.Lat, m.station.Lon)
	moon := astro.Moon(m.at, m.station.Lat, m.station.Lon)

	trend := "↓ falling"
	if ts.Rising {
		trend = "↑ rising"
	}
	horizonQuality := "dark horizon (night)"
	switch {
	case sun.Altitude > 0:
		horizonQuality = "daylight (sun sight only)"
	case sun.Altitude >= -6:
		horizonQuality = "civil twilight (bright stars + crisp horizon)"
	case sun.Altitude >= -12:
		horizonQuality = "PRIME SEXTANT TWILIGHT (stars + sea horizon)"
	case sun.Altitude >= -18:
		horizonQuality = "astronomical twilight (faint horizon)"
	}
	text := fmt.Sprintf(
		"Stamford %.2f°N %.2f°W  ·  Tide %+.2f m MLLW (%+.2f m MHW, %s)  ·  Aries %.2f°  LST %.2f°\n"+
			"Twilight: %s  ·  Sun %+5.1f° / %5.1f°  ·  Moon %+5.1f° / %5.1f°\n%s",
		m.station.Lat, -m.station.Lon, ts.Height, mhwLevel, trend, gast, lst,
		stGold.Render(horizonQuality), sun.Altitude, sun.Azimuth, moon.Altitude, moon.Azimuth, m.moonLine(),
	)
	return stBorder.Width(max(40, max(76, m.width)-2)).Render(text)
}

// tableRow formats one line of the tables beside the chart: a marker, a number, a name, and the
// body's Greenwich hour angle, declination, altitude and azimuth.
func tableRow(prefix, num, name string, gha, dec, alt, az float64) string {
	return fmt.Sprintf("%s%-4s%-15s %6.1f %+6.1f %+6.1f %6.1f", prefix, num, name, gha, dec, alt, az)
}

// render returns the view's content and where its clickable blocks are.
func (m *model) render() (string, layout) {
	w := max(76, m.width)
	local := m.at.In(m.loc)
	gast := astro.SiderealTime(m.at)

	head := stHead.Render("ntalmanac · Coastal Sextant & Nautical Almanac Workbench") + "  " +
		stCyan.Render(fmt.Sprintf("%s  (%s)", local.Format("2006-01-02 15:04:05 MST"), m.at.UTC().Format("15:04:05 UTC")))
	box := m.almanacBox()

	// The tables: the Moon and planets, then the navigational stars.
	sights, triad, allSights := m.computeSights()
	panel := []string{stGold.Render(fmt.Sprintf("  %-19s %6s %6s %6s %6s", "Body", "GHA", "Dec", "Hc", "Zn"))}
	bodyLine := func(name string, gha, dec float64, pos astro.Position) string {
		row := tableRow("  ", "", name, gha, dec, pos.Altitude, pos.Azimuth)
		switch {
		case pos.Altitude >= 10:
			return stGreen.Render(row) // a good sight
		case pos.Altitude <= 0:
			return stMuted.Render(row) // below the horizon
		}
		return row
	}
	moonGHA, moonDec := moonEquatorial(m.at)
	panel = append(panel, bodyLine("☽ Moon", moonGHA, moonDec, astro.Moon(m.at, m.station.Lat, m.station.Lon)))
	for _, p := range astro.Planets(m.at, m.station.Lat, m.station.Lon) {
		if p.Name != astro.Mercury {
			panel = append(panel, bodyLine(string(p.Name), p.GHA, p.Dec, p.Position))
		}
	}
	panel = append(panel, "")

	rows := m.starRows()
	m.scroll = max(0, min(m.scroll, len(sights)-rows))
	starHeader := len(panel)
	panel = append(panel, stCyan.Render(fmt.Sprintf("  %-19s %6s %6s %6s %6s", fmt.Sprintf("Stars: %s (%d)", filterNames[m.filterIdx], len(sights)), "GHA", "Dec", "Hc", "Zn")))
	for i := m.scroll; i < len(sights) && i < m.scroll+rows; i++ {
		ns := sights[i]
		num := fmt.Sprintf("#%d", ns.star.NavNumber)
		if ns.star.NavNumber == 0 {
			num = "Pol"
		}
		prefix := "  "
		if ns.star.Name == m.selectedStar {
			prefix = "▸ "
		}
		row := tableRow(prefix, num, ns.star.Name, ns.gha, ns.dec, ns.pos.Altitude, ns.pos.Azimuth)
		if ns.star.Name == m.selectedStar {
			row = stSelect.Render(row)
		}
		panel = append(panel, row)
	}

	// The fix, and a key to its colors in the chart.
	var names []string
	for i, s := range triad {
		if s.star.Name != "" {
			names = append(names, lipgloss.NewStyle().Foreground(lipgloss.Color(fmt.Sprintf("#%06x", triadColors[i]>>8))).Bold(true).
				Render(fmt.Sprintf("● %s (Hc %.1f° Zn %.0f°)", s.star.Name, s.pos.Altitude, s.pos.Azimuth)))
		}
	}
	fixLine := stMuted.Render("3-star fix: fewer than 3 navigational stars in the 15°–65° band")
	if len(names) == 3 {
		fixLine = stGreen.Render("3-star fix: ") + strings.Join(names, "  ")
	}
	// Under the chart: what the pointer is over, or what the chart shows. It is terminal text, so
	// it is as sharp as the tables and wraps to the chart's width.
	caption := "Globe (v: sky, e: Earth): a star is overhead at its dot; its circle is everywhere it stands as high as it does here."
	if m.view == viewSphere {
		caption = "Sky (v: globe): the horizon ring, the meridian arch, a red tick to the north, and a line to each star of the fix."
	}
	captionStyle := stMuted
	if m.hover != "" {
		caption, captionStyle = "▸ "+m.hover, stGold
	}

	detailLine := stMuted.Render("tab: select · v: globe/sky · arrows + -: orbit · j k: scroll · , . [ ]: time · n: now · t: dusk · f: filter")
	if m.selectedStar != "" {
		for _, ns := range allSights {
			if ns.star.Name == m.selectedStar {
				sha := math.Mod(ns.gha-gast+360, 360)
				lha := math.Mod(ns.gha+m.station.Lon+360, 360)
				detailLine = stSelect.Render(fmt.Sprintf("Sight %s (HR %d): SHA %.2f° · GHA %.2f° · LHA %.2f° · Dec %+.2f° · Hc %+.2f° · Zn %.2f° · V %+.2f",
					ns.star.Name, ns.star.HR, sha, ns.gha, lha, ns.dec, ns.pos.Altitude, ns.pos.Azimuth, ns.star.Vmag))
				break
			}
		}
	}

	// The chart on the left and the tables on the right, row by row. Every other block is clipped
	// to the width so that none wraps in the terminal.
	chartCols, chartRows := m.chartSize()
	left := lipgloss.NewStyle().Width(chartCols).Height(chartRows).MaxHeight(chartRows).Render(m.chart.View().Content) + "\n" +
		captionStyle.Width(chartCols).Height(captionRows).MaxHeight(captionRows).Render(caption)
	right := lipgloss.NewStyle().MaxWidth(panelW).Render(strings.Join(panel, "\n"))
	split := lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right)

	clip := lipgloss.NewStyle().MaxWidth(w)
	blocks := []string{clip.Render(head), box, split, clip.Render(fixLine), clip.Render(detailLine)}
	var lay layout
	lay.boxTop = lipgloss.Height(blocks[0])
	lay.boxBottom = lay.boxTop + lipgloss.Height(box) - 1
	lay.tableLeft = chartCols + 2
	lay.starHeader = lay.boxBottom + 1 + starHeader
	return strings.Join(blocks, "\n"), lay
}

func main() {
	m, err := newModel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	err = demohelp.Run(m)
	m.close()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
