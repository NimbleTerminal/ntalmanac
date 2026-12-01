// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"fmt"
	"image/color"
	"math"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/NimbleMarkets/ntcharts3d"
	nt3dmath "nimbleterminal.dev/nt3d/math"
	"nimbleterminal.dev/ntalmanac/astro"
)

// The three stars of the fix, and their circles and rays, in this order.
var triadColors = [3]uint32{0xffd166ff, 0x4dd8f0ff, 0x8de3b6ff}

const (
	colGraticule = 0x34465cff
	colEquator   = 0x5b7a9eff
	colObserver  = 0xffffffff
	colSelected  = 0xff7ad9ff
	colSun       = 0xffe08aff
	colMoon      = 0xd9e2f2ff
	colPlanet    = 0xf4a261ff
	colTerminus  = 0x8a7a3cff
	colDim       = 0x6b7c93ff
	colHorizon   = 0x4dd8f0ff
	colMeridian  = 0x5b7a9eff
	colNorth     = 0xff6b6bff
)

var (
	chartBackground = color.RGBA{0x0b, 0x10, 0x18, 0xff}
	earthColor      = color.RGBA{0x14, 0x26, 0x40, 0xff}
	groundColor     = color.RGBA{0x12, 0x1c, 0x2a, 0xff}
)

func rad(deg float64) float64 { return deg * math.Pi / 180 }

// onSphere returns the point of the unit sphere at latitude lat and east longitude lon, in
// degrees: x toward 0° on the equator, y toward 90° east, z toward the north pole.
func onSphere(lat, lon float64) [3]float64 {
	return [3]float64{math.Cos(rad(lat)) * math.Cos(rad(lon)), math.Cos(rad(lat)) * math.Sin(rad(lon)), math.Sin(rad(lat))}
}

func vec(p [3]float64, r float64) nt3dmath.Vec3 {
	return nt3dmath.Vec3{X: float32(p[0] * r), Y: float32(p[1] * r), Z: float32(p[2] * r)}
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit(a [3]float64) [3]float64 {
	n := math.Sqrt(dot(a, a))
	if n == 0 {
		return a
	}
	return [3]float64{a[0] / n, a[1] / n, a[2] / n}
}

// polyline is a chain of points collected as the independent segments ntcharts3d.Lines wants.
type polyline struct {
	start, end []nt3dmath.Vec3
	color      []uint32
	labels     []string
}

func (p *polyline) add(pts []nt3dmath.Vec3, col uint32, label string) {
	for i := 1; i < len(pts); i++ {
		p.start = append(p.start, pts[i-1])
		p.end = append(p.end, pts[i])
		p.color = append(p.color, col)
		p.labels = append(p.labels, label)
	}
}

func (p *polyline) lines(width float32) ntcharts3d.Lines {
	return ntcharts3d.Lines{Start: p.start, End: p.end, Width: width, Color: p.color, Labels: p.labels}
}

// smallCircle returns the circle of points on the sphere of radius r that lie angular distance
// radiusDeg from center (a unit vector), closed, in n segments.
func smallCircle(center [3]float64, radiusDeg, r float64, n int) []nt3dmath.Vec3 {
	helper := [3]float64{0, 0, 1}
	if math.Abs(center[2]) > 0.9 {
		helper = [3]float64{1, 0, 0}
	}
	u := unit(cross(center, helper))
	v := cross(center, u)
	cr, sr := math.Cos(rad(radiusDeg)), math.Sin(rad(radiusDeg))
	pts := make([]nt3dmath.Vec3, 0, n+1)
	for i := 0; i <= n; i++ {
		a := 2 * math.Pi * float64(i) / float64(n)
		ca, sa := math.Cos(a), math.Sin(a)
		pts = append(pts, vec([3]float64{
			center[0]*cr + (u[0]*ca+v[0]*sa)*sr,
			center[1]*cr + (u[1]*ca+v[1]*sa)*sr,
			center[2]*cr + (u[2]*ca+v[2]*sa)*sr,
		}, r))
	}
	return pts
}

// mesh is a custom ntcharts3d series: lit triangles of one color, or of a picture.
type mesh struct {
	name string
	geom ntcharts3d.Geometry
}

func (m mesh) Name() string                                             { return m.name }
func (m mesh) Geometry(ntcharts3d.Palette) (ntcharts3d.Geometry, error) { return m.geom, nil }

// sphereMesh returns a sphere of radius r about the origin. With a texture it shows that picture
// and not col: a world image with longitude across, 180° W at the left, and latitude down from
// 90° N at the top.
func sphereMesh(name string, r float64, col color.RGBA, texture *ntcharts3d.Texture, unlit bool) mesh {
	const stacks, slices = 36, 72
	var g ntcharts3d.Geometry
	for i := 0; i <= stacks; i++ {
		lat := -90 + 180*float64(i)/stacks
		for j := 0; j <= slices; j++ {
			// From 180° W round to 180° E, so the picture's two edges meet at the date line.
			p := onSphere(lat, -180+360*float64(j)/slices)
			g.Vertices = append(g.Vertices, ntcharts3d.Vertex{Position: vec(p, r), Normal: vec(p, 1), Color: col})
			if texture != nil {
				g.UV = append(g.UV, ntcharts3d.UV{U: float32(j) / slices, V: 1 - float32(i)/stacks})
			}
		}
	}
	for i := range stacks {
		for j := range slices {
			a := uint32(i*(slices+1) + j)
			b := a + slices + 1
			g.Indices = append(g.Indices, a, a+1, b, a+1, b+1, b)
		}
	}
	if texture != nil {
		g.Material = &ntcharts3d.Material{Texture: texture, Unlit: unlit}
	}
	g.Bounds = nt3dmath.AABB{Min: nt3dmath.Vec3{X: -1, Y: -1, Z: -1}, Max: nt3dmath.Vec3{X: 1, Y: 1, Z: 1}}
	return mesh{name, g}
}

// discMesh returns a disc of radius r in the plane z = 0, facing up.
func discMesh(name string, r float64, col color.RGBA) mesh {
	const n = 72
	var g ntcharts3d.Geometry
	up := nt3dmath.Vec3{Z: 1}
	g.Vertices = append(g.Vertices, ntcharts3d.Vertex{Normal: up, Color: col})
	for i := 0; i <= n; i++ {
		a := 2 * math.Pi * float64(i) / n
		g.Vertices = append(g.Vertices, ntcharts3d.Vertex{
			Position: nt3dmath.Vec3{X: float32(r * math.Cos(a)), Y: float32(r * math.Sin(a))}, Normal: up, Color: col})
	}
	for i := 1; i <= n; i++ {
		g.Indices = append(g.Indices, 0, uint32(i), uint32(i+1))
	}
	g.Bounds = nt3dmath.AABB{Min: nt3dmath.Vec3{X: -1, Y: -1, Z: -1}, Max: nt3dmath.Vec3{X: 1, Y: 1, Z: 1}}
	return mesh{name, g}
}

// scatter collects labelled points.
type scatter struct{ d ntcharts3d.Scatter }

func (s *scatter) add(p nt3dmath.Vec3, col uint32, size float32, label string) {
	s.d.X, s.d.Y, s.d.Z = append(s.d.X, p.X), append(s.d.Y, p.Y), append(s.d.Z, p.Z)
	s.d.Color = append(s.d.Color, col)
	s.d.Size = append(s.d.Size, size)
	s.d.Labels = append(s.d.Labels, label)
}

// geoPosition returns the unit vector of the point on the Earth a body is directly above (its
// geographic position): latitude equal to its declination, and longitude west of Greenwich equal
// to its Greenwich Hour Angle.
func geoPosition(gha, dec float64) [3]float64 { return onSphere(dec, -gha) }

func latLonLabel(p [3]float64) string {
	lat := math.Asin(math.Max(-1, math.Min(1, p[2]))) * 180 / math.Pi
	lon := math.Atan2(p[1], p[0]) * 180 / math.Pi
	ns, ew := "N", "E"
	if lat < 0 {
		ns, lat = "S", -lat
	}
	if lon < 0 {
		ew, lon = "W", -lon
	}
	return fmt.Sprintf("%.1f°%s %.1f°%s", lat, ns, lon, ew)
}

// sunGeo returns the Sun's geographic position at t: the place where it is overhead.
func sunGeo(t time.Time) [3]float64 {
	// Found from altitudes alone: the latitude is the Sun's altitude at the north pole, and the
	// longitude is where on the equator the Sun stands highest.
	dec := astro.Sun(t, 90, 0).Altitude // refraction is under 0.01° of this except near the horizon
	best, bestAlt := 0.0, -91.0
	for lon := -180.0; lon < 180; lon += 0.5 {
		if a := astro.Sun(t, 0, lon).Altitude; a > bestAlt {
			best, bestAlt = lon, a
		}
	}
	for lon := best - 0.5; lon <= best+0.5; lon += 0.01 {
		if a := astro.Sun(t, 0, lon).Altitude; a > bestAlt {
			best, bestAlt = lon, a
		}
	}
	return onSphere(dec, best)
}

// moonEquatorial returns the Moon's Greenwich hour angle and declination at t, in degrees, from
// its ecliptic place and the mean obliquity of the ecliptic (the library does not export them).
func moonEquatorial(t time.Time) (gha, dec float64) {
	e := astro.MoonEcliptic(t)
	centuries := (float64(t.Unix())/86400 + 2440587.5 - 2451545) / 36525
	eps := rad(23.439291 - 0.0130042*centuries)
	lon, lat := rad(e.Longitude), rad(e.Latitude)
	ra := math.Atan2(math.Sin(lon)*math.Cos(eps)-math.Tan(lat)*math.Sin(eps), math.Cos(lon)) * 180 / math.Pi
	dec = math.Asin(math.Sin(lat)*math.Cos(eps)+math.Cos(lat)*math.Sin(eps)*math.Sin(lon)) * 180 / math.Pi
	return math.Mod(astro.SiderealTime(t)-ra+720, 360), dec
}

// moonSize is how large to draw the Moon's dot: larger the nearer it is, with the difference
// exaggerated, since a perigee Moon is only a seventh wider than an apogee one.
func moonSize(t time.Time) float32 {
	return float32(8 + 45*(meanMoonKm/astro.MoonDistance(t)-1))
}

func moonLabel(t time.Time) string {
	p := astro.MoonPhase(t)
	return fmt.Sprintf("%s, %.0f%% lit, %s km", p.Name, p.Illumination*100, thousands(astro.MoonDistance(t)))
}

// buildGlobe fills chart with the Earth, shown as earth says, and the circles of equal altitude
// of a fix. Each star
// is directly above one point of the Earth, its geographic position; an observer who measures
// the star's altitude is somewhere on the circle around that point whose radius is 90° less the
// altitude. Three stars give three circles through the observer.
func buildGlobe(chart *ntcharts3d.Model, earth earthStyle, lat, lon float64, at time.Time, triad [3]navSight, all []navSight, selected string) []tea.Cmd {
	observer := onSphere(lat, lon)
	sun := sunGeo(at)
	// A picture that cannot be read leaves the plain globe. The toon picture has its day and
	// night drawn into it, so the chart's light is kept off it.
	texture, _ := earthTexture(earth, sun)
	cmds := []tea.Cmd{chart.SetSeries(sphereMesh("earth", 0.985, earthColor, texture, earth == earthToon))}

	var grid polyline
	for g := -180; g < 180; g += 30 {
		col := uint32(colGraticule)
		if g == 0 {
			col = colEquator
		}
		var pts []nt3dmath.Vec3
		for l := -90; l <= 90; l += 5 {
			pts = append(pts, vec(onSphere(float64(l), float64(g)), 1))
		}
		grid.add(pts, col, fmt.Sprintf("meridian %d°", g))
	}
	for l := -60; l <= 60; l += 30 {
		col := uint32(colGraticule)
		if l == 0 {
			col = colEquator
		}
		var pts []nt3dmath.Vec3
		for g := -180; g <= 180; g += 5 {
			pts = append(pts, vec(onSphere(float64(l), float64(g)), 1))
		}
		grid.add(pts, col, fmt.Sprintf("parallel %d°", l))
	}
	cmds = append(cmds, chart.SetLines("graticule", grid.lines(1)))

	// Day and night: the circle on which the Sun is on the horizon.
	var term polyline
	term.add(smallCircle(sun, 90, 1.001, 180), colTerminus, "sunrise and sunset line")
	cmds = append(cmds, chart.SetLines("terminator", term.lines(1)))

	var circles polyline
	var pts scatter
	pts.add(vec(sun, 1.01), colSun, 9, "Sun overhead at "+latLonLabel(sun))
	moonGHA, moonDec := moonEquatorial(at)
	moon := geoPosition(moonGHA, moonDec)
	pts.add(vec(moon, 1.01), colMoon, moonSize(at), fmt.Sprintf("Moon overhead at %s (%s)", latLonLabel(moon), moonLabel(at)))
	for _, s := range all {
		gp := geoPosition(s.gha, s.dec)
		if s.star.Name == selected {
			zd := math.Acos(math.Max(-1, math.Min(1, dot(gp, observer)))) * 180 / math.Pi
			circles.add(smallCircle(gp, zd, 1.004, 180), colSelected, fmt.Sprintf("%s: altitude %.1f° here", s.star.Name, 90-zd))
			pts.add(vec(gp, 1.01), colSelected, 7, fmt.Sprintf("%s is overhead at %s", s.star.Name, latLonLabel(gp)))
		} else if dot(gp, observer) > 0 {
			pts.add(vec(gp, 1.005), colDim, 3, fmt.Sprintf("%s is overhead at %s", s.star.Name, latLonLabel(gp)))
		}
	}
	for i, s := range triad {
		if s.star.Name == "" {
			continue
		}
		gp := geoPosition(s.gha, s.dec)
		zd := math.Acos(math.Max(-1, math.Min(1, dot(gp, observer)))) * 180 / math.Pi
		label := fmt.Sprintf("%s: altitude %.1f° on this circle", s.star.Name, 90-zd)
		circles.add(smallCircle(gp, zd, 1.003, 180), triadColors[i], label)
		pts.add(vec(gp, 1.01), triadColors[i], 7, fmt.Sprintf("%s is overhead at %s", s.star.Name, latLonLabel(gp)))
	}
	if len(circles.start) > 0 {
		cmds = append(cmds, chart.SetLines("circles", circles.lines(3)))
	}
	pts.add(vec(observer, 1.012), colObserver, 6, "You are here: "+latLonLabel(observer))
	return append(cmds, chart.SetScatter("positions", pts.d))
}

// horizonPoint returns the point of the unit sky sphere at altitude alt and azimuth az, in the
// observer's frame: x east, y north, z up.
func horizonPoint(alt, az float64) [3]float64 {
	return [3]float64{math.Cos(rad(alt)) * math.Sin(rad(az)), math.Cos(rad(alt)) * math.Cos(rad(az)), math.Sin(rad(alt))}
}

// buildSphere fills chart with the sky as the observer sees it: the horizon, the meridian, the
// celestial equator and pole, every navigational star that is up, the Sun, Moon and planets,
// and a ray to each star of the fix.
func buildSphere(chart *ntcharts3d.Model, lat, lon float64, at time.Time, triad [3]navSight, all []navSight, selected string) []tea.Cmd {
	cmds := []tea.Cmd{chart.SetSeries(discMesh("ground", 1, groundColor))}

	var ref polyline
	ref.add(smallCircle([3]float64{0, 0, 1}, 90, 1, 180), colHorizon, "horizon")
	var meridian []nt3dmath.Vec3
	for a := 0; a <= 180; a += 3 {
		// From north on the horizon, over the zenith, to south.
		meridian = append(meridian, vec([3]float64{0, math.Cos(rad(float64(a))), math.Sin(rad(float64(a)))}, 1))
	}
	ref.add(meridian, colMeridian, "meridian")
	pole := horizonPoint(lat, 0)
	if lat < 0 {
		pole = horizonPoint(-lat, 180)
	}
	ref.add(smallCircle(pole, 90, 1, 180), colGraticule, "celestial equator")
	ref.add([]nt3dmath.Vec3{{}, vec(pole, 1.08)}, colMeridian, "toward the celestial pole")
	ref.add([]nt3dmath.Vec3{vec(horizonPoint(0, 0), 0.82), vec(horizonPoint(0, 0), 1.2)}, colNorth, "north")
	for _, az := range []float64{90, 180, 270} {
		ref.add([]nt3dmath.Vec3{vec(horizonPoint(0, az), 1), vec(horizonPoint(0, az), 1.06)}, colHorizon, map[float64]string{90: "east", 180: "south", 270: "west"}[az])
	}
	cmds = append(cmds, chart.SetLines("reference", ref.lines(1)))

	var pts scatter
	var rays polyline
	for _, s := range all {
		if s.pos.Altitude <= 0 {
			continue
		}
		r, g, b := astro.StarRGB(s.star.BV)
		col := uint32(r*255)<<24 | uint32(g*255)<<16 | uint32(b*255)<<8 | 0xff
		size := float32(math.Max(2, 6-1.3*s.star.Vmag))
		label := fmt.Sprintf("%s: altitude %.1f°, azimuth %.1f°", s.star.Name, s.pos.Altitude, s.pos.Azimuth)
		p := horizonPoint(s.pos.Altitude, s.pos.Azimuth)
		if s.star.Name == selected {
			col, size = colSelected, size+3
			rays.add([]nt3dmath.Vec3{{}, vec(p, 1)}, colSelected, label)
		}
		pts.add(vec(p, 1), col, size, label)
	}
	for i, s := range triad {
		if s.star.Name == "" || s.pos.Altitude <= 0 {
			continue
		}
		p := horizonPoint(s.pos.Altitude, s.pos.Azimuth)
		label := fmt.Sprintf("%s: altitude %.1f°, azimuth %.1f°", s.star.Name, s.pos.Altitude, s.pos.Azimuth)
		rays.add([]nt3dmath.Vec3{{}, vec(p, 1)}, triadColors[i], label)
		// Its bearing on the ground, so the spread of the three in azimuth can be seen.
		rays.add([]nt3dmath.Vec3{{}, vec(horizonPoint(0, s.pos.Azimuth), 1)}, triadColors[i], fmt.Sprintf("%s bears %.0f°", s.star.Name, s.pos.Azimuth))
		pts.add(vec(p, 1), triadColors[i], 8, label)
	}
	if sun := astro.Sun(at, lat, lon); sun.Altitude > 0 {
		pts.add(vec(horizonPoint(sun.Altitude, sun.Azimuth), 1), colSun, 11, fmt.Sprintf("Sun: altitude %.1f°, azimuth %.1f°", sun.Altitude, sun.Azimuth))
	}
	if moon := astro.Moon(at, lat, lon); moon.Altitude > 0 {
		pts.add(vec(horizonPoint(moon.Altitude, moon.Azimuth), 1), colMoon, moonSize(at), fmt.Sprintf("Moon: altitude %.1f°, azimuth %.1f° (%s)", moon.Altitude, moon.Azimuth, moonLabel(at)))
	}
	for _, p := range astro.Planets(at, lat, lon) {
		if p.Altitude > 0 {
			pts.add(vec(horizonPoint(p.Altitude, p.Azimuth), 1), colPlanet, 6, fmt.Sprintf("%s: altitude %.1f°, azimuth %.1f°", p.Name, p.Altitude, p.Azimuth))
		}
	}
	pts.add(nt3dmath.Vec3{}, colObserver, 4, "You are here")
	cmds = append(cmds, chart.SetScatter("sky", pts.d))
	if len(rays.start) > 0 {
		cmds = append(cmds, chart.SetLines("sights", rays.lines(2)))
	}
	return cmds
}
