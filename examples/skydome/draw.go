// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/examples/internal/demohelp"
)

const (
	domeW     = 840
	domeH     = 420
	domeCX    = 218.0
	domeCY    = 212.0
	domeR     = 176.0
	domeCardX = 424
)

type sitePreset struct {
	Name   string
	Short  string
	Lat    float64
	Lon    float64
	TZName string
	Offset int // fallback fixed offset seconds if tzdata unavailable
}

var sites = []sitePreset{
	{"Stamford Harbor, CT", "Stamford", 41.0534, -73.5387, "America/New_York", -4 * 3600},
	{"Royal Observatory Greenwich", "Greenwich", 51.4769, -0.0005, "UTC", 0},
	{"Quito Equator Observatory", "Quito", -0.2150, -78.5000, "America/Guayaquil", -5 * 3600},
	{"Sydney Harbour, AU", "Sydney", -33.8568, 151.2153, "Australia/Sydney", 10 * 3600},
	{"Tromsø Arctic Circle, NO", "Tromso", 69.6492, 18.9553, "Europe/Oslo", 2 * 3600},
}

func (s sitePreset) location() *time.Location {
	if loc, err := time.LoadLocation(s.TZName); err == nil {
		return loc
	}
	return time.FixedZone(s.Short, s.Offset)
}

// skySelection identifies a user-selected celestial target on the planisphere.
type skySelection struct {
	kind   string // "", "sun", "moon", "planet", "star"
	planet astro.PlanetName
	star   astro.Star
}

func (s skySelection) active() bool { return s.kind != "" }

func (s skySelection) key() string {
	switch s.kind {
	case "sun", "moon":
		return s.kind
	case "planet":
		return "planet:" + string(s.planet)
	case "star":
		return fmt.Sprintf("star:%d", s.star.SKY2000)
	default:
		return ""
	}
}

func (s skySelection) shortLabel() string {
	switch s.kind {
	case "sun":
		return "Sun"
	case "moon":
		return "Moon"
	case "planet":
		return string(s.planet)
	case "star":
		if s.star.Name != "" {
			return s.star.Name
		}
		if s.star.HR > 0 {
			return fmt.Sprintf("HR%d", s.star.HR)
		}
		return fmt.Sprintf("SKY%d", s.star.SKY2000)
	default:
		return ""
	}
}

// projectDome maps local horizon unit vector (east, north, up) with up >= 0 onto
// a zenith-centered stereographic chart of radius R at (cx, cy).
// Overhead convention: North is up (-Y), East is left (-X), West is right (+X),
// matching the sky when an observer faces South and looks overhead.
func projectDome(east, north, up, cx, cy, R float64) (x, y float64) {
	denom := 1 + max(0, up)
	horiz := math.Hypot(east, north)
	if horiz < 1e-12 {
		return cx, cy
	}
	scale := (horiz / denom) / horiz * R
	return cx - east*scale, cy - north*scale
}

func projectAltAz(altDeg, azDeg, cx, cy, R float64) (x, y float64) {
	altR, azR := altDeg*math.Pi/180, azDeg*math.Pi/180
	return projectDome(math.Cos(altR)*math.Sin(azR), math.Cos(altR)*math.Cos(azR), math.Sin(altR), cx, cy, R)
}

func srgb8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	if v <= 0.0031308 {
		return uint8(math.Round(v * 12.92 * 255))
	}
	return uint8(math.Round((1.055*math.Pow(v, 1/2.4) - 0.055) * 255))
}

func starColorRGBA(bv, lum float64) color.RGBA {
	r, g, b := astro.StarRGB(bv)
	lift := 0.30 * lum
	r = (r*(1-lift) + lift) * lum
	g = (g*(1-lift) + lift) * lum
	b = (b*(1-lift) + lift) * lum
	return color.RGBA{R: srgb8(r), G: srgb8(g), B: srgb8(b), A: 255}
}

// hitTestDome finds the closest visible celestial body within 16 px of (imgX, imgY)
// on the stereographic planisphere, weighting bright objects slightly when close.
func hitTestDome(site sitePreset, at time.Time, limitMag, imgX, imgY float64) skySelection {
	if math.Hypot(imgX-domeCX, imgY-domeCY) > domeR+14 {
		return skySelection{}
	}
	bestScore := 16.0
	var best skySelection

	tryBody := func(px, py, bonus float64, cand skySelection) {
		d := math.Hypot(imgX-px, imgY-py)
		if d > 16.0 {
			return
		}
		score := d - bonus
		if score < bestScore {
			bestScore = score
			best = cand
		}
	}

	if sun := astro.Sun(at, site.Lat, site.Lon); sun.Altitude > 0 {
		sx, sy := projectAltAz(sun.Altitude, sun.Azimuth, domeCX, domeCY, domeR)
		tryBody(sx, sy, 3.0, skySelection{kind: "sun"})
	}
	if moon := astro.Moon(at, site.Lat, site.Lon); moon.Altitude > 0 {
		mx, my := projectAltAz(moon.Altitude, moon.Azimuth, domeCX, domeCY, domeR)
		tryBody(mx, my, 3.0, skySelection{kind: "moon"})
	}
	for _, p := range astro.Planets(at, site.Lat, site.Lon) {
		if p.Altitude <= 0 {
			continue
		}
		px, py := projectAltAz(p.Altitude, p.Azimuth, domeCX, domeCY, domeR)
		tryBody(px, py, 2.5, skySelection{kind: "planet", planet: p.Name})
	}

	frame := astro.NewStarFrame(at, site.Lat, site.Lon)
	frame.ForEachCatalogStar(limitMag, func(s astro.Star, east, north, up float64) {
		if up <= 0 {
			return
		}
		px, py := projectDome(east, north, up, domeCX, domeCY, domeR)
		bonus := max(0, min(2.2, (3.0-s.Vmag)*0.55))
		tryBody(px, py, bonus, skySelection{kind: "star", star: s})
	})
	return best
}

// cardRowTarget maps a click on the right-hand almanac card at (imgX, imgY) to an
// action ("site", "mag", "select", or "").
// selectableTargets lists what the keyboard can select, in order: the Sun and Moon if they are
// up, the planets that are up, then the named navigational stars above the horizon and within
// limitMag, brightest first (the stars the card lists).
func selectableTargets(site sitePreset, at time.Time, limitMag float64) []skySelection {
	var out []skySelection
	if astro.Sun(at, site.Lat, site.Lon).Altitude > 0 {
		out = append(out, skySelection{kind: "sun"})
	}
	if astro.Moon(at, site.Lat, site.Lon).Altitude > 0 {
		out = append(out, skySelection{kind: "moon"})
	}
	for _, p := range astro.Planets(at, site.Lat, site.Lon) {
		if p.Altitude > 0 {
			out = append(out, skySelection{kind: "planet", planet: p.Name})
		}
	}
	frame := astro.NewStarFrame(at, site.Lat, site.Lon)
	var stars []astro.Star
	frame.ForEachCatalogStar(limitMag, func(s astro.Star, _, _, up float64) {
		if up > 0 && s.Name != "" && (s.NavNumber > 0 || s.Name == "Polaris") {
			stars = append(stars, s)
		}
	})
	sort.Slice(stars, func(i, j int) bool { return stars[i].Vmag < stars[j].Vmag })
	for _, s := range stars {
		out = append(out, skySelection{kind: "star", star: s})
	}
	return out
}

// starTargets lists every star a click on the dome can select: those above the horizon and within
// limitMag, named or not, brightest first.
func starTargets(site sitePreset, at time.Time, limitMag float64) []skySelection {
	var out []skySelection
	astro.NewStarFrame(at, site.Lat, site.Lon).ForEachCatalogStar(limitMag, func(s astro.Star, _, _, up float64) {
		if up > 0 {
			out = append(out, skySelection{kind: "star", star: s})
		}
	})
	return out
}

func cardRowTarget(site sitePreset, at time.Time, limitMag float64, hasSel bool, imgX, imgY float64) (action string, sel skySelection) {
	if imgX < domeCardX || imgX > domeW-16 || imgY < 16 || imgY > domeH-16 {
		return "", skySelection{}
	}
	if imgY < 43 {
		return "site", skySelection{}
	}
	if imgY < 61 {
		return "mag", skySelection{}
	}

	var upPlanets []astro.PlanetState
	for _, p := range astro.Planets(at, site.Lat, site.Lon) {
		if p.Altitude > 0 {
			upPlanets = append(upPlanets, p)
		}
	}
	frame := astro.NewStarFrame(at, site.Lat, site.Lon)
	var visNav []astro.Star
	frame.ForEachCatalogStar(limitMag, func(s astro.Star, _, _, up float64) {
		if up > 0 && s.Name != "" && (s.NavNumber > 0 || s.Name == "Polaris") {
			visNav = append(visNav, s)
		}
	})
	sort.Slice(visNav, func(i, j int) bool { return visNav[i].Vmag < visNav[j].Vmag })

	y := 124
	if hasSel {
		if imgY >= float64(y-2) && imgY < float64(y+34) {
			return "clear", skySelection{}
		}
		y += 40
	}
	y += 17 // VISIBLE PLANETS header
	if len(upPlanets) == 0 {
		y += 16
	} else {
		for _, p := range upPlanets {
			if imgY >= float64(y-1) && imgY < float64(y+14) {
				return "select", skySelection{kind: "planet", planet: p.Name}
			}
			y += 15
		}
	}
	y += 10 + 17 // BRIGHTEST NAVIGATIONAL STARS UP header
	for i := 0; i < len(visNav) && y < domeH-28; i++ {
		if imgY >= float64(y-1) && imgY < float64(y+14) {
			return "select", skySelection{kind: "star", star: visNav[i]}
		}
		y += 15
	}
	return "", skySelection{}
}

func drawReticle(c demohelp.Canvas, px, py float64, col color.Color) {
	c.Ring(px, py, 8.5, 1.5, col)
	c.Line(px-13, py, px-9, py, 1.4, col)
	c.Line(px+9, py, px+13, py, 1.4, col)
	c.Line(px, py-13, px, py-9, 1.4, col)
	c.Line(px, py+9, px, py+13, 1.4, col)
}

func drawSkyDome(site sitePreset, at time.Time, limitMag float64, labelMode int, sel skySelection) *image.RGBA {
	bg := color.RGBA{0x0b, 0x0f, 0x17, 0xff}
	c := demohelp.NewCanvas(domeW, domeH, bg)

	const (
		cx = domeCX
		cy = domeCY
		R  = domeR
	)

	sun := astro.Sun(at, site.Lat, site.Lon)
	moon := astro.Moon(at, site.Lat, site.Lon)
	phase := astro.MoonPhase(at)

	domeBg := color.RGBA{0x07, 0x0b, 0x14, 0xff}
	switch {
	case sun.Altitude > 0:
		domeBg = color.RGBA{0x18, 0x2c, 0x4b, 0xff}
	case sun.Altitude > -6:
		domeBg = color.RGBA{0x13, 0x20, 0x3b, 0xff}
	case sun.Altitude > -12:
		domeBg = color.RGBA{0x0c, 0x15, 0x28, 0xff}
	}
	c.Circle(cx, cy, R, domeBg)

	gridCol := color.RGBA{0x22, 0x30, 0x46, 0xff}
	rimCol := color.RGBA{0x4b, 0x62, 0x82, 0xff}
	for _, altDeg := range []float64{30, 60} {
		rad := altDeg * math.Pi / 180
		rr := math.Cos(rad) / (1 + math.Sin(rad)) * R
		c.Ring(cx, cy, rr, 1.0, gridCol)
	}
	c.Line(cx-R, cy, cx+R, cy, 1.0, gridCol)
	c.Line(cx, cy-R, cx, cy+R, 1.0, gridCol)
	c.Ring(cx, cy, R, 2.0, rimCol)

	cardCol := color.RGBA{0x9d, 0xb4, 0xd0, 0xff}
	c.Text(int(cx), int(cy-R)-16, 1, 0, "N", cardCol)
	c.Text(int(cx), int(cy+R)+5, 1, 0, "S", cardCol)
	c.Text(int(cx-R)-12, int(cy)-6, 1, 0, "E", cardCol)
	c.Text(int(cx+R)+12, int(cy)-6, 1, 0, "W", cardCol)

	frame := astro.NewStarFrame(at, site.Lat, site.Lon)
	type labeledStar struct {
		name    string
		vmag    float64
		alt, az float64
		x, y    float64
	}
	var visNav []labeledStar
	starCount := 0

	frame.ForEachCatalogStar(limitMag, func(s astro.Star, east, north, up float64) {
		if up <= 0 {
			return
		}
		starCount++
		px, py := projectDome(east, north, up, cx, cy, R)
		t := max(0, min(1, (limitMag-s.Vmag)/(limitMag+1.2)))
		lum := 0.18 + 0.82*math.Pow(t, 1.5)
		col := starColorRGBA(s.BV, lum)

		switch {
		case s.Vmag <= 0.5:
			c.Circle(px, py, 4.4, color.RGBA{R: col.R, G: col.G, B: col.B, A: 64})
			c.Circle(px, py, 2.3, col)
		case s.Vmag <= 1.8:
			c.Circle(px, py, 1.8, col)
		case s.Vmag <= 3.2:
			c.Circle(px, py, 1.25, col)
		case s.Vmag <= 4.6:
			c.Img.SetRGBA(int(math.Round(px)), int(math.Round(py)), col)
			c.Img.SetRGBA(int(math.Round(px))+1, int(math.Round(py)), color.RGBA{R: col.R / 2, G: col.G / 2, B: col.B / 2, A: 255})
		default:
			c.Img.SetRGBA(int(math.Round(px)), int(math.Round(py)), col)
		}

		if s.Name != "" && (s.NavNumber > 0 || s.Name == "Polaris") {
			alt := math.Asin(min(1, up)) * 180 / math.Pi
			az := math.Mod(math.Atan2(east, north)*180/math.Pi+360, 360)
			visNav = append(visNav, labeledStar{s.Name, s.Vmag, alt, az, px, py})
		}
	})

	var placedLabels []image.Rectangle
	placeLabel := func(px, py float64, pad int, text string, col color.Color) bool {
		tw := len([]rune(text)) * 7
		candidates := [][2]int{
			{int(px) + pad, int(py) - 6},
			{int(px) + pad, int(py) + 5},
			{int(px) - pad - tw, int(py) - 6},
			{int(px) - pad - tw, int(py) + 5},
			{int(px) - tw/2, int(py) - 16},
			{int(px) - tw/2, int(py) + 8},
		}
		for _, cand := range candidates {
			lx, ly := cand[0], cand[1]
			if lx < 6 || lx+tw > 416 || ly < 6 || ly+12 > domeH-6 {
				continue
			}
			box := image.Rect(lx-2, ly-1, lx+tw+2, ly+12)
			overlap := false
			for _, prev := range placedLabels {
				if box.Overlaps(prev) {
					overlap = true
					break
				}
			}
			if !overlap {
				placedLabels = append(placedLabels, box)
				c.Text(lx, ly, 1, -1, text, col)
				return true
			}
		}
		return false
	}

	cyanCol := color.RGBA{0x4d, 0xd8, 0xf0, 0xff}
	goldCol := color.RGBA{0xff, 0xd1, 0x66, 0xff}

	// Highlight selected target first so its reticle and label win placement priority.
	var selTitle, selDetail string
	switch sel.kind {
	case "sun":
		selTitle = "SELECTED: Sun"
		selDetail = fmt.Sprintf("alt %+5.1f°  az %5.1f°", sun.Altitude, sun.Azimuth)
		if sun.Altitude > 0 {
			sx, sy := projectAltAz(sun.Altitude, sun.Azimuth, cx, cy, R)
			drawReticle(c, sx, sy, cyanCol)
		}
	case "moon":
		selTitle = fmt.Sprintf("SELECTED: Moon (%s %.0f%%)", phase.Name, phase.Illumination*100)
		selDetail = fmt.Sprintf("alt %+5.1f°  az %5.1f°  age %.1fd", moon.Altitude, moon.Azimuth, phase.AgeDays)
		if moon.Altitude > 0 {
			mx, my := projectAltAz(moon.Altitude, moon.Azimuth, cx, cy, R)
			drawReticle(c, mx, my, cyanCol)
		}
	case "planet":
		if ps, err := astro.Planet(sel.planet, at, site.Lat, site.Lon); err == nil {
			selTitle = fmt.Sprintf("SELECTED: %s · V %+4.1f · B-V %+.2f", ps.Name, ps.Vmag, ps.BV)
			selDetail = fmt.Sprintf("GHA %6.2f°  Dec %+6.2f°  alt %+5.1f°  az %5.1f°", ps.GHA, ps.Dec, ps.Altitude, ps.Azimuth)
			if ps.Altitude > 0 {
				px, py := projectAltAz(ps.Altitude, ps.Azimuth, cx, cy, R)
				drawReticle(c, px, py, cyanCol)
				placeLabel(px, py, 10, string(ps.Name), cyanCol)
			}
		}
	case "star":
		_, dec, gha := astro.StarEquatorial(sel.star, at)
		pos := frame.Position(sel.star)
		name := sel.shortLabel()
		if sel.star.Name != "" && sel.star.HR > 0 {
			selTitle = fmt.Sprintf("SELECTED: %s (HR %d) · V %+4.2f · B-V %+.2f", sel.star.Name, sel.star.HR, sel.star.Vmag, sel.star.BV)
		} else {
			selTitle = fmt.Sprintf("SELECTED: %s · V %+4.2f · B-V %+.2f", name, sel.star.Vmag, sel.star.BV)
		}
		selDetail = fmt.Sprintf("GHA %6.2f°  Dec %+6.2f°  alt %+5.1f°  az %5.1f°", gha, dec, pos.Altitude, pos.Azimuth)
		if pos.Altitude > 0 {
			px, py := projectAltAz(pos.Altitude, pos.Azimuth, cx, cy, R)
			drawReticle(c, px, py, cyanCol)
			placeLabel(px, py, 10, name, cyanCol)
		}
	}

	if sun.Altitude > 0 {
		px, py := projectAltAz(sun.Altitude, sun.Azimuth, cx, cy, R)
		c.Circle(px, py, 7.5, color.RGBA{0xff, 0xb7, 0x03, 0x66})
		c.Circle(px, py, 4.5, color.RGBA{0xff, 0xe1, 0x69, 0xff})
		placeLabel(px, py, 8, "Sun", color.RGBA{0xff, 0xe1, 0x69, 0xff})
	}
	if moon.Altitude > 0 {
		px, py := projectAltAz(moon.Altitude, moon.Azimuth, cx, cy, R)
		c.MoonDisc(px, py, 5.5, phase.Illumination, phase.Waxing,
			color.RGBA{0xec, 0xf2, 0xf8, 0xff}, color.RGBA{0x2a, 0x35, 0x48, 0xff})
		placeLabel(px, py, 8, "Moon", color.RGBA{0xd8, 0xe4, 0xf2, 0xff})
	}

	planets := astro.Planets(at, site.Lat, site.Lon)
	var upPlanets []astro.PlanetState
	for _, p := range planets {
		if p.Altitude <= 0 {
			continue
		}
		upPlanets = append(upPlanets, p)
		px, py := projectAltAz(p.Altitude, p.Azimuth, cx, cy, R)
		pcol := starColorRGBA(p.BV, 1.0)
		c.Ring(px, py, 5.2, 1.3, goldCol)
		c.Circle(px, py, 2.5, pcol)
		if labelMode != 2 && !(sel.kind == "planet" && sel.planet == p.Name) {
			placeLabel(px, py, 8, string(p.Name), goldCol)
		}
	}

	sort.Slice(visNav, func(i, j int) bool { return visNav[i].vmag < visNav[j].vmag })
	labelCol := color.RGBA{0xb8, 0xd0, 0xeb, 0xff}
	if labelMode != 2 {
		maxLabels := 9
		maxV := 1.6
		if labelMode == 1 {
			maxLabels = 18
			maxV = 2.6
		}
		shown := 0
		for _, ls := range visNav {
			if ls.vmag > maxV || ls.alt < 5 {
				continue
			}
			if sel.kind == "star" && sel.star.Name == ls.name {
				continue
			}
			if placeLabel(ls.x, ls.y, 5, ls.name, labelCol) {
				shown++
				if shown >= maxLabels {
					break
				}
			}
		}
	}

	// Right-hand almanac readout card.
	const rx = domeCardX
	c.RoundedRect(rx, 16, domeW-16, domeH-16, 8, color.RGBA{0x12, 0x19, 0x25, 0xff})
	loc := site.location()
	local := at.In(loc)
	textCol := color.RGBA{0xe4, 0xe8, 0xee, 0xff}
	muteCol := color.RGBA{0x90, 0xa2, 0xb8, 0xff}

	c.Text(rx+14, 28, 1, -1, site.Name, textCol)
	c.Text(rx+14, 45, 1, -1, fmt.Sprintf("Lat %+.2f° Lon %+.2f° · V <= %.1f (%d stars)", site.Lat, site.Lon, limitMag, starCount), muteCol)
	c.Text(rx+14, 64, 1, -1, fmt.Sprintf("%s  (%s)", local.Format("2006-01-02 15:04 MST"), at.UTC().Format("15:04 UTC")), cyanCol)
	c.Text(rx+14, 82, 1, -1, fmt.Sprintf("Aries GHA %6.2f°   LST %6.2f°", astro.SiderealTime(at), astro.LocalSiderealTime(at, site.Lon)), textCol)
	c.Text(rx+14, 100, 1, -1, fmt.Sprintf("Sun %+.1f°/%03.0f° · Moon %+.1f° (%s %.0f%%)",
		sun.Altitude, sun.Azimuth, moon.Altitude, phase.Name, phase.Illumination*100), muteCol)

	y := 124
	if selTitle != "" {
		c.RoundedRect(rx+10, float64(y-3), domeW-26, float64(y+31), 5, color.RGBA{0x18, 0x26, 0x38, 0xff})
		c.Text(rx+16, y+1, 1, -1, selTitle, cyanCol)
		c.Text(rx+16, y+16, 1, -1, selDetail, textCol)
		y += 40
	}

	c.Text(rx+14, y, 1, -1, "VISIBLE PLANETS", goldCol)
	y += 17
	if len(upPlanets) == 0 {
		c.Text(rx+18, y, 1, -1, "none above horizon", muteCol)
		y += 16
	} else {
		for _, p := range upPlanets {
			rowCol := textCol
			if sel.kind == "planet" && sel.planet == p.Name {
				rowCol = cyanCol
			}
			c.Text(rx+18, y, 1, -1, fmt.Sprintf("%-8s alt %+5.1f°  az %5.1f°  V %+4.1f", p.Name, p.Altitude, p.Azimuth, p.Vmag), rowCol)
			y += 15
		}
	}

	y += 10
	c.Text(rx+14, y, 1, -1, "BRIGHTEST NAVIGATIONAL STARS UP", cyanCol)
	y += 17
	for i := 0; i < len(visNav) && y < domeH-28; i++ {
		s := visNav[i]
		rowCol := textCol
		if sel.kind == "star" && sel.star.Name == s.name {
			rowCol = goldCol
		}
		c.Text(rx+18, y, 1, -1, fmt.Sprintf("%-14s alt %+5.1f°  az %5.1f°  V %+4.2f", s.name, s.alt, s.az, s.vmag), rowCol)
		y += 15
	}

	return c.Img
}

var (
	domeRim    = lipgloss.NewStyle().Foreground(lipgloss.Color("#4b6282"))
	domeBright = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff")).Bold(true)
	domeDim    = lipgloss.NewStyle().Foreground(lipgloss.Color("#7d92ad"))
	domePlanet = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffd166")).Bold(true)
)

// textSkyDome renders a compact ASCII/Unicode stereographic planisphere for cell mode.
func textSkyDome(site sitePreset, at time.Time, limitMag float64, rows int) string {
	radY := max(6, min(11, (rows-2)/2))
	radX := radY * 2
	w, h := radX*2+3, radY*2+3
	cells := make([][]string, h)
	for y := 0; y < h; y++ {
		cells[y] = make([]string, w)
		for x := 0; x < w; x++ {
			dx := float64(x-radX-1) / float64(radX)
			dy := float64(y-radY-1) / float64(radY)
			d := math.Hypot(dx, dy)
			if math.Abs(d-1.0) < 0.08 {
				cells[y][x] = domeRim.Render("·")
			} else {
				cells[y][x] = " "
			}
		}
	}
	cells[0][radX+1] = domeRim.Render("N")
	cells[h-1][radX+1] = domeRim.Render("S")
	cells[radY+1][0] = domeRim.Render("E")
	cells[radY+1][w-1] = domeRim.Render("W")

	frame := astro.NewStarFrame(at, site.Lat, site.Lon)
	frame.ForEachCatalogStar(min(limitMag, 4.2), func(s astro.Star, e, n, u float64) {
		if u <= 0 {
			return
		}
		px, py := projectDome(e, n, u, float64(radX+1), float64(radY+1), float64(radY))
		ix := int(math.Round(float64(radX+1) + (px-float64(radX+1))*2))
		iy := int(math.Round(py))
		if ix <= 0 || ix >= w-1 || iy <= 0 || iy >= h-1 {
			return
		}
		if s.Vmag <= 1.5 {
			cells[iy][ix] = domeBright.Render("★")
		} else if cells[iy][ix] == " " {
			cells[iy][ix] = domeDim.Render("∙")
		}
	})
	for _, p := range astro.Planets(at, site.Lat, site.Lon) {
		if p.Altitude <= 0 {
			continue
		}
		px, py := projectAltAz(p.Altitude, p.Azimuth, float64(radX+1), float64(radY+1), float64(radY))
		ix := int(math.Round(float64(radX+1) + (px-float64(radX+1))*2))
		iy := int(math.Round(py))
		if ix > 0 && ix < w-1 && iy > 0 && iy < h-1 {
			cells[iy][ix] = domePlanet.Render(string(p.Name[:1]))
		}
	}

	var b strings.Builder
	for y := 0; y < h; y++ {
		if y > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strings.Join(cells[y], ""))
	}
	return b.String()
}
