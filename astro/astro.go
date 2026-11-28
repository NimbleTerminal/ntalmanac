// Copyright (c) 2026 Neomantra Corp.

// Package astro computes the position of the Sun, Moon, naked-eye planets, and SKY2000 catalog
// stars in an observer's sky, sidereal time, the Moon's phase, and the times of sunrise, sunset,
// twilight, moonrise and moonset.
//
// The Sun follows the NOAA Solar Calculator equations (Meeus, Astronomical Algorithms, ch. 25, low
// precision); the Moon uses the largest periodic terms of Meeus ch. 47; planets follow NASA JPL
// Standish Keplerian elements (1800–2050); stars come from NASA GSFC's SKY2000 Master Catalog v5
// (V <= 6.5) reduced with proper motion, annual aberration, IAU 1976 precession, and nutation.
// Against USNO at Stamford, CT, sun events agree to within a minute, moon positions to a few
// hundredths of a degree, planet positions to under 0.02°, and navigational star positions to
// under 0.003°.
//
// The package also finds the equinoxes and solstices of a year (Seasons), the instants of the
// Moon's primary phases (MoonPhases) and of its perigees and apogees (MoonApsides), and places
// the Sun, Moon and planets on the ecliptic (SunEcliptic, MoonEcliptic, PlanetEcliptic). An
// Ecliptic place has a sign in the tropical zodiac, a sign in a sidereal zodiac under a named
// ayanamsa, and the IAU constellation actually behind it; the three usually differ. The signs
// are conventions with no accuracy to measure; the constellation boundaries are the IAU's.
//
// Latitudes are degrees north and longitudes degrees east (west is negative). Angles are degrees.
// Returned times are UTC.
package astro

import (
	"math"
	"time"
)

// Position is a body's place in the observer's sky.
type Position struct {
	// Altitude above the horizon in degrees, in [−90, 90]. It is apparent altitude: standard
	// atmospheric refraction is added when the geometric altitude is above −1°, tapering to none
	// at −2° so the altitude has no jump.
	Altitude float64
	// Azimuth in degrees clockwise from true north, in [0, 360).
	Azimuth float64
}

// Phase describes the Moon's phase as seen from Earth's center.
type Phase struct {
	// AgeDays estimates the days since new moon from the Sun–Moon elongation at the mean synodic
	// rate; it is in [0, 29.53).
	AgeDays float64
	// Illumination is the illuminated fraction of the Moon's disk, in [0, 1].
	Illumination float64
	// Waxing is true from new moon to full moon.
	Waxing bool
	// Name is one of eight phase names. The primary names "new moon", "first quarter", "full moon"
	// and "last quarter" apply within ±6° of elongation (about ±12 h) of the primary phase;
	// otherwise the Moon is "waxing crescent", "waxing gibbous", "waning gibbous" or
	// "waning crescent".
	Name string
}

const (
	deg2rad = math.Pi / 180
	rad2deg = 180 / math.Pi

	// deltaT is TT − UT in seconds, held at its 2026 value (USNO/IERS ≈ 69 s). Over decades the
	// error is a few seconds of time, a few thousandths of a degree for the Moon.
	deltaT = 69.2

	synodicMonth = 29.530588853 // days
	auKm         = 149597870.7
	earthRadius  = 6378.14 // km, Meeus
)

var (
	primaryPhases = [4]string{"new moon", "first quarter", "full moon", "last quarter"}
	// intermediatePhases[q] lies between primaryPhases[q] and primaryPhases[q+1].
	intermediatePhases = [4]string{"waxing crescent", "waxing gibbous", "waning gibbous", "waning crescent"}
)

// primaryPhaseWindow is how far (degrees of elongation) from a primary phase its name applies.
const primaryPhaseWindow = 6.0

// phaseName names the phase at Moon−Sun elongation e in [0, 360).
func phaseName(e float64) string {
	q := math.Round(e / 90)
	if math.Abs(e-q*90) <= primaryPhaseWindow {
		return primaryPhases[int(q)%4]
	}
	return intermediatePhases[int(e/90)]
}

func sind(x float64) float64 { return math.Sin(x * deg2rad) }
func cosd(x float64) float64 { return math.Cos(x * deg2rad) }

// norm360 reduces x to [0, 360).
func norm360(x float64) float64 {
	x = math.Mod(x, 360)
	if x < 0 {
		x += 360
	}
	if x >= 360 { // x was a tiny negative number
		x = 0
	}
	return x
}

// julianDay returns the Julian Day (UT) of t.
func julianDay(t time.Time) float64 {
	return float64(t.Unix())/86400 + float64(t.Nanosecond())/86400e9 + 2440587.5
}

// jde converts a Julian Day in UT to Terrestrial Time.
func jde(jd float64) float64 { return jd + deltaT/86400 }

// meanObliquity returns the mean obliquity of the ecliptic ε₀ in degrees at Terrestrial Time jde.
func meanObliquity(jde float64) float64 {
	T := (jde - 2451545) / 36525
	return 23 + (26+(21.448-T*(46.815+T*(0.00059-float64(T*0.001813))))/60)/60
}

// nutation returns the low-precision nutation in longitude Δψ and the corrected obliquity ε, in
// degrees, as the NOAA calculator uses them.
func nutation(jde float64) (dpsi, eps float64) {
	T := (jde - 2451545) / 36525
	omega := 125.04 - float64(1934.136*T)
	eps0 := meanObliquity(jde)
	return -0.00478 * sind(omega), eps0 + float64(0.00256*cosd(omega))
}

// sunEcliptic returns the Sun's apparent ecliptic longitude (degrees) and its distance (km).
func sunEcliptic(jde float64) (lambda, dist float64) {
	T := (jde - 2451545) / 36525
	L0 := 280.46646 + T*(36000.76983+float64(0.0003032*T))
	M := 357.52911 + T*(35999.05029-float64(0.0001537*T))
	e := 0.016708634 - T*(0.000042037+float64(0.0000001267*T))
	C := sind(M)*(1.914602-T*(0.004817+float64(0.000014*T))) +
		sind(2*M)*(0.019993-float64(0.000101*T)) + float64(0.000289*sind(3*M))
	trueLong := L0 + C
	nu := M + C
	R := 1.000001018 * (1 - e*e) / (1 + float64(e*cosd(nu)))
	omega := 125.04 - float64(1934.136*T)
	return norm360(trueLong - 0.00569 - float64(0.00478*sind(omega))), R * auKm
}

// toEquatorial converts apparent ecliptic coordinates to right ascension and declination (degrees).
func toEquatorial(lambda, beta, eps float64) (ra, dec float64) {
	ra = math.Atan2(sind(lambda)*cosd(eps)-math.Tan(beta*deg2rad)*sind(eps), cosd(lambda)) * rad2deg
	dec = math.Asin(sind(beta)*cosd(eps)+float64(cosd(beta)*sind(eps)*sind(lambda))) * rad2deg
	return norm360(ra), dec
}

// sunEquatorial returns the Sun's apparent right ascension and declination (degrees).
func sunEquatorial(jde float64) (ra, dec float64) {
	lambda, _ := sunEcliptic(jde)
	_, eps := nutation(jde)
	return toEquatorial(lambda, 0, eps)
}

// siderealTime returns the apparent sidereal time at Greenwich (degrees) for a Julian Day in UT.
func siderealTime(jd float64) float64 {
	d := jd - 2451545
	T := d / 36525
	gmst := 280.46061837 + float64(360.98564736629*d) + T*T*(0.000387933-T/38710000)
	dpsi, eps := nutation(jde(jd))
	return norm360(gmst + float64(dpsi*cosd(eps)))
}

// SiderealTime returns the Greenwich Apparent Sidereal Time (the Greenwich Hour Angle of Aries)
// at t, in degrees in [0, 360).
func SiderealTime(t time.Time) float64 {
	return siderealTime(julianDay(t))
}

// LocalSiderealTime returns the Local Apparent Sidereal Time at longitude lon (degrees east)
// at t, in degrees in [0, 360).
func LocalSiderealTime(t time.Time, lon float64) float64 {
	return norm360(siderealTime(julianDay(t)) + lon)
}

// annualAberrationJ2000 returns the first-order annual stellar aberration vector (radians) in J2000
// equatorial coordinates at Terrestrial Time jde, using the constant of aberration κ = 20.49552″.
func annualAberrationJ2000(jde float64) [3]float64 {
	T := (jde - 2451545) / 36525
	L0 := 280.46646 + T*(36000.76983+float64(0.0003032*T))
	M := 357.52911 + T*(35999.05029-float64(0.0001537*T))
	C := sind(M)*(1.914602-T*0.004817) + float64(0.019993*sind(2*M))
	sunLon := norm360(L0 + C)
	eps0 := meanObliquity(jde)
	const kappa = 20.49552 / 3600 * deg2rad
	vx := kappa * sind(sunLon)
	vyEcl := -kappa * cosd(sunLon)
	return [3]float64{vx, vyEcl * cosd(eps0), vyEcl * sind(eps0)}
}

// j2000ToTrueMatrix returns the 3×3 row-major rotation matrix mapping J2000.0 mean equatorial unit
// vectors to apparent true equator and equinox of date at Terrestrial Time jde (IAU 1976 Lieske
// precession, Meeus eq. 21.3, followed by nutation Δψ, ε).
func j2000ToTrueMatrix(jde float64) [9]float64 {
	T := (jde - 2451545) / 36525
	T2, T3 := T*T, T*T*T
	zeta := (2306.2181*T + 0.30188*T2 + 0.017998*T3) / 3600
	zAng := (2306.2181*T + 1.09468*T2 + 0.018203*T3) / 3600
	theta := (2004.3109*T - 0.42665*T2 - 0.041833*T3) / 3600

	cz, sz := cosd(zeta), sind(zeta)
	ct, st := cosd(theta), sind(theta)
	czz, szz := cosd(zAng), sind(zAng)

	eps0 := meanObliquity(jde)
	dpsi, eps := nutation(jde)
	ce0, se0 := cosd(eps0), sind(eps0)
	cp, sp := cosd(dpsi), sind(dpsi)
	ce, se := cosd(eps), sind(eps)

	apply := func(x, y, z float64) (float64, float64, float64) {
		x1, y1, z1 := float64(x*cz)-float64(y*sz), float64(x*sz)+float64(y*cz), z
		x2, y2, z2 := float64(x1*ct)-float64(z1*st), y1, float64(x1*st)+float64(z1*ct)
		x3, y3, z3 := float64(x2*czz)-float64(y2*szz), float64(x2*szz)+float64(y2*czz), z2
		xe, ye, ze := x3, float64(y3*ce0)+float64(z3*se0), float64(-y3*se0)+float64(z3*ce0)
		xn, yn, zn := float64(xe*cp)-float64(ye*sp), float64(xe*sp)+float64(ye*cp), ze
		return xn, float64(yn*ce) - float64(zn*se), float64(yn*se) + float64(zn*ce)
	}
	c0x, c0y, c0z := apply(1, 0, 0)
	c1x, c1y, c1z := apply(0, 1, 0)
	c2x, c2y, c2z := apply(0, 0, 1)
	return [9]float64{
		c0x, c1x, c2x,
		c0y, c1y, c2y,
		c0z, c1z, c2z,
	}
}

// mulMatVec multiplies row-major 3×3 matrix m by (x, y, z).
func mulMatVec(m [9]float64, x, y, z float64) (float64, float64, float64) {
	return float64(m[0]*x) + float64(m[1]*y) + float64(m[2]*z),
		float64(m[3]*x) + float64(m[4]*y) + float64(m[5]*z),
		float64(m[6]*x) + float64(m[7]*y) + float64(m[8]*z)
}

// trueEquatorialToENU rotates a true-of-date equatorial unit vector (xt, yt, zt) to local
// geometric horizon coordinates (east, north, up) at local apparent sidereal time lstDeg and
// latitude latDeg.
func trueEquatorialToENU(xt, yt, zt, lstDeg, latDeg float64) (east, north, up float64) {
	cl, sl := cosd(lstDeg), sind(lstDeg)
	clat, slat := cosd(latDeg), sind(latDeg)
	mer := float64(xt*cl) + float64(yt*sl)
	east = float64(-xt*sl) + float64(yt*cl)
	north = float64(zt*clat) - float64(mer*slat)
	up = float64(zt*slat) + float64(mer*clat)
	return east, north, up
}

// horizontal returns the geometric altitude and azimuth (degrees) of a body at (ra, dec) seen
// from (lat, lon) at Julian Day jd (UT), and its hour angle in (−180, 180].
func horizontal(jd, ra, dec, lat, lon float64) (alt, az, hourAngle float64) {
	H := norm360(siderealTime(jd) + lon - ra)
	if H > 180 {
		H -= 360
	}
	sinAlt := sind(lat)*sind(dec) + float64(cosd(lat)*cosd(dec)*cosd(H))
	alt = math.Asin(math.Max(-1, math.Min(1, sinAlt))) * rad2deg
	az = math.Atan2(-cosd(dec)*sind(H), sind(dec)*cosd(lat)-float64(cosd(dec)*cosd(H)*sind(lat))) * rad2deg
	return alt, norm360(az), H
}

// saemundsson returns the refraction (degrees) at geometric altitude alt by Sæmundsson's formula.
func saemundsson(alt float64) float64 {
	return math.Max(0, 1.02/math.Tan((alt+10.3/(alt+5.11))*deg2rad)/60)
}

// refraction returns the atmospheric refraction (degrees) for a geometric altitude: Sæmundsson's
// formula above −1°, tapered linearly to zero between −1° and −2° so that apparent altitude is
// continuous, and zero below −2°.
func refraction(alt float64) float64 {
	switch {
	case alt > -1:
		return saemundsson(alt)
	case alt > -2:
		return saemundsson(-1) * (alt + 2)
	default:
		return 0
	}
}

func apparent(alt, az float64) Position {
	return Position{Altitude: math.Min(90, alt+refraction(alt)), Azimuth: az}
}

// sunGeometric returns the Sun's geometric (unrefracted) altitude, azimuth and hour angle.
func sunGeometric(t time.Time, lat, lon float64) (alt, az, hourAngle float64) {
	jd := julianDay(t)
	ra, dec := sunEquatorial(jde(jd))
	return horizontal(jd, ra, dec, lat, lon)
}

// Sun returns the apparent position of the Sun's center at t seen from (lat, lon).
func Sun(t time.Time, lat, lon float64) Position {
	alt, az, _ := sunGeometric(t, lat, lon)
	return apparent(alt, az)
}

// moonTerm is one periodic term of Meeus tables 47.A/47.B: multiples of D, M, M', F and the
// coefficient (1e-6 degree for longitude and latitude, 0.001 km for distance).
type moonTerm struct {
	d, m, mp, f float64
	coef        float64
}

// The terms of Meeus table 47.A larger than 0.002° (longitude) and 2 km (distance).
var moonLonTerms = []moonTerm{
	{0, 0, 1, 0, 6288774}, {2, 0, -1, 0, 1274027}, {2, 0, 0, 0, 658314}, {0, 0, 2, 0, 213618},
	{0, 1, 0, 0, -185116}, {0, 0, 0, 2, -114332}, {2, 0, -2, 0, 58793}, {2, -1, -1, 0, 57066},
	{2, 0, 1, 0, 53322}, {2, -1, 0, 0, 45758}, {0, 1, -1, 0, -40923}, {1, 0, 0, 0, -34720},
	{0, 1, 1, 0, -30383}, {2, 0, 0, -2, 15327}, {0, 0, 1, 2, -12528}, {0, 0, 1, -2, 10980},
	{4, 0, -1, 0, 10675}, {0, 0, 3, 0, 10034}, {4, 0, -2, 0, 8548}, {2, 1, -1, 0, -7888},
	{2, 1, 0, 0, -6766}, {1, 0, -1, 0, -5163}, {1, 1, 0, 0, 4987}, {2, -1, 1, 0, 4036},
	{2, 0, 2, 0, 3994}, {4, 0, 0, 0, 3861}, {2, 0, -3, 0, 3665}, {0, 1, -2, 0, -2689},
	{2, 0, -1, 2, -2602}, {2, -1, -2, 0, 2390}, {1, 0, 1, 0, -2348}, {2, -2, 0, 0, 2236},
	{0, 1, 2, 0, -2120}, {0, 2, 0, 0, -2069},
}

var moonDistTerms = []moonTerm{
	{0, 0, 1, 0, -20905355}, {2, 0, -1, 0, -3699111}, {2, 0, 0, 0, -2955968}, {0, 0, 2, 0, -569925},
	{0, 1, 0, 0, 48888}, {0, 0, 0, 2, -3149}, {2, 0, -2, 0, 246158}, {2, -1, -1, 0, -152138},
	{2, 0, 1, 0, -170733}, {2, -1, 0, 0, -204586}, {0, 1, -1, 0, -129620}, {1, 0, 0, 0, 108743},
	{0, 1, 1, 0, 104755}, {2, 0, 0, -2, 10321}, {0, 0, 1, -2, 79661}, {4, 0, -1, 0, -34782},
	{0, 0, 3, 0, -23210}, {4, 0, -2, 0, -21636}, {2, 1, -1, 0, 24208}, {2, 1, 0, 0, 30824},
	{1, 0, -1, 0, -8379}, {1, 1, 0, 0, -16675}, {2, -1, 1, 0, -12831}, {2, 0, 2, 0, -10445},
	{4, 0, 0, 0, -11650}, {2, 0, -3, 0, 14403}, {0, 1, -2, 0, -7003}, {2, -1, -2, 0, 10056},
	{1, 0, 1, 0, 6322}, {2, -2, 0, 0, -9884}, {0, 1, 2, 0, 5751},
}

// The terms of Meeus table 47.B larger than 0.001°.
var moonLatTerms = []moonTerm{
	{0, 0, 0, 1, 5128122}, {0, 0, 1, 1, 280602}, {0, 0, 1, -1, 277693}, {2, 0, 0, -1, 173237},
	{2, 0, -1, 1, 55413}, {2, 0, -1, -1, 46271}, {2, 0, 0, 1, 32573}, {0, 0, 2, 1, 17198},
	{2, 0, 1, -1, 9266}, {0, 0, 2, -1, 8822}, {2, -1, 0, -1, 8216}, {2, 0, -2, -1, 4324},
	{2, 0, 1, 1, 4200}, {2, 1, 0, -1, -3359}, {2, -1, -1, 1, 2463}, {2, -1, 0, 1, 2211},
	{2, -1, -1, -1, 2065}, {0, 1, -1, -1, -1870}, {4, 0, -1, -1, 1828}, {0, 1, 0, 1, -1794},
	{0, 0, 0, 3, -1749}, {0, 1, -1, 1, -1565}, {1, 0, 0, 1, -1491}, {0, 1, 1, 1, -1475},
	{0, 1, 1, -1, -1410}, {0, 1, 0, -1, -1344}, {1, 0, 0, -1, -1335}, {0, 0, 3, 1, 1107},
}

// moonSeries sums terms with argument D·d + M·m + M'·mp + F·f, scaling terms in M by the
// eccentricity factor E (E² for 2M).
func moonSeries(terms []moonTerm, D, M, Mp, F, E float64, trig func(float64) float64) float64 {
	sum := 0.0
	for _, k := range terms {
		c := k.coef
		switch math.Abs(k.m) {
		case 1:
			c *= E
		case 2:
			c *= E * E
		}
		sum += float64(c * trig(float64(k.d*D)+float64(k.m*M)+float64(k.mp*Mp)+float64(k.f*F)))
	}
	return sum
}

// moonEcliptic returns the Moon's geocentric ecliptic longitude and latitude (degrees, mean
// equinox of date, without nutation) and its distance (km), from Meeus ch. 47.
func moonEcliptic(jde float64) (lambda, beta, dist float64) {
	T := (jde - 2451545) / 36525
	T2, T3, T4 := T*T, T*T*T, T*T*T*T
	Lp := 218.3164477 + float64(481267.88123421*T) - float64(0.0015786*T2) + T3/538841 - T4/65194000
	D := 297.8501921 + float64(445267.1114034*T) - float64(0.0018819*T2) + T3/545868 - T4/113065000
	M := 357.5291092 + float64(35999.0502909*T) - float64(0.0001536*T2) + T3/24490000
	Mp := 134.9633964 + float64(477198.8675055*T) + float64(0.0087414*T2) + T3/69699 - T4/14712000
	F := 93.2720950 + float64(483202.0175233*T) - float64(0.0036539*T2) - T3/3526000 + T4/863310000
	E := 1 - float64(0.002516*T) - float64(0.0000074*T2)
	A1 := 119.75 + float64(131.849*T)
	A2 := 53.09 + float64(479264.290*T)
	A3 := 313.45 + float64(481266.484*T)
	Lp, D, M, Mp, F = norm360(Lp), norm360(D), norm360(M), norm360(Mp), norm360(F)

	sl := moonSeries(moonLonTerms, D, M, Mp, F, E, sind) +
		float64(3958*sind(A1)) + float64(1962*sind(Lp-F)) + float64(318*sind(A2))
	sr := moonSeries(moonDistTerms, D, M, Mp, F, E, cosd)
	sb := moonSeries(moonLatTerms, D, M, Mp, F, E, sind) -
		float64(2235*sind(Lp)) + float64(382*sind(A3)) + float64(175*sind(A1-F)) +
		float64(175*sind(A1+F)) + float64(127*sind(Lp-Mp)) - float64(115*sind(Lp+Mp))
	return norm360(Lp + sl/1e6), sb / 1e6, 385000.56 + sr/1000
}

// moonGeocentric returns the Moon's geometric altitude and azimuth seen from Earth's center
// (no parallax, no refraction) and its distance in km.
func moonGeocentric(t time.Time, lat, lon float64) (alt, az, dist float64) {
	jd := julianDay(t)
	lambda, beta, dist := moonEcliptic(jde(jd))
	dpsi, eps := nutation(jde(jd))
	ra, dec := toEquatorial(lambda+dpsi, beta, eps)
	alt, az, _ = horizontal(jd, ra, dec, lat, lon)
	return alt, az, dist
}

// horizontalParallax returns the Moon's equatorial horizontal parallax (degrees) at distance km.
func horizontalParallax(dist float64) float64 { return math.Asin(earthRadius/dist) * rad2deg }

// Moon returns the apparent topocentric position of the Moon's center at t seen from (lat, lon).
func Moon(t time.Time, lat, lon float64) Position {
	alt, az, dist := moonGeocentric(t, lat, lon)
	// Parallax lowers the Moon by up to ~1°, most at the horizon.
	alt -= math.Asin(sind(horizontalParallax(dist))*cosd(alt)) * rad2deg
	return apparent(alt, az)
}

// MoonPhase returns the Moon's phase at t, as seen from Earth's center.
func MoonPhase(t time.Time) Phase {
	je := jde(julianDay(t))
	mLon, mLat, mDist := moonEcliptic(je)
	sLon, sDist := sunEcliptic(je)
	dpsi, _ := nutation(je)
	elong := norm360(mLon + dpsi - sLon) // Moon minus Sun in apparent longitude

	// Meeus ch. 48: geocentric elongation ψ and phase angle i.
	cosPsi := cosd(mLat) * cosd(elong)
	sinPsi := math.Sqrt(math.Max(0, 1-cosPsi*cosPsi))
	i := math.Atan2(sDist*sinPsi, mDist-float64(sDist*cosPsi))

	return Phase{
		AgeDays:      elong / 360 * synodicMonth,
		Illumination: (1 + math.Cos(i)) / 2,
		Waxing:       elong < 180,
		Name:         phaseName(elong),
	}
}
