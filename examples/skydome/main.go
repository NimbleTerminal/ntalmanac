// Copyright (c) 2026 Neomantra Corp.

// Command skydome renders an interactive stereographic planisphere from NASA
// GSFC's SKY2000 star catalog and JPL planetary ephemerides in ntalmanac/astro.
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
	picture "nimbleterminal.dev/ntpicture"
)

const (
	tickEvery   = time.Second / 15
	simSpeed    = 5 * time.Minute // 5 sidereal/solar minutes per real second
	presentWait = time.Second
)

var magCycle = []float64{5.5, 6.5, 4.0}
var labelNames = []string{"bright", "nav", "off"}

type tickMsg time.Time

type domeKey struct {
	unix      int64
	siteIdx   int
	magIdx    int
	labelMode int
}

type model struct {
	at        time.Time
	playing   bool
	lastTick  time.Time
	siteIdx   int
	magIdx    int
	labelMode int

	pic      *picture.Picture
	graphic  bool
	drawn    domeKey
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
	ny := sites[0].location()
	return &model{
		// June 12, 2026 22:30 EDT: Venus & Jupiter in WNW conjunction, Vega, Arcturus, Spica, Antares & Polaris all up!
		at:      time.Date(2026, 6, 12, 22, 30, 0, 0, ny).UTC(),
		playing: true,
		graphic: true,
		pic: picture.New(picture.Options{
			AutoMode: true,
			StableID: true,
			Render: picture.Config{
				Fit:             picture.FitContain,
				MaxRasterPixels: domeW * domeH,
				KittyFormat:     picture.KittyFormatZlib,
				KittyMedium:     picture.KittyMediumSharedMemory,
			},
		}),
	}
}

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) site() sitePreset  { return sites[m.siteIdx] }
func (m *model) limitMag() float64 { return magCycle[m.magIdx] }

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
	k := domeKey{unix: m.at.Unix() / 30, siteIdx: m.siteIdx, magIdx: m.magIdx, labelMode: m.labelMode}
	if m.hasDrawn && k == m.drawn {
		return nil
	}
	if !m.awaiting.IsZero() && now.Sub(m.awaiting) < presentWait {
		return nil
	}
	m.drawn, m.hasDrawn, m.awaiting = k, true, now
	return m.pic.SetImageImmutable(drawSkyDome(m.site(), m.at, m.limitMag(), m.labelMode))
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
			m.at = m.at.Add(15 * time.Minute)
		case ",":
			m.at = m.at.Add(-15 * time.Minute)
		case "]":
			m.at = m.at.Add(time.Hour)
		case "[":
			m.at = m.at.Add(-time.Hour)
		case "p":
			m.siteIdx = (m.siteIdx + 1) % len(sites)
		case "l":
			m.labelMode = (m.labelMode + 1) % len(labelNames)
		case "m":
			m.magIdx = (m.magIdx + 1) % len(magCycle)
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
		demohelp.Key("+15m", "."),
		demohelp.Key("+1h", "]"),
		demohelp.Key("Place", "p"),
		demohelp.Key("Labels", "l"),
		demohelp.Key("Mag limit", "m"),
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
	return fmt.Sprintf("SkyDome [%s]: site=%s mag=%.1f labels=%s view=%s",
		mode, m.site().Short, m.limitMag(), labelNames[m.labelMode], rend)
}

func (m *model) View() tea.View {
	s := m.site()
	local := m.at.In(s.location())
	header := styleHead.Render("ntalmanac · SKY2000 Planisphere") + "  " +
		styleCyan.Render(fmt.Sprintf("%s  ·  %s  ·  LST %.2f°",
			s.Name, local.Format("2006-01-02 15:04 MST"), astro.LocalSiderealTime(m.at, s.Lon)))

	var body string
	rend := "picture"
	if m.graphic {
		body = m.pic.View()
	} else {
		rend = "cells"
		body = textSkyDome(s, m.at, m.limitMag(), m.bodyRows())
	}
	body = lipgloss.Place(max(1, m.width), m.bodyRows(), lipgloss.Center, lipgloss.Center, body)

	status := styleDim.Render(fmt.Sprintf("overhead view (N up, E left, W right) · V <= %.1f · labels: %s", m.limitMag(), labelNames[m.labelMode]))
	footer := styleDim.Render(fmt.Sprintf("space: play/pause · ,/.: ±15m · [/]: ±1h · p: place (%s) · l: labels · m: mag · g: %s · q: quit",
		s.Short, rend))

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
