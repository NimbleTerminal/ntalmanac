// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"fmt"
	"math"
	"time"
)

// SeasonKind names an equinox or solstice by its month, which is the same in both hemispheres
// (the March equinox begins spring in the north and autumn in the south). The zero value is
// UnknownSeason.
type SeasonKind int

const (
	UnknownSeason    SeasonKind = iota // not an equinox or solstice (the zero value)
	MarchEquinox                       // the Sun's apparent longitude reaches 0°
	JuneSolstice                       // 90°
	SeptemberEquinox                   // 180°
	DecemberSolstice                   // 270°
)

// String returns "March equinox", "June solstice", "September equinox" or "December solstice",
// "unknown" for the zero value, or "SeasonKind(n)" for any other value.
func (k SeasonKind) String() string {
	switch k {
	case UnknownSeason:
		return "unknown"
	case MarchEquinox:
		return "March equinox"
	case JuneSolstice:
		return "June solstice"
	case SeptemberEquinox:
		return "September equinox"
	case DecemberSolstice:
		return "December solstice"
	}
	return fmt.Sprintf("SeasonKind(%d)", int(k))
}

// Season is one equinox or solstice.
type Season struct {
	Kind SeasonKind
	Time time.Time // UTC
}

// seasonJDE0 holds, per season, the coefficients of Meeus table 27.B: the mean instant JDE₀ as a
// polynomial in Y = (year − 2000)/1000, valid for the years 1000 to 3000.
var seasonJDE0 = [4][5]float64{
	{2451623.80984, 365242.37404, 0.05169, -0.00411, -0.00057},
	{2451716.56767, 365241.62603, 0.00325, 0.00888, -0.00030},
	{2451810.21715, 365242.01767, -0.11575, 0.00337, 0.00078},
	{2451900.05952, 365242.74049, -0.06223, -0.00823, 0.00032},
}

// seasonTerms are the periodic terms of Meeus table 27.C: A·cos(B + C·T), with A in units of
// 0.00001 day and B, C in degrees.
var seasonTerms = [24][3]float64{
	{485, 324.96, 1934.136}, {203, 337.23, 32964.467}, {199, 342.08, 20.186},
	{182, 27.85, 445267.112}, {156, 73.14, 45036.886}, {136, 171.52, 22518.443},
	{77, 222.54, 65928.934}, {74, 296.72, 3034.906}, {70, 243.58, 9037.513},
	{58, 119.81, 33718.147}, {52, 297.17, 150.678}, {50, 21.02, 2281.226},
	{45, 247.54, 29929.562}, {44, 325.15, 31555.956}, {29, 60.93, 4443.417},
	{18, 155.12, 67555.328}, {17, 288.79, 4562.452}, {16, 198.04, 62894.029},
	{14, 199.76, 31436.921}, {12, 95.39, 14577.848}, {12, 287.11, 31931.756},
	{12, 320.81, 34777.259}, {9, 227.73, 1222.114}, {8, 15.45, 16859.074},
}

// seasonJDE returns the instant (Terrestrial Time, as a Julian Ephemeris Day) of season k, 0 to 3
// from the March equinox, in year.
func seasonJDE(year, k int) float64 {
	y := float64(year-2000) / 1000
	c := seasonJDE0[k]
	jde0 := c[0] + y*(c[1]+y*(c[2]+y*(c[3]+float64(y*c[4]))))
	T := (jde0 - 2451545) / 36525
	w := float64(35999.373*T) - 2.47
	dl := 1 + float64(0.0334*cosd(w)) + float64(0.0007*cosd(2*w))
	s := 0.0
	for _, term := range seasonTerms {
		s += float64(term[0] * cosd(term[1]+float64(term[2]*T)))
	}
	return jde0 + float64(0.00001*s)/dl
}

// jdeToTime converts a Julian Ephemeris Day (Terrestrial Time) to UTC, rounded to the second.
func jdeToTime(je float64) time.Time {
	sec := (je-2440587.5)*86400 - deltaT
	return time.Unix(int64(math.Round(sec)), 0).UTC()
}

// Seasons returns the two equinoxes and two solstices of a calendar year, in order: March
// equinox, June solstice, September equinox, December solstice. They are the instants the Sun's
// apparent geocentric longitude reaches 0°, 90°, 180° and 270°, from Meeus, Astronomical
// Algorithms, ch. 27, whose stated error is under a minute for the years 1951 to 2050. Times are
// rounded to the second. The library's fixed TT − UT (69.2 s, its 2026 value) adds an error of
// under 10 s from 2000 to 2050 and about a minute a century further back.
//
// The method is valid for the years 1000 to 3000; a year outside that range is an error.
func Seasons(year int) ([4]Season, error) {
	if year < 1000 || year > 3000 {
		return [4]Season{}, fmt.Errorf("astro: Seasons covers the years 1000 to 3000, not %d", year)
	}
	var out [4]Season
	for k := range out {
		out[k] = Season{Kind: SeasonKind(k + 1), Time: jdeToTime(seasonJDE(year, k))}
	}
	return out, nil
}

// PhaseEvent is the instant of one primary phase of the Moon.
type PhaseEvent struct {
	Time time.Time // UTC
	// Name is "new moon", "first quarter", "full moon" or "last quarter", as Phase.Name spells them.
	Name string
}

// moonElongation returns the Moon's apparent geocentric longitude minus the Sun's, in [0, 360).
func moonElongation(t time.Time) float64 {
	je := jde(julianDay(t))
	mLon, _, _ := moonEcliptic(je)
	sLon, _ := sunEcliptic(je)
	dpsi, _ := nutation(je)
	return norm360(mLon + dpsi - sLon)
}

// The longest ranges the event finders scan. They sample every few hours, so a range of
// centuries is millions of evaluations; these bounds keep a mistaken range from running for
// minutes.
const (
	phaseStep   = 6 * time.Hour
	maxScanSpan = 200 * 366 * 24 * time.Hour
)

func checkRange(what string, from, to time.Time) error {
	if from.After(to) {
		return fmt.Errorf("astro: %s range is reversed: from %s is after to %s",
			what, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	}
	if to.Sub(from) > maxScanSpan {
		return fmt.Errorf("astro: %s range is longer than 200 years: %s to %s",
			what, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	}
	return nil
}

// MoonPhases returns the new moons, first quarters, full moons and last quarters in the
// half-open range [from, to), in time order. They are the instants the Moon's apparent geocentric
// longitude exceeds the Sun's by 0°, 90°, 180° and 270°, found to the millisecond in the library's
// own Sun and Moon models, whose error puts them within a few minutes of the true instants (the
// 50 phases of 2026 are within two minutes of USNO's). The range only selects: a phase has the
// same instant whatever range finds it. It is an error for from to be after to, or for the
// range to be longer than 200 years.
func MoonPhases(from, to time.Time) ([]PhaseEvent, error) {
	if err := checkRange("MoonPhases", from, to); err != nil {
		return nil, err
	}
	var out []PhaseEvent
	quarter := func(t time.Time) int { return int(moonElongation(t) / 90) }
	// Sample on a fixed grid, not one that starts at from, so that a phase is found from the
	// same bracket, and so at the same instant, whatever the range: the range only selects.
	lo := from.Truncate(phaseStep).Add(-phaseStep)
	qlo := quarter(lo)
	for lo.Before(to) {
		hi := lo.Add(phaseStep)
		qhi := quarter(hi)
		if qhi != qlo {
			target := float64(qhi) * 90
			// The elongation grows about 3° in a step, so it is within ±180° of the target
			// throughout: past it when the signed difference is not negative.
			at := bisect(lo, hi, func(t time.Time) bool {
				return norm360(moonElongation(t)-target+180) >= 180
			})
			if !at.Before(from) && at.Before(to) {
				out = append(out, PhaseEvent{Time: at.UTC(), Name: primaryPhases[qhi]})
			}
		}
		lo, qlo = hi, qhi
	}
	return out, nil
}

// ApsisKind says whether an apsis is the Moon's nearest or farthest point. The zero value is
// UnknownApsis.
type ApsisKind int

const (
	UnknownApsis ApsisKind = iota // not an apsis (the zero value)
	Perigee                       // the Moon nearest the Earth in one orbit
	Apogee                        // the Moon farthest from the Earth in one orbit
)

// String returns "perigee", "apogee", "unknown" for the zero value, or "ApsisKind(n)".
func (k ApsisKind) String() string {
	switch k {
	case UnknownApsis:
		return "unknown"
	case Perigee:
		return "perigee"
	case Apogee:
		return "apogee"
	}
	return fmt.Sprintf("ApsisKind(%d)", int(k))
}

// Apsis is one perigee or apogee of the Moon.
type Apsis struct {
	Kind       ApsisKind
	Time       time.Time // UTC
	DistanceKm float64   // between the centers of the Earth and the Moon
}

// MoonDistance returns the distance between the centers of the Earth and the Moon at t, in
// kilometers (Meeus ch. 47, the terms larger than 2 km).
func MoonDistance(t time.Time) float64 {
	_, _, dist := moonEcliptic(jde(julianDay(t)))
	return dist
}

// moonApproaching reports whether the Moon's distance is decreasing at t, from a difference over
// one minute.
func moonApproaching(t time.Time) bool {
	return MoonDistance(t.Add(30*time.Second)) < MoonDistance(t.Add(-30*time.Second))
}

// MoonApsides returns the Moon's perigees and apogees in the half-open range [from, to), in time
// order. They are the turning points of MoonDistance, found to the second. Because the distance
// changes slowly near a turning point, the truncated series places an apsis only to within some
// minutes of the true instant. Against JPL DE440s the 27 apsides of 2026 differ by at most
// 8 minutes 23 seconds and 25.4 km. The range only selects, as in MoonPhases. It is an error for from to be after to, or for the
// range to be longer than 200 years.
func MoonApsides(from, to time.Time) ([]Apsis, error) {
	if err := checkRange("MoonApsides", from, to); err != nil {
		return nil, err
	}
	var out []Apsis
	lo := from.Truncate(phaseStep).Add(-phaseStep) // a fixed grid, as in MoonPhases
	alo := moonApproaching(lo)
	for lo.Before(to) {
		hi := lo.Add(phaseStep)
		ahi := moonApproaching(hi)
		if ahi != alo {
			at := lo
			h := hi
			for h.Sub(at) > time.Second {
				mid := at.Add(h.Sub(at) / 2)
				if moonApproaching(mid) == alo {
					at = mid
				} else {
					h = mid
				}
			}
			at = h.Round(time.Second)
			kind := Apogee
			if alo { // approaching before, receding after
				kind = Perigee
			}
			if !at.Before(from) && at.Before(to) {
				out = append(out, Apsis{Kind: kind, Time: at.UTC(), DistanceKm: MoonDistance(at)})
			}
		}
		lo, alo = hi, ahi
	}
	return out, nil
}
