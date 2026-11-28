// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"nimbleterminal.dev/ntalmanac/tide"
	"nimbleterminal.dev/ntalmanac/tide/noaa"
)

type stationPicker struct {
	stations []tide.StationInfo
	matches  []tide.StationInfo
	query    string
	cursor   int
	err      error
}

func (p *stationPicker) filter(query string) {
	p.query, p.cursor, p.err = query, 0, nil
	p.matches = p.matches[:0]
	q := strings.ToLower(strings.TrimSpace(query))
	for _, s := range p.stations {
		if strings.Contains(strings.ToLower(s.ID+" "+s.Name+" "+s.Region), q) {
			p.matches = append(p.matches, s)
		}
	}
}

func (m *model) useStation(st *tide.Station) {
	m.station = st
	m.datums = []string{st.DefaultDatum()}
	for _, name := range []string{tide.MSL, tide.MHW, tide.NAVD88} {
		if _, ok := st.Datums[name]; ok && !slices.Contains(m.datums, name) {
			m.datums = append(m.datums, name)
		}
	}
	firstOther := len(m.datums)
	for name := range st.Datums {
		if !slices.Contains(m.datums, name) {
			m.datums = append(m.datums, name)
		}
	}
	sort.Strings(m.datums[firstOther:])
	m.datumIdx = 0
	m.loc = st.StandardZone()
	if st.ID == "8469198" {
		if ny, err := time.LoadLocation("America/New_York"); err == nil {
			m.loc = ny
		}
	}
	m.hasDrawn, m.awaiting = false, time.Time{}
}

func (m *model) openPicker() tea.Cmd {
	p := &stationPicker{stations: noaa.Pack().Stations()}
	p.filter("")
	for i, s := range p.matches {
		if s.ID == m.station.ID {
			p.cursor = i
			break
		}
	}
	m.picker = p
	m.dragging = false
	return m.pic.SetVisible(false)
}

func (m *model) closePicker(selectStation bool) tea.Cmd {
	p := m.picker
	if selectStation {
		if len(p.matches) == 0 {
			return nil
		}
		st, err := noaa.Station(p.matches[p.cursor].ID)
		if err != nil {
			p.err = err
			return nil
		}
		m.useStation(st)
	}
	m.picker = nil
	m.hasDrawn, m.awaiting, m.lastTick = false, time.Time{}, time.Time{}
	return tea.Sequence(m.pic.SetVisible(m.graphic), m.redraw(time.Now()))
}

// pickerRows is the visible slice of matches after the title and search field.
func (m *model) pickerRows() (int, int) {
	p := m.picker
	n := min(max(m.height-3, 1), len(p.matches))
	first := max(0, min(p.cursor-n/2, len(p.matches)-n))
	return first, first + n
}

func (m *model) pickerKey(v tea.KeyPressMsg) tea.Cmd {
	p := m.picker
	switch v.String() {
	case "esc":
		return m.closePicker(false)
	case "enter":
		return m.closePicker(true)
	case "up":
		p.cursor = max(0, p.cursor-1)
	case "down":
		p.cursor = max(0, min(p.cursor+1, len(p.matches)-1))
	case "backspace":
		_, n := utf8.DecodeLastRuneInString(p.query)
		p.filter(p.query[:len(p.query)-n])
	default:
		if v.Text != "" {
			p.filter(p.query + v.Text)
		}
	}
	return nil
}

func (m *model) pickerView() tea.View {
	p := m.picker
	lines := []string{"Choose a tide station", fmt.Sprintf("Search by name, ID or region: %s", p.query)}
	first, end := m.pickerRows()
	for i := first; i < end; i++ {
		s := p.matches[i]
		line := fmt.Sprintf("  %s  %s  %s", s.ID, s.Name, s.Region)
		if i == p.cursor {
			line = styleCyan.Render("› " + line[2:])
		}
		lines = append(lines, line)
	}
	if p.err != nil {
		lines = append(lines, p.err.Error())
	} else if len(p.matches) == 0 {
		lines = append(lines, "No matching stations")
	}
	lines = append(lines, "↑ ↓ browse · enter select · esc cancel")
	v := tea.NewView(lipgloss.NewStyle().MaxWidth(max(1, m.width)).MaxHeight(max(1, m.height)).Render(strings.Join(lines, "\n")))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}
