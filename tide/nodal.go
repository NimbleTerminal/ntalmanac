// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"math"
	"sync"
	"time"
)

// Equilibrium arguments and node factors.
//
// Formulation: P. Schureman, "Manual of Harmonic Analysis and Prediction of
// Tides", US Coast and Geodetic Survey Special Publication 98 (1958 rev.),
// the basis of NOAA CO-OPS predictions. Equilibrium arguments V are Doodson-
// style integer combinations of the mean longitudes (Schureman Table 2);
// node factors f and nodal angles u follow Schureman's equations as cited at
// each function below. The arrangement (astronomical arguments τ, s, h, p, N,
// p1 and the auxiliary angles I, ν, ξ, ν′, 2ν″) follows the pytides
// implementation of Schureman (Sam Cox, MIT license), with mean longitudes
// from Meeus, "Astronomical Algorithms" (2nd ed.), ch. 22 and 47.
//
// NOAA's convention, used here: for each calendar year (UTC) the equilibrium
// argument V0 is evaluated at 00:00 on January 1, and f and u are evaluated
// at the middle of the year, then held constant for that year.

// astro holds the astronomical arguments at one instant, in degrees.
type astro struct {
	tau, s, h, p, n, p1 float64 // lunar hour angle T+h-s, moon, sun, lunar perigee, node, solar perigee
	omega, i            float64 // obliquity of the ecliptic, inclination of the lunar orbit
	I, nu, xi           float64 // Schureman I, ν, ξ
	nup, nupp           float64 // Schureman ν′ and ν″ (as ν″, not 2ν″)
	P                   float64 // Schureman P = p - ξ
	p0                  float64 // p at the instant V0 is taken, set by computeYearConstants on the mid-year arguments (for uM1)
}

// Mean longitude polynomials in Julian centuries from J2000.0 (Meeus).
var (
	polyS     = [...]float64{218.3164477, 481267.88123421, -0.0015786, 1.0 / 538841, -1.0 / 65194000}
	polyH     = [...]float64{280.46646, 36000.76983, 0.0003032}
	polyP     = [...]float64{83.3532465, 4069.0137287, -0.0103200, -1.0 / 80053, 1.0 / 18999000}
	polyN     = [...]float64{125.0445479, -1934.1362891, 0.0020754, 1.0 / 467441, -1.0 / 60616000}
	polyP1    = [...]float64{282.93735, 1.71946, 0.00046}
	polyOmega = [...]float64{23.4392911, -46.8150 / 3600, -0.00059 / 3600, 0.001813 / 3600}
)

// Hourly rates of the arguments, from the linear terms (degrees per hour).
const hoursPerCentury = 36525 * 24

var (
	rateS   = polyS[1] / hoursPerCentury
	rateH   = polyH[1] / hoursPerCentury
	rateP   = polyP[1] / hoursPerCentury
	rateN   = polyN[1] / hoursPerCentury
	rateP1  = polyP1[1] / hoursPerCentury
	rateTau = 15 + rateH - rateS
)

const lunarInclination = 5.145 // degrees, i in Schureman

var j2000 = time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)

func poly(c []float64, x float64) float64 {
	v := 0.0
	for k := len(c) - 1; k >= 0; k-- {
		v = float64(v*x) + c[k]
	}
	return v
}

func mod360(x float64) float64 {
	x = math.Mod(x, 360)
	if x < 0 {
		x += 360
	}
	return x
}

const d2r, r2d = math.Pi / 180, 180 / math.Pi

// astroAt evaluates the astronomical arguments at t. The difference between
// TT and UT (about a minute) is ignored; it moves the fastest argument, s,
// by under 0.01°. The polynomials are evaluated within 50 centuries of J2000
// and held at that limit beyond it; Height, State and Extremes refuse an
// instant outside the years it spans (minYear to maxYear), so the limit is
// reached only by the scan margins at those ends.
func astroAt(t time.Time) *astro {
	t = t.UTC()
	hoursFromJ2000 := float64(t.Unix()-j2000.Unix())/3600 + float64(t.Nanosecond())/3.6e12
	c := math.Max(-50, math.Min(50, hoursFromJ2000/hoursPerCentury))
	hour := float64(t.Hour()) + float64(t.Minute())/60 + float64(t.Second())/3600 + float64(t.Nanosecond())/3.6e12
	a := &astro{
		s:     mod360(poly(polyS[:], c)),
		h:     mod360(poly(polyH[:], c)),
		p:     mod360(poly(polyP[:], c)),
		n:     mod360(poly(polyN[:], c)),
		p1:    mod360(poly(polyP1[:], c)),
		omega: poly(polyOmega[:], c),
		i:     lunarInclination,
	}
	// T, the hour angle of the mean sun at Greenwich, is 180° at 00:00 UT.
	a.tau = mod360(180 + 15*hour + a.h - a.s)

	n, i, w := a.n*d2r, a.i*d2r, a.omega*d2r
	// Schureman eq. 191-193 (I) and the Napier analogies for ν and ξ.
	cosI := float64(math.Cos(i)*math.Cos(w)) - math.Sin(i)*math.Sin(w)*math.Cos(n)
	I := math.Acos(math.Max(-1, math.Min(1, cosI)))
	e1 := math.Atan(math.Cos(0.5*(w-i))/math.Cos(0.5*(w+i))*math.Tan(0.5*n)) - 0.5*n
	e2 := math.Atan(math.Sin(0.5*(w-i))/math.Sin(0.5*(w+i))*math.Tan(0.5*n)) - 0.5*n
	nu := e1 - e2
	xi := -(e1 + e2)
	// Schureman eq. 224 (ν′) and 232 (2ν″).
	nup := math.Atan2(math.Sin(2*I)*math.Sin(nu), float64(math.Sin(2*I)*math.Cos(nu))+0.3347)
	sinI2 := math.Sin(I) * math.Sin(I)
	nupp := 0.5 * math.Atan2(sinI2*math.Sin(2*nu), float64(sinI2*math.Cos(2*nu))+0.0727)

	a.I, a.nu, a.xi = I*r2d, nu*r2d, xi*r2d
	a.nup, a.nupp = nup*r2d, nupp*r2d
	a.P = mod360(a.p - a.xi)
	return a
}

// basic is a constituent with its own equilibrium argument and node factor.
type basic struct {
	// Doodson-style multipliers of τ, s, h, p, N, p1 and a constant 90°.
	d [7]float64
	f func(*astro) float64
	u func(*astro) float64 // degrees
}

func (b *basic) v(a *astro) float64 {
	return b.d[0]*a.tau + b.d[1]*a.s + b.d[2]*a.h + b.d[3]*a.p + b.d[4]*a.n + b.d[5]*a.p1 + b.d[6]*90
}

func (b *basic) speed() float64 {
	return b.d[0]*rateTau + b.d[1]*rateS + b.d[2]*rateH + b.d[3]*rateP + b.d[4]*rateN + b.d[5]*rateP1
}

// Node factors f (Schureman equation numbers: the f formula, then its mean).

func fUnity(*astro) float64 { return 1 }

// Mm: eq. 73, 65.
func fMm(a *astro) float64 {
	w, i, I := a.omega*d2r, a.i*d2r, a.I*d2r
	mean := (2.0/3 - sq(math.Sin(w))) * (1 - 1.5*sq(math.Sin(i)))
	return (2.0/3 - sq(math.Sin(I))) / mean
}

// Mf: eq. 74, 66.
func fMf(a *astro) float64 {
	w, i, I := a.omega*d2r, a.i*d2r, a.I*d2r
	mean := sq(math.Sin(w)) * pow4(math.Cos(0.5*i))
	return sq(math.Sin(I)) / mean
}

// O1: eq. 75, 67.
func fO1(a *astro) float64 {
	w, i, I := a.omega*d2r, a.i*d2r, a.I*d2r
	mean := math.Sin(w) * sq(math.Cos(0.5*w)) * pow4(math.Cos(0.5*i))
	return math.Sin(I) * sq(math.Cos(0.5*I)) / mean
}

// J1: eq. 76, 68.
func fJ1(a *astro) float64 {
	w, i, I := a.omega*d2r, a.i*d2r, a.I*d2r
	mean := math.Sin(2*w) * (1 - 1.5*sq(math.Sin(i)))
	return math.Sin(2*I) / mean
}

// OO1: eq. 77, 69.
func fOO1(a *astro) float64 {
	w, i, I := a.omega*d2r, a.i*d2r, a.I*d2r
	mean := math.Sin(w) * sq(math.Sin(0.5*w)) * pow4(math.Cos(0.5*i))
	return math.Sin(I) * sq(math.Sin(0.5*I)) / mean
}

// M2: eq. 78, 70.
func fM2(a *astro) float64 {
	w, i, I := a.omega*d2r, a.i*d2r, a.I*d2r
	mean := pow4(math.Cos(0.5*w)) * pow4(math.Cos(0.5*i))
	return pow4(math.Cos(0.5*I)) / mean
}

// K1: eq. 227, 226, 68.
func fK1(a *astro) float64 {
	w, i, I, nu := a.omega*d2r, a.i*d2r, a.I*d2r, a.nu*d2r
	mean := 0.5023*math.Sin(2*w)*(1-1.5*sq(math.Sin(i))) + 0.1681
	return math.Sqrt(0.2523*sq(math.Sin(2*I))+0.1689*math.Sin(2*I)*math.Cos(nu)+0.0283) / mean
}

// L2: eq. 215, 213, 204.
func fL2(a *astro) float64 {
	P, I := a.P*d2r, a.I*d2r
	t := math.Tan(0.5 * I)
	rInv := math.Sqrt(1 - 12*sq(t)*math.Cos(2*P) + 36*pow4(t))
	return fM2(a) * rInv
}

// K2: eq. 235, 234, 71.
func fK2(a *astro) float64 {
	w, i, I, nu := a.omega*d2r, a.i*d2r, a.I*d2r, a.nu*d2r
	mean := 0.5023*sq(math.Sin(w))*(1-1.5*sq(math.Sin(i))) + 0.0365
	return math.Sqrt(0.2523*pow4(math.Sin(I))+0.0367*sq(math.Sin(I))*math.Cos(2*nu)+0.0013) / mean
}

// M1: f(M1) = f(O1)/Qa (Schureman eq. 206), with
//
//	1/Qa = sqrt(1/4 + 3/2·cos I·cos 2P / cos²(½I) + 9/4·cos²I / cos⁴(½I))
//
// (eq. 207). The middle term divides by cos²(½I); pytides, which this table
// otherwise follows, has cos^½(½I) there, a bug.
func fM1(a *astro) float64 {
	P, I := a.P*d2r, a.I*d2r
	c := math.Cos(0.5 * I)
	qInv := math.Sqrt(0.25 + 1.5*math.Cos(I)*math.Cos(2*P)/sq(c) +
		2.25*sq(math.Cos(I))/pow4(c))
	return fO1(a) * qInv
}

// Nodal angles u, degrees.

func uZero(*astro) float64  { return 0 }
func uMf(a *astro) float64  { return -2 * a.xi }
func uO1(a *astro) float64  { return 2*a.xi - a.nu }
func uJ1(a *astro) float64  { return -a.nu }
func uOO1(a *astro) float64 { return -2*a.xi - a.nu }
func uM2(a *astro) float64  { return 2*a.xi - 2*a.nu }
func uK1(a *astro) float64  { return -a.nup }
func uK2(a *astro) float64  { return -2 * a.nupp }

// L2: eq. 214.
func uL2(a *astro) float64 {
	P, I := a.P*d2r, a.I*d2r
	R := math.Atan(math.Sin(2*P)/(1.0/6/sq(math.Tan(0.5*I))-math.Cos(2*P))) * r2d
	return 2*a.xi - 2*a.nu - R
}

// M1: Schureman writes the M1 argument as T − s + h − 90° + ξ − ν + Q, that
// is V = T − s + h − 90° and u = ξ − ν + Q, with tan Q = (5 cos I − 1)/(7 cos I + 1)·tan P
// (eq. 202) and Q in the same quadrant as P. Q circulates with P, so its mean
// motion is the perigee's and M1's speed is that of T − s + h + p, the speed
// NOAA lists. The basic's V therefore carries p, and u takes a p back out.
//
// The p it takes out is a.p0, the p of January 1 that V0 carries, not the
// mid-year p: V0 + u is Schureman's V on January 1 plus his whole u, Q
// included, at mid-year. This is NOAA's convention, reproduced on purpose so
// that predictions match NOAA's. It is not Schureman's argument. V0 advances
// at a speed that includes p's motion, so by mid-year V carries the mid-year
// p, and taking that out (u = Q − P − ν, which this function returned before,
// the rule every other u here follows) gives Schureman's argument itself at
// mid-year. NOAA's predictions put M1 a constant 20.3° ahead of that all
// year, p's motion over half a year: what results when V0 is taken without p,
// u is the whole ξ − ν + Q at mid-year and the sum advances at a speed that
// includes p, so that the perigee's first half-year is counted in Q and again
// in the speed.
//
// That convention is inferred from NOAA's predictions at four stations, not
// read from NOAA's code. The offset of the M1 argument that best fits each
// pinned oracle (m1_test.go; the 6-minute series on every tenth row), with
// u = Q − P − ν and with this u:
//
//	Stamford 2026 high and low waters     +20.5°    0.0°
//	Stamford 6-minute, January 2026       +21.0°   +0.5°
//	Stamford 6-minute, June 2026          +20.5°    0.0°
//	Stamford 2031 high and low waters     +20.5°   +0.5°
//	Stamford 2037/2038 new year           +19.5°   −0.5°
//	Anchorage June 2026                   +21.0°   +0.5°
//	Anchorage December 2026               +21.0°   +1.0°
//	Anchorage March 2031                  +20.5°   +0.5°
//	San Francisco June 2026               +20.5°    0.0°
//	Pensacola June 2026                   +22.0°   +1.5°
//
// Q − P runs from −9° to +19° over those years, so the offset does not come
// from Q. In the data it is indistinguishable from a constant of about 20.5°;
// the half-year of p is used because it follows from the convention above and
// needs no fitted number. f (fM1) fits NOAA either way and is Schureman's. Do
// not restore u = Q − P − ν for consistency without re-running the oracles
// (TestM1MatchesNOAA): Pensacola's high and low waters then miss NOAA's by
// more than six minutes.
func uM1(a *astro) float64 {
	P, I := a.P*d2r, a.I*d2r
	Q := math.Atan2((5*math.Cos(I)-1)*math.Sin(P), (7*math.Cos(I)+1)*math.Cos(P))
	return math.Remainder(float64(Q*r2d)+a.xi-a.nu-a.p0, 360)
}

func sq(x float64) float64   { return x * x }
func pow4(x float64) float64 { return sq(sq(x)) }

// Basic constituents (Schureman Table 2), as multipliers of τ, s, h, p, N, p1, 90°.
var (
	bSA   = &basic{[7]float64{0, 0, 1, 0, 0, 0, 0}, fUnity, uZero}
	bSSA  = &basic{[7]float64{0, 0, 2, 0, 0, 0, 0}, fUnity, uZero}
	bMM   = &basic{[7]float64{0, 1, 0, -1, 0, 0, 0}, fMm, uZero}
	bMF   = &basic{[7]float64{0, 2, 0, 0, 0, 0, 0}, fMf, uMf}
	b2Q1  = &basic{[7]float64{1, -3, 0, 2, 0, 0, 1}, fO1, uO1}
	bQ1   = &basic{[7]float64{1, -2, 0, 1, 0, 0, 1}, fO1, uO1}
	bRHO  = &basic{[7]float64{1, -2, 2, -1, 0, 0, 1}, fO1, uO1}
	bO1   = &basic{[7]float64{1, -1, 0, 0, 0, 0, 1}, fO1, uO1}
	bM1   = &basic{[7]float64{1, 0, 0, 1, 0, 0, -1}, fM1, uM1}
	bP1   = &basic{[7]float64{1, 1, -2, 0, 0, 0, 1}, fUnity, uZero}
	bS1   = &basic{[7]float64{1, 1, -1, 0, 0, 0, 0}, fUnity, uZero} // T
	bK1   = &basic{[7]float64{1, 1, 0, 0, 0, 0, -1}, fK1, uK1}
	bJ1   = &basic{[7]float64{1, 2, 0, -1, 0, 0, -1}, fJ1, uJ1}
	bOO1  = &basic{[7]float64{1, 3, 0, 0, 0, 0, -1}, fOO1, uOO1}
	b2N2  = &basic{[7]float64{2, -2, 0, 2, 0, 0, 0}, fM2, uM2}
	bMU2  = &basic{[7]float64{2, -2, 2, 0, 0, 0, 0}, fM2, uM2}
	bN2   = &basic{[7]float64{2, -1, 0, 1, 0, 0, 0}, fM2, uM2}
	bNU2  = &basic{[7]float64{2, -1, 2, -1, 0, 0, 0}, fM2, uM2}
	bM2   = &basic{[7]float64{2, 0, 0, 0, 0, 0, 0}, fM2, uM2}
	bLAM2 = &basic{[7]float64{2, 1, -2, 1, 0, 0, 2}, fM2, uM2}
	bL2   = &basic{[7]float64{2, 1, 0, -1, 0, 0, 2}, fL2, uL2}
	bT2   = &basic{[7]float64{2, 2, -3, 0, 0, 1, 0}, fUnity, uZero}
	bS2   = &basic{[7]float64{2, 2, -2, 0, 0, 0, 0}, fUnity, uZero}
	bR2   = &basic{[7]float64{2, 2, -1, 0, 0, -1, 2}, fUnity, uZero}
	bK2   = &basic{[7]float64{2, 2, 0, 0, 0, 0, 0}, fK2, uK2}
	bM3   = &basic{[7]float64{3, 0, 0, 0, 0, 0, 0},
		func(a *astro) float64 { return math.Pow(fM2(a), 1.5) },
		func(a *astro) float64 { return 1.5 * uM2(a) }}
)

// Basic constituents beyond NOAA's standard 37 (Schureman Table 2). σ1 takes
// the node factor and angle of O1, χ1 and θ1 those of J1. π1, ψ1 and φ1 are
// solar diurnals; like P1 they have f = 1 and u = 0.
//
// NOAA's names TK1, RP1 and KP1 read as the compounds T2 − K1, R2 − P1 and
// K2 − P1, which share the speeds of π1, ψ1 and φ1. The table uses the basics.
// For RP1 NOAA's Anchorage predictions follow ψ1's argument, T + 2h − p1 − 90°:
// the compound is 180° from it (Schureman writes R2 as 2T + h − p1 + 180°) and
// misses the oracle (see extended_test.go). For TK1 and KP1 the two forms have
// the same argument and differ only in f and u (the compounds would take K1's
// and K2's); the oracle cannot tell them apart at their 4-9 mm amplitudes, so
// they follow RP1 for consistency.
var (
	bSIGMA1 = &basic{[7]float64{1, -3, 2, 0, 0, 0, 1}, fO1, uO1}
	bCHI1   = &basic{[7]float64{1, 0, 2, -1, 0, 0, -1}, fJ1, uJ1}
	bPI1    = &basic{[7]float64{1, 1, -3, 0, 0, 1, 1}, fUnity, uZero}
	bPSI1   = &basic{[7]float64{1, 1, 1, 0, 0, -1, -1}, fUnity, uZero}
	bPHI1   = &basic{[7]float64{1, 1, 2, 0, 0, 0, -1}, fUnity, uZero}
	bTHETA1 = &basic{[7]float64{1, 2, -2, 1, 0, 0, -1}, fJ1, uJ1}
)

// term is one basic constituent raised to an integer multiple.
type term struct {
	b *basic
	n float64
}

// nodalEntry is a constituent as a sum of basic constituents. For a basic
// constituent it has one term with n = 1. For a compound (shallow-water)
// constituent V and u are the multiple-weighted sums and f is the product of
// f^|n| (Schureman §§ 140-149).
type nodalEntry []term

func (e nodalEntry) speed() float64 {
	var s float64
	for _, t := range e {
		s += t.n * t.b.speed()
	}
	return s
}

// nodalTable covers NOAA's standard set of 37 constituents and the extended
// set it lists for stations with strong shallow-water tides (120 at Anchorage,
// 9455920), keyed by NOAA's spelling.
var nodalTable = map[string]nodalEntry{
	"M2": {{bM2, 1}}, "S2": {{bS2, 1}}, "N2": {{bN2, 1}}, "K1": {{bK1, 1}},
	"O1": {{bO1, 1}}, "NU2": {{bNU2, 1}}, "MU2": {{bMU2, 1}}, "2N2": {{b2N2, 1}},
	"OO1": {{bOO1, 1}}, "LAM2": {{bLAM2, 1}}, "S1": {{bS1, 1}}, "M1": {{bM1, 1}},
	"J1": {{bJ1, 1}}, "MM": {{bMM, 1}}, "SSA": {{bSSA, 1}}, "SA": {{bSA, 1}},
	"MF": {{bMF, 1}}, "RHO": {{bRHO, 1}}, "Q1": {{bQ1, 1}}, "T2": {{bT2, 1}},
	"R2": {{bR2, 1}}, "2Q1": {{b2Q1, 1}}, "P1": {{bP1, 1}}, "M3": {{bM3, 1}},
	"L2": {{bL2, 1}}, "K2": {{bK2, 1}},
	// Shallow-water and compound constituents.
	"M4":   {{bM2, 2}},
	"M6":   {{bM2, 3}},
	"M8":   {{bM2, 4}},
	"S4":   {{bS2, 2}},
	"S6":   {{bS2, 3}},
	"MK3":  {{bM2, 1}, {bK1, 1}},
	"2MK3": {{bM2, 2}, {bK1, -1}},
	"MN4":  {{bM2, 1}, {bN2, 1}},
	"MS4":  {{bM2, 1}, {bS2, 1}},
	"MSF":  {{bS2, 1}, {bM2, -1}},
	"2SM2": {{bS2, 2}, {bM2, -1}},

	// Extended set: six more basics (Schureman Table 2), then compounds of
	// the basics (Schureman §§ 140-149). A compound's name gives its parents
	// and NOAA's published speed fixes their signs: a parent is subtracted
	// where the species number requires it, as S2 is in MNS2 = M2 + N2 − S2.
	"SIGMA1": {{bSIGMA1, 1}}, "CHI1": {{bCHI1, 1}}, "THETA1": {{bTHETA1, 1}},
	"TK1": {{bPI1, 1}}, "RP1": {{bPSI1, 1}}, "KP1": {{bPHI1, 1}},

	// Diurnal.
	"MP1":  {{bM2, 1}, {bP1, -1}},
	"2PO1": {{bP1, 2}, {bO1, -1}},
	"SO1":  {{bS2, 1}, {bO1, -1}},

	// Semidiurnal.
	"OO2":    {{bO1, 1}, {bQ1, 1}}, // NOAA's speed is O1 + Q1, not 2·O1; f and u are the same either way
	"OP2":    {{bO1, 1}, {bP1, 1}},
	"KJ2":    {{bK1, 1}, {bJ1, 1}},
	"2NS2":   {{bN2, 2}, {bS2, -1}},
	"MNS2":   {{bM2, 1}, {bN2, 1}, {bS2, -1}},
	"MSN2":   {{bM2, 1}, {bS2, 1}, {bN2, -1}},
	"MKS2":   {{bM2, 1}, {bK2, 1}, {bS2, -1}},
	"SKM2":   {{bS2, 1}, {bK2, 1}, {bM2, -1}},
	"MLN2S2": {{bM2, 1}, {bL2, 1}, {bN2, 1}, {bS2, -2}},
	"2ML2S2": {{bM2, 2}, {bL2, 1}, {bS2, -2}},
	"2MS2K2": {{bM2, 2}, {bS2, 1}, {bK2, -2}},
	"MKL2S2": {{bM2, 1}, {bK2, 1}, {bL2, 1}, {bS2, -2}},
	"M2KS2":  {{bM2, 1}, {bK2, 2}, {bS2, -2}},
	"2SNMK2": {{bS2, 2}, {bN2, 1}, {bM2, -1}, {bK2, -1}},
	"2KMSN2": {{bK2, 2}, {bM2, 1}, {bS2, -1}, {bN2, -1}},

	// Terdiurnal.
	"NO3": {{bN2, 1}, {bO1, 1}},
	"SO3": {{bS2, 1}, {bO1, 1}},
	"SK3": {{bS2, 1}, {bK1, 1}},

	// Quarter-diurnal.
	"N4":    {{bN2, 2}},
	"3MS4":  {{bM2, 3}, {bS2, -1}},
	"2MLS4": {{bM2, 2}, {bL2, 1}, {bS2, -1}},
	"SN4":   {{bS2, 1}, {bN2, 1}},
	"ML4":   {{bM2, 1}, {bL2, 1}},
	"MK4":   {{bM2, 1}, {bK2, 1}},
	"SL4":   {{bS2, 1}, {bL2, 1}},

	// Fifth-diurnal.
	"MNO5": {{bM2, 1}, {bN2, 1}, {bO1, 1}},
	"2MO5": {{bM2, 2}, {bO1, 1}},
	"3MP5": {{bM2, 3}, {bP1, -1}},
	"MNK5": {{bM2, 1}, {bN2, 1}, {bK1, 1}},
	"2MP5": {{bM2, 2}, {bP1, 1}},
	"2MK5": {{bM2, 2}, {bK1, 1}},
	"MSK5": {{bM2, 1}, {bS2, 1}, {bK1, 1}},
	// K2 + K1 + M2, not 3·K1 + M2: the speeds are equal, but each K1 carries
	// −90°, so the two arguments differ by 180°. NOAA's Anchorage predictions
	// follow K2 + K1 + M2 (see extended_test.go).
	"3KM5": {{bK2, 1}, {bK1, 1}, {bM2, 1}},

	// Sixth-diurnal.
	"2NMLS6": {{bN2, 2}, {bM2, 1}, {bL2, 1}, {bS2, -1}},
	"2NM6":   {{bN2, 2}, {bM2, 1}},
	"2MLNS6": {{bM2, 2}, {bL2, 1}, {bN2, 1}, {bS2, -1}},
	"2MN6":   {{bM2, 2}, {bN2, 1}},
	"3MLS6":  {{bM2, 3}, {bL2, 1}, {bS2, -1}},
	"MSN6":   {{bM2, 1}, {bS2, 1}, {bN2, 1}},
	"2ML6":   {{bM2, 2}, {bL2, 1}},
	"2MS6":   {{bM2, 2}, {bS2, 1}},
	"2MK6":   {{bM2, 2}, {bK2, 1}},
	"MSL6":   {{bM2, 1}, {bS2, 1}, {bL2, 1}},
	"2SM6":   {{bS2, 2}, {bM2, 1}},
	"MSK6":   {{bM2, 1}, {bS2, 1}, {bK2, 1}},

	// Seventh-diurnal.
	"2MNO7": {{bM2, 2}, {bN2, 1}, {bO1, 1}},
	"2NMK7": {{bN2, 2}, {bM2, 1}, {bK1, 1}},
	"2MSO7": {{bM2, 2}, {bS2, 1}, {bO1, 1}},
	"MSKO7": {{bM2, 1}, {bS2, 1}, {bK2, 1}, {bO1, 1}},

	// Eighth-diurnal.
	"2MN8":  {{bM2, 2}, {bN2, 2}}, // 2(MN)8 in the literature
	"3MN8":  {{bM2, 3}, {bN2, 1}},
	"4MLS8": {{bM2, 4}, {bL2, 1}, {bS2, -1}},
	"2MSN8": {{bM2, 2}, {bS2, 1}, {bN2, 1}},
	"3ML8":  {{bM2, 3}, {bL2, 1}},
	"3MS8":  {{bM2, 3}, {bS2, 1}},
	"3MK8":  {{bM2, 3}, {bK2, 1}},
	"2MSL8": {{bM2, 2}, {bS2, 1}, {bL2, 1}},
	"2MS8":  {{bM2, 2}, {bS2, 2}}, // 2(MS)8 in the literature
	"2MSK8": {{bM2, 2}, {bS2, 1}, {bK2, 1}},

	// Ninth-diurnal.
	"2M2NK9": {{bM2, 2}, {bN2, 2}, {bK1, 1}},
	"3MNK9":  {{bM2, 3}, {bN2, 1}, {bK1, 1}},
	"4MK9":   {{bM2, 4}, {bK1, 1}},
	"3MSK9":  {{bM2, 3}, {bS2, 1}, {bK1, 1}},

	// Tenth-diurnal.
	"4MN10":  {{bM2, 4}, {bN2, 1}},
	"M10":    {{bM2, 5}},
	"3MNS10": {{bM2, 3}, {bN2, 1}, {bS2, 1}},
	"4MS10":  {{bM2, 4}, {bS2, 1}},
	"3MSL10": {{bM2, 3}, {bS2, 1}, {bL2, 1}},
	"3M2S10": {{bM2, 3}, {bS2, 2}},

	// Eleventh-diurnal.
	"4MSK11": {{bM2, 4}, {bS2, 1}, {bK1, 1}},

	// Twelfth-diurnal.
	"4MNS12": {{bM2, 4}, {bN2, 1}, {bS2, 1}},
	"5MS12":  {{bM2, 5}, {bS2, 1}},
	"4MSL12": {{bM2, 4}, {bS2, 1}, {bL2, 1}},
	"4M2S12": {{bM2, 4}, {bS2, 2}},
}

// yearArgs holds, for one constituent and one year, V0+u in degrees and f.
type yearArgs struct{ vu, f float64 }

type yearTable struct {
	start time.Time
	args  map[string]yearArgs
}

var (
	yearCacheMu sync.RWMutex
	yearCache   = map[int]*yearTable{}
)

// yearConstants returns the per-year V0+u and f for every constituent in the
// nodal table: V0 at 00:00 UTC January 1 of year, f and u at mid-year. The
// result is cached and read-only; hits take only a read lock.
func yearConstants(year int) *yearTable {
	yearCacheMu.RLock()
	yt, ok := yearCache[year]
	yearCacheMu.RUnlock()
	if ok {
		return yt
	}
	yt = computeYearConstants(year)
	yearCacheMu.Lock()
	defer yearCacheMu.Unlock()
	if prev, ok := yearCache[year]; ok {
		return prev // another goroutine got there first
	}
	if len(yearCache) < 1024 {
		yearCache[year] = yt
	}
	return yt
}

func computeYearConstants(year int) *yearTable {
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(year+1, 1, 1, 0, 0, 0, 0, time.UTC)
	a0 := astroAt(start)
	am := astroAt(start.Add(end.Sub(start) / 2))
	am.p0 = a0.p // uM1 removes the p that V0 carries
	yt := &yearTable{start: start, args: make(map[string]yearArgs, len(nodalTable))}
	for name, e := range nodalTable {
		v, u, f := 0.0, 0.0, 1.0
		for _, t := range e {
			v += t.n * t.b.v(a0)
			u += t.n * t.b.u(am)
			f *= math.Pow(t.b.f(am), math.Abs(t.n))
		}
		yt.args[name] = yearArgs{vu: mod360(v + u), f: f}
	}
	return yt
}
