// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// PlanetName identifies one of the five classical naked-eye planets.
type PlanetName string

const (
	Mercury PlanetName = "Mercury"
	Venus   PlanetName = "Venus"
	Mars    PlanetName = "Mars"
	Jupiter PlanetName = "Jupiter"
	Saturn  PlanetName = "Saturn"
)

// PlanetState describes a naked-eye planet's apparent place and brightness at one instant.
type PlanetState struct {
	Name PlanetName
	Position
	RA         float64 // Apparent right ascension of date in degrees, [0, 360)
	Dec        float64 // Apparent declination of date in degrees, [-90, 90]
	GHA        float64 // Greenwich Hour Angle in degrees, [0, 360)
	DistanceAU float64 // Geocentric distance in astronomical units
	Vmag       float64 // Approximate visual magnitude
	BV         float64 // Characteristic B-V color index
}

type keplerian struct {
	a, e, inc, meanLon, lonPeri, lonNode       float64
	da, de, dInc, dMeanLon, dLonPeri, dLonNode float64
	bv                                         float64
}

// NASA JPL Standish & Williams Keplerian elements and centennial rates for J2000.0 ecliptic and
// equinox (valid 1800–2050 AD; public domain). Source URL and check date are in SOURCE.md.
var (
	earthOrbit = keplerian{
		a: 1.00000261, e: 0.01671123, inc: -0.00001531, meanLon: 100.46457166, lonPeri: 102.93768193, lonNode: 0,
		da: 0.00000562, de: -0.00004392, dInc: -0.01294668, dMeanLon: 35999.37244981, dLonPeri: 0.32327364, dLonNode: 0,
	}

	planetOrbits = [5]struct {
		name PlanetName
		orb  keplerian
	}{
		{Mercury, keplerian{
			a: 0.38709927, e: 0.20563593, inc: 7.00497902, meanLon: 252.25032350, lonPeri: 77.45779628, lonNode: 48.33076593,
			da: 0.00000037, de: 0.00001906, dInc: -0.00594749, dMeanLon: 149472.67411175, dLonPeri: 0.16047689, dLonNode: -0.12534081,
			bv: 0.93,
		}},
		{Venus, keplerian{
			a: 0.72333566, e: 0.00677672, inc: 3.39467605, meanLon: 181.97909950, lonPeri: 131.60246718, lonNode: 76.67984255,
			da: 0.00000390, de: -0.00004107, dInc: -0.00078890, dMeanLon: 58517.81538729, dLonPeri: 0.00268329, dLonNode: -0.27769418,
			bv: 0.82,
		}},
		{Mars, keplerian{
			a: 1.52371034, e: 0.09339410, inc: 1.84969142, meanLon: -4.55343205, lonPeri: -23.94362959, lonNode: 49.55953891,
			da: 0.00001847, de: 0.00007882, dInc: -0.00813131, dMeanLon: 19140.30268499, dLonPeri: 0.44441088, dLonNode: -0.29257343,
			bv: 1.36,
		}},
		{Jupiter, keplerian{
			a: 5.20288700, e: 0.04838624, inc: 1.30439695, meanLon: 34.39644051, lonPeri: 14.72847983, lonNode: 100.47390909,
			da: -0.00011607, de: -0.00013253, dInc: -0.00183714, dMeanLon: 3034.74612775, dLonPeri: 0.21252668, dLonNode: 0.20469106,
			bv: 0.83,
		}},
		{Saturn, keplerian{
			a: 9.53667594, e: 0.05386179, inc: 2.48599187, meanLon: 49.95424423, lonPeri: 92.59887831, lonNode: 113.66242448,
			da: -0.00125060, de: -0.00050991, dInc: 0.00193609, dMeanLon: 1222.49362201, dLonPeri: -0.41897216, dLonNode: -0.28867794,
			bv: 1.04,
		}},
	}
)

const (
	epsJ2000     = 23.43929111       // J2000 obliquity in degrees
	lightSpeedAU = 173.1446326846693 // speed of light in AU/day
)

// heliocentricJ2000Ecl returns a planet's J2000 heliocentric ecliptic coordinates (AU) at T
// Julian centuries from J2000.0 (TT).
func heliocentricJ2000Ecl(k keplerian, T float64) (x, y, z, r float64) {
	T = math.Max(-100, math.Min(100, T))
	a := float64(k.da*T) + k.a
	e := float64(k.de*T) + k.e
	inc := float64(k.dInc*T) + k.inc
	L := float64(k.dMeanLon*T) + k.meanLon
	wbar := float64(k.dLonPeri*T) + k.lonPeri
	node := float64(k.dLonNode*T) + k.lonNode
	w := wbar - node

	M := norm360(L - wbar)
	if M > 180 {
		M -= 360
	}
	mRad := M * deg2rad
	E := mRad + e*math.Sin(mRad)
	for i := 0; i < 6; i++ {
		dM := mRad - (E - e*math.Sin(E))
		E += dM / (1 - e*math.Cos(E))
	}
	xp := a * (math.Cos(E) - e)
	yp := a * math.Sqrt(1-e*e) * math.Sin(E)
	r = math.Hypot(xp, yp)

	cw, sw := cosd(w), sind(w)
	cn, sn := cosd(node), sind(node)
	ci, si := cosd(inc), sind(inc)

	x = (cw*cn-sw*sn*ci)*xp + (-sw*cn-cw*sn*ci)*yp
	y = (cw*sn+sw*cn*ci)*xp + (-sw*sn+cw*cn*ci)*yp
	z = (sw*si)*xp + (cw*si)*yp
	return x, y, z, r
}

func planetMagnitude(name PlanetName, rSun, delta, rEarth float64, geoEq [3]float64) float64 {
	// Phase angle α in degrees between Sun and Earth as seen from the planet.
	cosAlpha := (rSun*rSun + delta*delta - rEarth*rEarth) / (2 * rSun * delta)
	alpha := math.Acos(math.Max(-1, math.Min(1, cosAlpha))) * rad2deg
	distTerm := 5 * math.Log10(math.Max(1e-9, rSun*delta))

	switch name {
	case Mercury:
		return -0.42 + distTerm + alpha*(0.0380+alpha*(-0.000273+alpha*0.000002))
	case Venus:
		return -4.40 + distTerm + alpha*(0.0009+alpha*(0.000239-alpha*0.00000065))
	case Mars:
		return -1.52 + distTerm + 0.016*alpha
	case Jupiter:
		return -9.40 + distTerm + 0.005*alpha
	case Saturn:
		// Ring tilt B relative to Saturn's J2000 north pole (RA 40.59°, Dec 83.54°).
		px := cosd(83.54) * cosd(40.59)
		py := cosd(83.54) * sind(40.59)
		pz := sind(83.54)
		sinB := math.Abs(geoEq[0]*px + geoEq[1]*py + geoEq[2]*pz)
		return -8.88 + distTerm + 0.044*alpha - 2.60*sinB + 1.25*sinB*sinB
	default:
		return 0
	}
}

// planetFrame is what every planet's place at one instant shares: the time arguments, the Earth's
// heliocentric position, the aberration and the rotation to the equator and equinox of date.
type planetFrame struct {
	jd, T, gast        float64 // Julian Day (UT), Julian centuries of TT from J2000.0, Greenwich apparent sidereal time
	ex, ey, ez, rEarth float64 // the Earth, J2000 heliocentric ecliptic (AU), and its distance from the Sun
	aberr              [3]float64
	mTrue              [9]float64
}

func newPlanetFrame(t time.Time) planetFrame {
	jd := julianDay(t)
	je := jde(jd)
	f := planetFrame{jd: jd, T: (je - 2451545) / 36525, gast: siderealTime(jd), aberr: annualAberrationJ2000(je), mTrue: j2000ToTrueMatrix(je)}
	f.ex, f.ey, f.ez, f.rEarth = heliocentricJ2000Ecl(earthOrbit, f.T)
	return f
}

// planet returns the state of planetOrbits[idx] seen from (lat, lon).
func (f planetFrame) planet(idx int, lat, lon float64) PlanetState {
	jd, T, gast := f.jd, f.T, f.gast
	ex, ey, ez, rEarth, aberr, mTrue := f.ex, f.ey, f.ez, f.rEarth, f.aberr, f.mTrue
	entry := planetOrbits[idx]
	px, py, pz, rSun := heliocentricJ2000Ecl(entry.orb, T)
	dx, dy, dz := px-ex, py-ey, pz-ez
	dist := math.Sqrt(float64(dx*dx) + float64(dy*dy) + float64(dz*dz))

	// One-step light-time iteration: evaluate the planet at emission time T - τ.
	tauCent := (dist / lightSpeedAU) / 36525
	px, py, pz, rSun = heliocentricJ2000Ecl(entry.orb, T-tauCent)
	dx, dy, dz = px-ex, py-ey, pz-ez
	dist = math.Sqrt(float64(dx*dx) + float64(dy*dy) + float64(dz*dz))
	inv := 1 / dist
	uxEcl, uyEcl, uzEcl := dx*inv, dy*inv, dz*inv

	// J2000 ecliptic -> J2000 equatorial.
	ce0, se0 := cosd(epsJ2000), sind(epsJ2000)
	x0 := uxEcl
	y0 := float64(uyEcl*ce0) - float64(uzEcl*se0)
	z0 := float64(uyEcl*se0) + float64(uzEcl*ce0)
	geoEq := [3]float64{x0, y0, z0}

	// Annual aberration + normalization.
	x := x0 + aberr[0]
	y := y0 + aberr[1]
	z := z0 + aberr[2]
	n := 1 / math.Sqrt(float64(x*x)+float64(y*y)+float64(z*z))
	x, y, z = x*n, y*n, z*n

	// Precess & nutate to apparent true equator and equinox of date.
	xt, yt, zt := mulMatVec(mTrue, x, y, z)
	ra := norm360(math.Atan2(yt, xt) * rad2deg)
	dec := math.Asin(math.Max(-1, math.Min(1, zt))) * rad2deg
	gha := norm360(gast - ra)

	// Geocentric horizontal + tiny equatorial horizontal parallax + standard refraction.
	alt, az, _ := horizontal(jd, ra, dec, lat, lon)
	parDeg := math.Asin(earthRadius/(dist*auKm)) * rad2deg
	alt -= parDeg * cosd(alt)

	return PlanetState{
		Name:       entry.name,
		Position:   apparent(alt, az),
		RA:         ra,
		Dec:        dec,
		GHA:        gha,
		DistanceAU: dist,
		Vmag:       planetMagnitude(entry.name, rSun, dist, rEarth, geoEq),
		BV:         entry.orb.bv,
	}
}

// Planets returns the apparent positions and magnitudes of Mercury, Venus, Mars, Jupiter, and
// Saturn at t seen from (lat, lon) in degrees.
func Planets(t time.Time, lat, lon float64) [5]PlanetState {
	f := newPlanetFrame(t)
	var out [5]PlanetState
	for i := range out {
		out[i] = f.planet(i, lat, lon)
	}
	return out
}

// Planet returns the apparent position and magnitude of a named naked-eye planet (case-insensitive:
// Mercury, Venus, Mars, Jupiter, or Saturn) at t seen from (lat, lon). An unknown planet returns an
// error naming it and listing the supported planets.
func Planet(name PlanetName, t time.Time, lat, lon float64) (PlanetState, error) {
	key := strings.ToLower(strings.TrimSpace(string(name)))
	for i := 0; i < len(planetOrbits); i++ {
		if strings.ToLower(string(planetOrbits[i].name)) == key {
			return newPlanetFrame(t).planet(i, lat, lon), nil
		}
	}
	return PlanetState{}, fmt.Errorf("astro: unknown planet %q (available: Mercury, Venus, Mars, Jupiter, Saturn)", name)
}
