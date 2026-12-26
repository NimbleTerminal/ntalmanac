// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/examples/internal/demohelp"
	"nimbleterminal.dev/ntalmanac/tide"
)

const (
	chartW      = 760
	chartH      = 380
	chartPadL   = 56
	chartPadR   = 24
	chartPadT   = 56
	chartPadB   = 42
	chartPlotX0 = chartPadL
	chartPlotY0 = chartPadT
	chartPlotX1 = chartW - chartPadR
	chartPlotY1 = chartH - chartPadB
	chartPlotW  = chartPlotX1 - chartPlotX0
	chartPlotH  = chartPlotY1 - chartPlotY0
)

var (
	colBg        = color.RGBA{0x0d, 0x12, 0x1a, 0xff}
	colNight     = color.RGBA{0x0b, 0x10, 0x1d, 0xff}
	colAstro     = color.RGBA{0x11, 0x1a, 0x2f, 0xff}
	colNautical  = color.RGBA{0x19, 0x29, 0x48, 0xff}
	colCivil     = color.RGBA{0x2b, 0x43, 0x6b, 0xff}
	colDay       = color.RGBA{0x36, 0x5c, 0x86, 0xff}
	colWaterFill = color.RGBA{0x1d, 0x6f, 0x96, 0x88}
	colCurve     = color.RGBA{0x4d, 0xd8, 0xf0, 0xff}
	colGrid      = color.RGBA{0x2a, 0x37, 0x4b, 0xff}
	colZero      = color.RGBA{0x7b, 0x90, 0xa8, 0xff}
	colMHW       = color.RGBA{0xe5, 0x9f, 0x42, 0xcc}
	colCursor    = color.RGBA{0xff, 0xd1, 0x66, 0xff}
	colHigh      = color.RGBA{0x8d, 0xe3, 0xb6, 0xff}
	colLow       = color.RGBA{0xf4, 0xa2, 0x61, 0xff}
	colText      = color.RGBA{0xe4, 0xe8, 0xee, 0xff}
	colMuted     = color.RGBA{0x95, 0xa5, 0xb8, 0xff}
	colCard      = color.RGBA{0x14, 0x1c, 0x28, 0xee}
)

func skyBandColor(sunAlt float64) color.RGBA {
	switch {
	case sunAlt >= -0.833:
		return colDay
	case sunAlt >= -6:
		return colCivil
	case sunAlt >= -12:
		return colNautical
	case sunAlt >= -18:
		return colAstro
	default:
		return colNight
	}
}

// eventClock formats an event time as local HH:MM, rounded to the nearest minute as the ntalmanac
// CLI and NOAA round theirs.
func eventClock(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return "—"
	}
	return t.Round(time.Minute).In(loc).Format("15:04")
}

// meterLabel labels a whole-meter gridline: "+1m", "-1m", and "0m" for the datum itself (the
// gridline loop reaches it as a negative zero).
func meterLabel(m float64) string {
	if math.Abs(m) < 1e-6 {
		return "0m"
	}
	return fmt.Sprintf("%+.0fm", m)
}

// timeTicks returns the instants in [from, to] of the time gridlines: the start of each of loc's
// days, as astro.LocalDay gives it, and every stepHours of the clock within the day. A day
// whose midnight the clocks skip has its first line when they resume, and a mark they skip has
// none.
func timeTicks(from, to time.Time, stepHours int, loc *time.Location) []time.Time {
	var ticks []time.Time
	add := func(tk time.Time) {
		if !tk.Before(from) && !tk.After(to) && (len(ticks) == 0 || tk.After(ticks[len(ticks)-1])) {
			ticks = append(ticks, tk)
		}
	}
	y, m, d := from.In(loc).Date()
	for ; ; d++ { // days past the month's end run on into the following months
		start, end := astro.LocalDay(y, m, d, loc)
		if start.After(to) {
			return ticks
		}
		add(start)
		for h := stepHours; h < 24; h += stepHours {
			if tk := time.Date(y, m, d, h, 0, 0, 0, loc); tk.Hour() == h && tk.After(start) && tk.Before(end) {
				add(tk)
			}
		}
	}
}

// tickLabel is what is written under the gridline at tk: the date at the start of one of loc's
// days, and otherwise the clock.
func tickLabel(tk time.Time, loc *time.Location) string {
	lt := tk.In(loc)
	if start, _ := astro.LocalDay(lt.Year(), lt.Month(), lt.Day(), loc); tk.Equal(start) {
		return lt.Format("Jan 02")
	}
	return lt.Format("15:04")
}

func drawTideChart(st *tide.Station, loc *time.Location, at time.Time, datum string, windowHours int) *image.RGBA {
	c := demohelp.NewCanvas(chartW, chartH, colBg)

	plotX0, plotY0 := chartPlotX0, chartPlotY0
	plotX1, plotY1 := chartPlotX1, chartPlotY1
	plotW := chartPlotW
	plotH := chartPlotH

	half := time.Duration(windowHours/2) * time.Hour
	tStart := at.Add(-half)
	tEnd := tStart.Add(time.Duration(windowHours) * time.Hour)

	// Sample tide heights and sky bands across the horizontal axis.
	const samples = 240
	heights := make([]float64, samples+1)
	minH, maxH := math.Inf(1), math.Inf(-1)
	for i := 0; i <= samples; i++ {
		frac := float64(i) / samples
		ts := tStart.Add(time.Duration(frac * float64(tEnd.Sub(tStart))))
		h, _ := st.Height(ts, datum)
		heights[i] = h
		if h < minH {
			minH = h
		}
		if h > maxH {
			maxH = h
		}
	}

	// Include 0 (chosen datum) and MHW in vertical scale so reference lines stay visible.
	mhw, hasMHW := st.Datums[tide.MHW]
	mhwInDatum := mhw - st.Datums[datum]
	minH = min(minH, 0) - 0.35
	if hasMHW {
		maxH = max(maxH, mhwInDatum)
	}
	maxH = max(maxH, 0) + 0.45
	if maxH-minH < 1.0 {
		maxH = minH + 1.0
	}

	yOf := func(h float64) float64 {
		return float64(plotY1) - (h-minH)/(maxH-minH)*float64(plotH)
	}
	xOf := func(ts time.Time) float64 {
		return float64(plotX0) + float64(ts.Sub(tStart))/float64(tEnd.Sub(tStart))*float64(plotW)
	}

	// 1. Twilight and daylight sky columns.
	const skyCols = 136
	for i := 0; i < skyCols; i++ {
		x0 := plotX0 + i*plotW/skyCols
		x1 := plotX0 + (i+1)*plotW/skyCols
		mid := tStart.Add(time.Duration((float64(i) + 0.5) / skyCols * float64(tEnd.Sub(tStart))))
		sun := astro.Sun(mid, st.Lat, st.Lon)
		c.Rect(x0, plotY0, x1, plotY1, skyBandColor(sun.Altitude))
	}

	// 2. Horizontal meter gridlines + datum & MHW reference lines.
	for m := math.Ceil(minH); m <= math.Floor(maxH); m += 0.5 {
		y := int(math.Round(yOf(m)))
		if math.Abs(m) < 1e-6 {
			c.Line(float64(plotX0), float64(y), float64(plotX1), float64(y), 1.6, colZero)
		} else {
			c.Line(float64(plotX0), float64(y), float64(plotX1), float64(y), 1.0, colGrid)
		}
		if math.Abs(math.Mod(m, 1.0)) < 1e-6 {
			c.Text(plotX0-6, y-6, 1, 1, meterLabel(m), colMuted)
		}
	}
	yMHW := yOf(mhwInDatum)
	if hasMHW && yMHW > float64(plotY0+8) && yMHW < float64(plotY1-8) {
		c.Line(float64(plotX0), yMHW, float64(plotX1), yMHW, 1.2, colMHW)
		c.Text(plotX1-4, int(yMHW)-14, 1, 1, fmt.Sprintf("MHW %+.2fm", mhwInDatum), colMHW)
	}

	// 3. Vertical time gridlines and local clock labels.
	stepHours := 3
	if windowHours > 24 {
		stepHours = 12
	}
	for _, tk := range timeTicks(tStart, tEnd, stepHours, loc) {
		x := int(math.Round(xOf(tk)))
		c.Line(float64(x), float64(plotY0), float64(x), float64(plotY1), 1.0, colGrid)
		c.Text(x, plotY1+8, 1, 0, tickLabel(tk, loc), colMuted)
	}

	// 4. Filled water column under the harmonic curve + antialiased curve stroke.
	for px := plotX0; px < plotX1; px++ {
		frac := float64(px-plotX0) / float64(plotW)
		idx := frac * samples
		i0 := min(samples-1, int(idx))
		t := idx - float64(i0)
		h := heights[i0]*(1-t) + heights[i0+1]*t
		cy := int(math.Round(yOf(h)))
		c.Rect(px, cy, px+1, plotY1, colWaterFill)
	}
	for i := 0; i < samples; i++ {
		x0 := float64(plotX0) + float64(i)/samples*float64(plotW)
		x1 := float64(plotX0) + float64(i+1)/samples*float64(plotW)
		c.Line(x0, yOf(heights[i]), x1, yOf(heights[i+1]), 2.6, colCurve)
	}

	// 5. High and low water markers.
	evs, _ := st.Extremes(tStart, tEnd, datum)
	for _, ev := range evs {
		ex, ey := xOf(ev.Time), yOf(ev.Height)
		col := colLow
		dy := 8
		if ev.Kind == tide.High {
			col = colHigh
			dy = -18
		}
		c.Circle(ex, ey, 4.2, col)
		if windowHours <= 24 || ev.Kind == tide.High {
			lbl := fmt.Sprintf("%s %+.2f", eventClock(ev.Time, loc), ev.Height)
			lx := int(math.Max(float64(plotX0+28), math.Min(float64(plotX1-28), ex)))
			c.Text(lx, int(ey)+dy, 1, 0, lbl, col)
		}
	}

	// 6. Live cursor at `at`.
	state, stateErr := st.State(at, datum)
	height, _ := st.Height(at, datum)
	cx, cy := xOf(at), yOf(height)
	c.Line(cx, float64(plotY0), cx, float64(plotY1), 1.6, colCursor)
	c.Circle(cx, cy, 6.0, colCursor)
	c.Circle(cx, cy, 2.8, colBg)

	// Plot frame border.
	c.Line(float64(plotX0), float64(plotY0), float64(plotX1), float64(plotY0), 1.2, colGrid)
	c.Line(float64(plotX0), float64(plotY1), float64(plotX1), float64(plotY1), 1.2, colGrid)
	c.Line(float64(plotX0), float64(plotY0), float64(plotX0), float64(plotY1), 1.2, colGrid)
	c.Line(float64(plotX1), float64(plotY0), float64(plotX1), float64(plotY1), 1.2, colGrid)

	// 7. Header banner + lunar phase badge.
	arrow := "falling"
	if state.Rising {
		arrow = "rising"
	}
	localAt := at.In(loc)
	c.Text(plotX0, 12, 1, -1, fmt.Sprintf("%s (%s)  ·  %s", st.Name, st.ID, localAt.Format("Mon 2006-01-02 15:04 MST")), colText)
	if stateErr == nil {
		c.Text(plotX0, 30, 1, -1, fmt.Sprintf("Tide %+.2f m %s (%s %+.2f m/h)  ·  Next %s %s (%+.2f m)",
			state.Height, datum, arrow, state.RateMPerHour,
			state.Next.Kind, eventClock(state.Next.Time, loc), state.Next.Height), colCurve)
	} else {
		c.Text(plotX0, 30, 1, -1, fmt.Sprintf("Tide %+.2f m %s · Next extreme unavailable", height, datum), colCurve)
	}

	phase := astro.MoonPhase(at)
	sunPos := astro.Sun(at, st.Lat, st.Lon)
	moonPos := astro.Moon(at, st.Lat, st.Lon)
	c.RoundedRect(float64(chartW-236), 8, float64(chartW-chartPadR), 48, 6, colCard)
	c.MoonDisc(float64(chartW-216), 28, 13, phase.Illumination, phase.Waxing,
		color.RGBA{0xe6, 0xec, 0xf5, 0xff}, color.RGBA{0x22, 0x2c, 0x3c, 0xff})
	c.Text(chartW-195, 13, 1, -1, fmt.Sprintf("%s (%.0f%%)", phase.Name, phase.Illumination*100), colText)
	c.Text(chartW-195, 29, 1, -1, fmt.Sprintf("Sun %+.0f°  Moon %+.0f°", sunPos.Altitude, moonPos.Altitude), colMuted)

	c.Text(chartW/2, chartH-16, 1, 0, fmt.Sprintf("%dh harmonic window · datum %s · shaded by solar twilight", windowHours, datum), colMuted)
	return c.Img
}

var (
	cellCurve = lipgloss.NewStyle().Foreground(lipgloss.Color("#4dd8f0")).Bold(true)
	cellNow   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffd166")).Bold(true)
	cellDim   = lipgloss.NewStyle().Foreground(lipgloss.Color("#7d8899"))
)

// textTideChart renders a compact cell-mode harmonic tide plot for any terminal.
func textTideChart(st *tide.Station, loc *time.Location, at time.Time, datum string, windowHours, cols, rows int) string {
	w := max(48, min(92, cols-10))
	h := max(8, min(16, rows-4))
	half := time.Duration(windowHours/2) * time.Hour
	tStart := at.Add(-half)
	span := time.Duration(windowHours) * time.Hour

	vals := make([]float64, w)
	minH, maxH := math.Inf(1), math.Inf(-1)
	for x := 0; x < w; x++ {
		ts := tStart.Add(time.Duration(float64(x) / float64(w-1) * float64(span)))
		v, _ := st.Height(ts, datum)
		vals[x] = v
		minH = min(minH, v)
		maxH = max(maxH, v)
	}
	minH = min(minH, 0) - 0.2
	maxH = max(maxH, 0.5) + 0.2

	grid := make([][]string, h)
	for r := 0; r < h; r++ {
		grid[r] = make([]string, w)
		for x := 0; x < w; x++ {
			grid[r][x] = " "
		}
	}
	zeroRow := int(math.Round((maxH - 0) / (maxH - minH) * float64(h-1)))
	if zeroRow >= 0 && zeroRow < h {
		for x := 0; x < w; x++ {
			grid[zeroRow][x] = cellDim.Render("─")
		}
	}
	nowCol := w / 2
	for x := 0; x < w; x++ {
		r := int(math.Round((maxH - vals[x]) / (maxH - minH) * float64(h-1)))
		r = max(0, min(h-1, r))
		if x == nowCol {
			for rr := 0; rr < h; rr++ {
				if rr != r {
					grid[rr][x] = cellNow.Render("│")
				}
			}
			grid[r][x] = cellNow.Render("◆")
		} else {
			grid[r][x] = cellCurve.Render("•")
		}
	}

	var b strings.Builder
	for r := 0; r < h; r++ {
		lvl := maxH - float64(r)/float64(h-1)*(maxH-minH)
		fmt.Fprintf(&b, "%+5.1fm │%s│\n", lvl, strings.Join(grid[r], ""))
	}
	fmt.Fprintf(&b, "       └%s┘\n", strings.Repeat("─", w))
	// The window's start under the plot's left edge, the cursor's time centered under the cursor,
	// and the window's end under the right edge. Each is five characters.
	fmt.Fprintf(&b, "        %-*s%s%*s",
		nowCol-2, tStart.In(loc).Format("15:04"),
		at.In(loc).Format("15:04"),
		w-(nowCol-2)-5, tStart.Add(span).In(loc).Format("15:04"))
	return b.String()
}
