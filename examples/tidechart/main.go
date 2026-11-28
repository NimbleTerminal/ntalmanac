// Copyright (c) 2026 Neomantra Corp.

// Command tidechart is an interactive coastal tide and twilight almanac built
// on nimbleterminal.dev/ntalmanac/tide and nimbleterminal.dev/ntalmanac/astro.
package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"
	_ "time/tzdata"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/examples/internal/demohelp"
	"nimbleterminal.dev/ntalmanac/tide"
	"nimbleterminal.dev/ntalmanac/tide/noaa"
	picture "nimbleterminal.dev/ntpicture"
)

const (
	tickEvery   = time.Second / 15
	simSpeed    = 15 * time.Minute // simulated minutes per real second when playing
	presentWait = time.Second
)

type tickMsg time.Time

type drawKey struct {
	unix        int64
	datum       string
	windowHours int
}

type model struct {
	datums      []string
	picker      *stationPicker
	station     *tide.Station
	loc         *time.Location
	at          time.Time
	playing     bool
	lastTick    time.Time
	datumIdx    int
	windowHours int

	dragging       bool
	dragMoved      bool
	dragStartCellX int
	dragStartImgX  float64
	dragStartImgY  float64
	dragStartAt    time.Time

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

// newModel returns the chart for Stamford Harbor (NOAA 8469198) from the embedded pack, or the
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
	m := &model{
		station:     st,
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
	m.useStation(st)
	return m, nil
}

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) datum() string { return m.datums[m.datumIdx] }

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.pic.Init(), tick())
}

func (m *model) bodyRows() int {
	return max(4, m.height-4)
}

func (m *model) toggleWindow() {
	if m.windowHours == 24 {
		m.windowHours = 72
	} else {
		m.windowHours = 24
	}
}

func (m *model) wheelStep() time.Duration {
	if m.windowHours > 24 {
		return 2 * time.Hour
	}
	return 30 * time.Minute
}

func (m *model) jumpPlotX(imgX float64) {
	span := time.Duration(m.windowHours) * time.Hour
	tStart := m.at.Add(-span / 2)
	frac := max(0, min(1, (imgX-float64(chartPlotX0))/float64(chartPlotW)))
	target := tStart.Add(time.Duration(frac * float64(span)))

	// Snap to a nearby high/low extreme marker when clicked close to it.
	if evs, err := m.station.Extremes(tStart, tStart.Add(span), m.datum()); err == nil {
		bestDist := 14.0
		for _, ev := range evs {
			ex := float64(chartPlotX0) + float64(ev.Time.Sub(tStart))/float64(span)*float64(chartPlotW)
			if d := math.Abs(imgX - ex); d < bestDist {
				bestDist = d
				target = ev.Time
			}
		}
	}
	m.at = target
}

func (m *model) handleMouse(msg tea.MouseMsg) {
	ev := msg.Mouse()
	cols := max(1, m.width)
	rows := m.bodyRows()
	cellW, cellH := m.pic.CellPixelSize()

	switch v := msg.(type) {
	case tea.MouseWheelMsg:
		switch v.Button {
		case tea.MouseWheelUp, tea.MouseWheelLeft:
			m.at = m.at.Add(-m.wheelStep())
		case tea.MouseWheelDown, tea.MouseWheelRight:
			m.at = m.at.Add(m.wheelStep())
		}

	case tea.MouseClickMsg:
		if v.Button == tea.MouseRight {
			m.playing = !m.playing
			m.lastTick = time.Time{}
			return
		}
		if v.Button != tea.MouseLeft {
			return
		}
		if ev.Y == 0 {
			m.playing = !m.playing
			m.lastTick = time.Time{}
			return
		}
		if ev.Y < 1 || ev.Y >= 1+rows {
			return
		}
		if m.graphic {
			imgX, imgY, ok := demohelp.ContainPoint(cols, rows, cellW, cellH, chartW, chartH, ev.X, ev.Y-1)
			if !ok {
				return
			}
			// Top-right lunar/datum card cycles datum; bottom caption toggles 24h/72h window.
			if imgX >= float64(chartW-236) && imgY <= 52 {
				m.datumIdx = (m.datumIdx + 1) % len(m.datums)
				return
			}
			if imgY >= float64(chartH-28) {
				m.toggleWindow()
				return
			}
			if imgX >= float64(chartPlotX0) && imgX <= float64(chartPlotX1) && imgY >= float64(chartPlotY0) && imgY <= float64(chartPlotY1) {
				m.dragging = true
				m.dragMoved = false
				m.dragStartCellX = ev.X
				m.dragStartImgX = imgX
				m.dragStartImgY = imgY
				m.dragStartAt = m.at
				m.playing = false
				m.lastTick = time.Time{}
			}
		} else {
			m.dragging = true
			m.dragMoved = false
			m.dragStartCellX = ev.X
			m.dragStartAt = m.at
			m.playing = false
			m.lastTick = time.Time{}
		}

	case tea.MouseMotionMsg:
		if !m.dragging {
			return
		}
		dxCells := ev.X - m.dragStartCellX
		if dxCells == 0 && !m.dragMoved {
			return
		}
		m.dragMoved = true
		span := time.Duration(m.windowHours) * time.Hour
		if m.graphic {
			pxPerCell := demohelp.ContainPixelsPerCellX(cols, rows, cellW, cellH, chartW, chartH)
			dxImg := float64(dxCells) * pxPerCell
			dt := time.Duration(dxImg / float64(chartPlotW) * float64(span))
			m.at = m.dragStartAt.Add(-dt)
		} else {
			plotCols := float64(max(48, min(92, cols-10)))
			dt := time.Duration(float64(dxCells) / plotCols * float64(span))
			m.at = m.dragStartAt.Add(-dt)
		}

	case tea.MouseReleaseMsg:
		if !m.dragging {
			return
		}
		wasClick := !m.dragMoved
		m.dragging = false
		m.dragMoved = false
		if wasClick {
			if m.graphic {
				m.jumpPlotX(m.dragStartImgX)
			} else {
				plotW := max(48, min(92, cols-10))
				boxW := plotW + 9
				left := max(0, (cols-boxW)/2) + 8
				frac := max(0, min(1, float64(m.dragStartCellX-left)/float64(max(1, plotW-1))))
				span := time.Duration(m.windowHours) * time.Hour
				m.at = m.dragStartAt.Add(-span/2 + time.Duration(frac*float64(span)))
			}
		}
	}
}

func (m *model) redraw(now time.Time) tea.Cmd {
	if !m.graphic || m.picker != nil {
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
		if m.picker != nil && v.String() != "ctrl+c" {
			return m, m.pickerKey(v)
		}
		if demohelp.Quit(v) {
			return m, tea.Sequence(m.pic.Close(), tea.Quit)
		}
		switch v.String() {
		case " ", "space":
			m.playing = !m.playing
			m.lastTick = time.Time{}
		case ".", "right":
			m.at = m.at.Add(30 * time.Minute)
		case ",", "left":
			m.at = m.at.Add(-30 * time.Minute)
		case "]":
			m.at = m.at.Add(24 * time.Hour)
		case "[":
			m.at = m.at.Add(-24 * time.Hour)
		case "d":
			m.datumIdx = (m.datumIdx + 1) % len(m.datums)
		case "s":
			return m, m.openPicker()
		case "w":
			m.toggleWindow()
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
	case tea.MouseMsg:
		if m.picker != nil {
			if click, ok := v.(tea.MouseClickMsg); ok && click.Button == tea.MouseLeft {
				first, end := m.pickerRows()
				if row := click.Y - 2; row >= 0 && first+row < end {
					m.picker.cursor = first + row
					return m, m.closePicker(true)
				}
			}
			return m, nil
		}
		m.handleMouse(v)
		cmds = append(cmds, m.redraw(time.Now()))
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		cmds = append(cmds, m.pic.SetSize(m.width, m.bodyRows()))
		m.hasDrawn = false
		cmds = append(cmds, m.redraw(time.Now()))
	case tickMsg:
		now := time.Time(v)
		if m.playing && m.picker == nil {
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
			cmds = append(cmds, m.redraw(time.Now()))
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
	if m.picker != nil {
		return []key.Binding{demohelp.Key("Previous", "up"), demohelp.Key("Next", "down"), demohelp.Key("Select", "enter"), demohelp.Key("Cancel", "esc")}
	}
	playLabel := "Pause"
	if !m.playing {
		playLabel = "Play"
	}
	return []key.Binding{
		demohelp.Key(playLabel, "space"),
		demohelp.Key("+30m", ".", "right"),
		demohelp.Key("-30m", ",", "left"),
		demohelp.Key("+1 day", "]"),
		demohelp.Key("-1 day", "["),
		demohelp.Key("Next tide", "n"),
		demohelp.Key("Datum", "d"),
		demohelp.Key("Station", "s"),
		demohelp.Key("Window", "w"),
		demohelp.Key("View", "g"),
		demohelp.Key("Quit", "q", "ctrl+c"),
	}
}

func (m *model) Summary() string {
	if m.picker != nil {
		return fmt.Sprintf("Station search: %d matches", len(m.picker.matches))
	}
	mode := "PLAYING"
	if !m.playing {
		mode = "PAUSED"
	}
	rend := "picture"
	if !m.graphic {
		rend = "cells"
	}
	h, _ := m.station.Height(m.at, m.datum())
	return fmt.Sprintf("TideChart [%s]: datum=%s window=%dh h=%+.2fm view=%s station=%s", mode, m.datum(), m.windowHours, h, rend, m.station.ID)
}

func (m *model) View() tea.View {
	if m.picker != nil {
		return m.pickerView()
	}
	ts, stateErr := m.station.State(m.at, m.datum())
	sunEv := astro.SunEvents(m.at, m.loc, m.station.Lat, m.station.Lon)
	local := m.at.In(m.loc)

	height, _ := m.station.Height(m.at, m.datum())
	header := styleHead.Render("ntalmanac · "+m.station.Name+" Tide & Twilight") + "  " +
		styleCyan.Render(fmt.Sprintf("%s  %+.2f m %s", local.Format("2006-01-02 15:04 MST"), height, m.datum()))
	next := "unavailable"
	if stateErr == nil {
		next = fmt.Sprintf("%s %s (%+.2f m)", ts.Next.Kind, eventClock(ts.Next.Time, m.loc), ts.Next.Height)
	}
	status := styleDim.Render(fmt.Sprintf("sunrise %s · sunset %s · civil %s–%s · next %s",
		eventClock(sunEv.Rise, m.loc), eventClock(sunEv.Set, m.loc),
		eventClock(sunEv.CivilDawn, m.loc), eventClock(sunEv.CivilDusk, m.loc),
		next))

	var body string
	rend := "picture"
	if m.graphic {
		body = m.pic.View()
	} else {
		rend = "cells"
		body = textTideChart(m.station, m.loc, m.at, m.datum(), m.windowHours, m.width, m.bodyRows())
	}
	body = lipgloss.Place(max(1, m.width), m.bodyRows(), lipgloss.Center, lipgloss.Center, body)
	footer := styleDim.Render(fmt.Sprintf("s: station · space: play · n: next tide · d: %s · w: %dh · g: %s · q: quit",
		m.datum(), m.windowHours, rend))

	clip := lipgloss.NewStyle().MaxWidth(max(1, m.width))
	v := tea.NewView(strings.Join([]string{
		clip.Render(header),
		body,
		clip.Render(status),
		clip.Render(footer),
	}, "\n"))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func main() {
	m, err := newModel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	demohelp.Main(m)
}
