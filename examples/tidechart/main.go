// Copyright (c) 2026 Neomantra Corp.

// Command tidechart is an interactive coastal tide and twilight almanac built
// on nimbleterminal.dev/ntalmanac/tide and nimbleterminal.dev/ntalmanac/astro.
package main

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/examples/internal/demohelp"
	"nimbleterminal.dev/ntalmanac/tide"
	picture "nimbleterminal.dev/ntpicture"
)

const (
	tickEvery   = time.Second / 15
	simSpeed    = 15 * time.Minute // simulated minutes per real second when playing
	presentWait = time.Second
)

var datumCycle = []string{tide.MLLW, tide.MSL, tide.MHW, tide.NAVD88}

type tickMsg time.Time

type drawKey struct {
	unix        int64
	datum       string
	windowHours int
}

type model struct {
	station     *tide.Station
	loc         *time.Location
	at          time.Time
	playing     bool
	lastTick    time.Time
	datumIdx    int
	windowHours int

	pic      *picture.Picture
	graphic  bool
	drawn    drawKey
	hasDrawn bool
	awaiting time.Time

	width, height int
}

var (
	styleHead = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#e4e8ee"))
	styleCyan = lipgloss.NewStyle().Foreground(lipgloss.Color("#4dd8f0"))
	styleDim  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b9bb0"))
)

func newModel() *model {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		loc = time.UTC
	}
	return &model{
		station:     tide.Stamford(),
		loc:         loc,
		at:          time.Date(2026, 6, 12, 15, 27, 0, 0, loc),
		playing:     true,
		windowHours: 24,
		graphic:     true,
		pic: picture.New(picture.Options{
			AutoMode: true,
			StableID: true,
			Render: picture.Config{
				Fit:             picture.FitContain,
				MaxRasterPixels: chartW * chartH,
				KittyFormat:     picture.KittyFormatZlib,
				KittyMedium:     picture.KittyMediumSharedMemory,
			},
		}),
	}
}

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) datum() string { return datumCycle[m.datumIdx] }

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.pic.Init(), tick())
}

func (m *model) bodyRows() int {
	return max(4, m.height-4)
}

func (m *model) redraw(now time.Time) tea.Cmd {
	if !m.graphic {
		return nil
	}
	key := drawKey{unix: m.at.Unix() / 60, datum: m.datum(), windowHours: m.windowHours}
	if m.hasDrawn && key == m.drawn {
		return nil
	}
	if !m.awaiting.IsZero() && now.Sub(m.awaiting) < presentWait {
		return nil
	}
	m.drawn, m.hasDrawn, m.awaiting = key, true, now
	return m.pic.SetImageImmutable(drawTideChart(m.station, m.loc, m.at, m.datum(), m.windowHours))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		if demohelp.Quit(v) {
			return m, tea.Sequence(m.pic.Close(), tea.Quit)
		}
		switch v.String() {
		case " ", "space":
			m.playing = !m.playing
			m.lastTick = time.Time{}
		case ".":
			m.at = m.at.Add(30 * time.Minute)
		case ",":
			m.at = m.at.Add(-30 * time.Minute)
		case "]":
			m.at = m.at.Add(24 * time.Hour)
		case "[":
			m.at = m.at.Add(-24 * time.Hour)
		case "d":
			m.datumIdx = (m.datumIdx + 1) % len(datumCycle)
		case "w":
			if m.windowHours == 24 {
				m.windowHours = 72
			} else {
				m.windowHours = 24
			}
		case "n":
			if st, err := m.station.State(m.at.Add(time.Minute), m.datum()); err == nil && !st.Next.Time.IsZero() {
				m.at = st.Next.Time
			}
		case "g":
			m.graphic = !m.graphic
			m.hasDrawn, m.awaiting = false, time.Time{}
			cmds = append(cmds, m.pic.SetVisible(m.graphic))
		}
		cmds = append(cmds, m.redraw(time.Now()))
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		cmds = append(cmds, m.pic.SetSize(m.width, m.bodyRows()))
		m.hasDrawn = false
		cmds = append(cmds, m.redraw(time.Now()))
	case tickMsg:
		now := time.Time(v)
		if m.playing {
			if !m.lastTick.IsZero() {
				dt := min(now.Sub(m.lastTick), 250*time.Millisecond)
				m.at = m.at.Add(time.Duration(dt.Seconds() * float64(simSpeed)))
			}
			m.lastTick = now
		}
		cmds = append(cmds, m.redraw(now), tick())
	case picture.PresentedMsg:
		if v.Owner == m.pic {
			m.awaiting = time.Time{}
		}
	case picture.StaleFrameMsg:
		if v.Owner == m.pic {
			m.hasDrawn, m.awaiting = false, time.Time{}
		}
	case picture.ErrorMsg:
		if v.Owner == m.pic {
			m.awaiting = time.Time{}
		}
	}
	cmds = append(cmds, m.pic.Update(msg))
	return m, tea.Batch(cmds...)
}

func (m *model) Help() []key.Binding {
	playLabel := "Pause"
	if !m.playing {
		playLabel = "Play"
	}
	return []key.Binding{
		demohelp.Key(playLabel, "space"),
		demohelp.Key("+30m", "."),
		demohelp.Key("-30m", ","),
		demohelp.Key("Next tide", "n"),
		demohelp.Key("Datum", "d"),
		demohelp.Key("Window", "w"),
		demohelp.Key("View", "g"),
		demohelp.Key("Quit", "q", "ctrl+c"),
	}
}

func (m *model) Summary() string {
	mode := "PLAYING"
	if !m.playing {
		mode = "PAUSED"
	}
	rend := "picture"
	if !m.graphic {
		rend = "cells"
	}
	h, _ := m.station.Height(m.at, m.datum())
	return fmt.Sprintf("TideChart [%s]: datum=%s window=%dh h=%+.2fm view=%s", mode, m.datum(), m.windowHours, h, rend)
}

func (m *model) View() tea.View {
	ts, _ := m.station.State(m.at, m.datum())
	sunEv := astro.SunEvents(m.at, m.loc, m.station.Lat, m.station.Lon)
	local := m.at.In(m.loc)

	header := styleHead.Render("ntalmanac · Stamford Harbor Tide & Twilight") + "  " +
		styleCyan.Render(fmt.Sprintf("%s  %+.2f m %s", local.Format("2006-01-02 15:04 MST"), ts.Height, m.datum()))
	status := styleDim.Render(fmt.Sprintf("sunrise %s · sunset %s · civil %s–%s · next %s %s (%+.2f m)",
		sunEv.Rise.In(m.loc).Format("15:04"), sunEv.Set.In(m.loc).Format("15:04"),
		sunEv.CivilDawn.In(m.loc).Format("15:04"), sunEv.CivilDusk.In(m.loc).Format("15:04"),
		ts.Next.Kind, ts.Next.Time.In(m.loc).Format("15:04"), ts.Next.Height))

	var body string
	rend := "picture"
	if m.graphic {
		body = m.pic.View()
	} else {
		rend = "cells"
		body = textTideChart(m.station, m.loc, m.at, m.datum(), m.windowHours, m.width, m.bodyRows())
	}
	body = lipgloss.Place(max(1, m.width), m.bodyRows(), lipgloss.Center, lipgloss.Center, body)
	footer := styleDim.Render(fmt.Sprintf("space: play/pause · ,/.: ±30m · [/]: ±1d · n: next tide · d: datum (%s) · w: window (%dh) · g: %s · q: quit",
		m.datum(), m.windowHours, rend))

	clip := lipgloss.NewStyle().MaxWidth(max(1, m.width))
	v := tea.NewView(strings.Join([]string{
		clip.Render(header),
		body,
		clip.Render(status),
		clip.Render(footer),
	}, "\n"))
	v.AltScreen = true
	return v
}

func main() {
	demohelp.Main(newModel())
}
