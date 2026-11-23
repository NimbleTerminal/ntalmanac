// Copyright (c) 2026 Neomantra Corp.

// Command celnav is a coastal sextant-sight and nautical almanac workbench
// combining NOAA harbor tides (ntalmanac/tide) with Aries GHA, navigational
// planets, and 3-star fix geometry (ntalmanac/astro).
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/examples/internal/demohelp"
	"nimbleterminal.dev/ntalmanac/tide"
)

const (
	tickEvery = time.Second / 10
	simSpeed  = time.Minute // 1 almanac minute per real second
)

var filterNames = []string{"sextant", "horizon", "all58"}

type tickMsg time.Time

type navSight struct {
	star astro.Star
	gha  float64
	dec  float64
	pos  astro.Position
}

type model struct {
	station   *tide.Station
	loc       *time.Location
	at        time.Time
	playing   bool
	lastTick  time.Time
	filterIdx int
	scroll    int

	width, height int
}

var (
	stHead   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#e4e8ee"))
	stCyan   = lipgloss.NewStyle().Foreground(lipgloss.Color("#4dd8f0")).Bold(true)
	stGold   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffd166")).Bold(true)
	stGreen  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8de3b6"))
	stMuted  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b9bb0"))
	stBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#303c4e")).Padding(0, 1)
)

func newModel() *model {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		loc = time.UTC
	}
	st := tide.Stamford()
	// Start at evening civil dusk on 2026-06-12 — prime nautical star-sight twilight!
	day := time.Date(2026, 6, 12, 12, 0, 0, 0, loc)
	ev := astro.SunEvents(day, loc, st.Lat, st.Lon)
	start := ev.CivilDusk
	if start.IsZero() {
		start = time.Date(2026, 6, 12, 21, 0, 0, 0, loc)
	}
	return &model{
		station: st,
		loc:     loc,
		at:      start,
		playing: true,
		width:   100,
		height:  30,
	}
}

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd { return tick() }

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

func (m *model) computeSights() (filtered []navSight, triad [3]navSight) {
	allNav := astro.NavigationalStars()
	all := make([]navSight, 0, len(allNav))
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
	return filtered, triad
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
		case ".":
			m.at = m.at.Add(10 * time.Minute)
		case ",":
			m.at = m.at.Add(-10 * time.Minute)
		case "]":
			m.at = m.at.Add(time.Hour)
		case "[":
			m.at = m.at.Add(-time.Hour)
		case "t":
			ev := astro.SunEvents(m.at, m.loc, m.station.Lat, m.station.Lon)
			if !ev.CivilDusk.IsZero() {
				m.at = ev.CivilDusk
			}
		case "f":
			m.filterIdx = (m.filterIdx + 1) % len(filterNames)
			m.scroll = 0
		case "j", "down":
			m.scroll++
		case "k", "up":
			if m.scroll > 0 {
				m.scroll--
			}
		}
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

func (m *model) Help() []key.Binding {
	playLabel := "Pause"
	if !m.playing {
		playLabel = "Play"
	}
	return []key.Binding{
		demohelp.Key(playLabel, "space"),
		demohelp.Key("+10m", "."),
		demohelp.Key("+1h", "]"),
		demohelp.Key("Civil dusk", "t"),
		demohelp.Key("Filter", "f"),
		demohelp.Key("Scroll", "j", "down"),
		demohelp.Key("Quit", "q", "ctrl+c"),
	}
}

func (m *model) Summary() string {
	mode := "PLAYING"
	if !m.playing {
		mode = "PAUSED"
	}
	sun := astro.Sun(m.at, m.station.Lat, m.station.Lon)
	return fmt.Sprintf("CelNav [%s]: filter=%s sun=%+.1fdeg", mode, filterNames[m.filterIdx], sun.Altitude)
}

func (m *model) View() tea.View {
	w := max(76, m.width)
	local := m.at.In(m.loc)
	ts, _ := m.station.State(m.at, tide.MLLW)
	mhwLevel, _ := m.station.Height(m.at, tide.MHW)
	gast := astro.SiderealTime(m.at)
	lst := astro.LocalSiderealTime(m.at, m.station.Lon)
	sun := astro.Sun(m.at, m.station.Lat, m.station.Lon)
	moon := astro.Moon(m.at, m.station.Lat, m.station.Lon)
	phase := astro.MoonPhase(m.at)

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

	head := stHead.Render("ntalmanac · Coastal Sextant & Nautical Almanac Workbench") + "  " +
		stCyan.Render(fmt.Sprintf("%s  (%s)", local.Format("2006-01-02 15:04:05 MST"), m.at.UTC().Format("15:04:05 UTC")))

	almanacLine := fmt.Sprintf(
		"Stamford (%s) %.4f°N %.4f°W  ·  Tide %+.2f m MLLW (%+.2f m MHW, %s)  ·  Aries GHA %6.2f°  LST %6.2f°\n"+
			"Twilight: %s  ·  Sun %+5.1f° / %5.1f°  ·  Moon %+5.1f° / %5.1f° (%s %.0f%%)",
		m.station.ID, m.station.Lat, -m.station.Lon, ts.Height, mhwLevel, trend, gast, lst,
		stGold.Render(horizonQuality), sun.Altitude, sun.Azimuth, moon.Altitude, moon.Azimuth, phase.Name, phase.Illumination*100,
	)

	// Navigational planets block.
	var pLines []string
	pLines = append(pLines, stGold.Render("Body       GHA       Dec        Hc (Alt)   Zn (Az)    Vmag   Status"))
	for _, p := range astro.Planets(m.at, m.station.Lat, m.station.Lon) {
		if p.Name == astro.Mercury {
			continue // Nautical Almanac tracks Venus, Mars, Jupiter, Saturn
		}
		state := "below"
		if p.Altitude >= 10 {
			state = stGreen.Render("good sight")
		} else if p.Altitude > 0 {
			state = "low refr."
		}
		pLines = append(pLines, fmt.Sprintf("%-8s  %6.2f°   %+6.2f°    %+6.2f°    %6.2f°   %+5.1f   %s",
			p.Name, p.GHA, p.Dec, p.Altitude, p.Azimuth, p.Vmag, state))
	}

	sights, triad := m.computeSights()
	var fixLine string
	if triad[0].star.Name != "" {
		fixLine = stGreen.Render(fmt.Sprintf("Recommended 3-Star Fix Triad:  1) %s (Hc %.1f° Zn %.0f°)   2) %s (Hc %.1f° Zn %.0f°)   3) %s (Hc %.1f° Zn %.0f°)",
			triad[0].star.Name, triad[0].pos.Altitude, triad[0].pos.Azimuth,
			triad[1].star.Name, triad[1].pos.Altitude, triad[1].pos.Azimuth,
			triad[2].star.Name, triad[2].pos.Altitude, triad[2].pos.Azimuth))
	} else {
		fixLine = stMuted.Render("Recommended 3-Star Fix Triad: fewer than 3 navigational stars in 15°–65° band")
	}

	maxStarRows := max(4, m.height-17)
	if m.scroll > max(0, len(sights)-maxStarRows) {
		m.scroll = max(0, len(sights)-maxStarRows)
	}
	var sLines []string
	sLines = append(sLines, stCyan.Render(fmt.Sprintf("USNO Navigational Stars [filter: %s, %d shown]   #    Name              GHA       Dec        Hc (Alt)   Zn (Az)    Vmag",
		filterNames[m.filterIdx], len(sights))))
	for i := m.scroll; i < len(sights) && i < m.scroll+maxStarRows; i++ {
		ns := sights[i]
		num := fmt.Sprintf("#%-2d", ns.star.NavNumber)
		if ns.star.NavNumber == 0 {
			num = "Pol"
		}
		sLines = append(sLines, fmt.Sprintf("  %-4s %-16s  %6.2f°   %+6.2f°    %+6.2f°    %6.2f°   %+5.2f",
			num, ns.star.Name, ns.gha, ns.dec, ns.pos.Altitude, ns.pos.Azimuth, ns.star.Vmag))
	}

	footer := stMuted.Render("space: play/pause · ,/.: ±10m · [/]: ±1h · t: jump to civil dusk · f: filter stars · j/k: scroll · q: quit")

	clip := lipgloss.NewStyle().MaxWidth(w)
	content := strings.Join([]string{
		clip.Render(head),
		stBorder.Width(max(40, w-2)).Render(almanacLine),
		strings.Join(pLines, "\n"),
		clip.Render(fixLine),
		strings.Join(sLines, "\n"),
		clip.Render(footer),
	}, "\n")

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func main() {
	demohelp.Main(newModel())
}
