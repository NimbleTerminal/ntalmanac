// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"fmt"
	"math"
	"time"
)

// Ecliptic is a body's apparent geocentric place on the ecliptic: referred to the true equinox
// of date, as seen from the Earth's center.
type Ecliptic struct {
	Longitude float64 // degrees along the ecliptic from the March equinox, in [0, 360)
	Latitude  float64 // degrees north of the ecliptic, in [-90, 90]
}

// SunEcliptic returns the Sun's apparent ecliptic place at t. Its latitude is taken as 0 (it is
// never more than 1.2″).
func SunEcliptic(t time.Time) Ecliptic {
	lambda, _ := sunEcliptic(jde(julianDay(t)))
	return Ecliptic{Longitude: lambda}
}

// MoonEcliptic returns the Moon's apparent geocentric ecliptic place at t.
func MoonEcliptic(t time.Time) Ecliptic {
	je := jde(julianDay(t))
	lambda, beta, _ := moonEcliptic(je)
	dpsi, _ := nutation(je)
	return Ecliptic{Longitude: norm360(lambda + dpsi), Latitude: beta}
}

// PlanetEcliptic returns the apparent geocentric ecliptic place of a naked-eye planet at t.
// An unknown planet is an error, as from Planet.
func PlanetEcliptic(name PlanetName, t time.Time) (Ecliptic, error) {
	p, err := Planet(name, t, 0, 0) // RA and Dec are geocentric: the observer does not matter
	if err != nil {
		return Ecliptic{}, err
	}
	_, eps := nutation(jde(julianDay(t)))
	return equatorialToEcliptic(p.RA, p.Dec, eps), nil
}

// equatorialToEcliptic converts right ascension and declination to ecliptic longitude and
// latitude at obliquity eps (all degrees).
func equatorialToEcliptic(ra, dec, eps float64) Ecliptic {
	lon := math.Atan2(float64(sind(ra)*cosd(eps))+float64(math.Tan(dec*deg2rad)*sind(eps)), cosd(ra)) * rad2deg
	lat := math.Asin(math.Max(-1, math.Min(1, float64(sind(dec)*cosd(eps))-float64(cosd(dec)*sind(eps)*sind(ra))))) * rad2deg
	return Ecliptic{Longitude: norm360(lon), Latitude: lat}
}

var signNames = [12]string{
	"Aries", "Taurus", "Gemini", "Cancer", "Leo", "Virgo",
	"Libra", "Scorpio", "Sagittarius", "Capricorn", "Aquarius", "Pisces",
}

// Sign is one of the twelve 30° divisions of a zodiac, and a place within it.
type Sign struct {
	Index   int     // 0 for Aries through 11 for Pisces
	Name    string  // "Aries", "Taurus", ... "Pisces"
	Degrees float64 // degrees into the sign, in [0, 30)
}

// SignAt returns the sign holding a zodiacal longitude in degrees: twelve equal 30° divisions
// counted from 0° of Aries. The longitude is reduced to [0, 360) first.
func SignAt(longitude float64) Sign {
	lon := norm360(longitude)
	i := int(lon / 30)
	if i > 11 { // lon just under 360 can round up in the division
		i = 11
	}
	return Sign{Index: i, Name: signNames[i], Degrees: lon - float64(i)*30}
}

// TropicalSign returns the sign of the tropical zodiac, the one Western astrology uses: the
// ecliptic divided into twelve equal signs starting at the March equinox of date. The signs
// take their names from constellations but no longer line up with them (see Constellation).
func (e Ecliptic) TropicalSign() Sign { return SignAt(e.Longitude) }

// Ayanamsa names a convention for where the sidereal zodiac starts: how far 0° of sidereal Aries
// lies from the March equinox. Astrological traditions disagree, by up to a few degrees, and none
// is an astronomical measurement. The zero value is not a convention.
type Ayanamsa int

const (
	// Lahiri (Chitrapaksha) is the Indian national calendar's convention and the most widely
	// used in Vedic astrology: 23°15′ at the March equinox of 1956.
	Lahiri Ayanamsa = iota + 1
	// FaganBradley is the usual convention of Western sidereal astrology.
	FaganBradley
	// Raman is B. V. Raman's convention.
	Raman
	// Krishnamurti is the convention of the Krishnamurti Paddhati system.
	Krishnamurti
)

// ayanamsaEpochs gives each convention's value in degrees at a reference instant (Julian Day,
// Terrestrial Time). The Lahiri value is the Indian Calendar Reform Committee's 23°15′00.658″ for
// 21 March 1956 less its 16.769″ mean-to-true correction; the others are the values in general
// use for 1950.0 (Fagan-Bradley) and 1900.0 (Raman, Krishnamurti).
var ayanamsaEpochs = [...]struct {
	name     string
	jd, degs float64
}{
	Lahiri:       {"Lahiri", 2435553.5, 23.250182778 - 0.004658035},
	FaganBradley: {"Fagan-Bradley", 2433282.42346, 24.042044444},
	Raman:        {"Raman", 2415020.0, 360 - 338.98556},
	Krishnamurti: {"Krishnamurti", 2415020.0, 360 - 337.636111},
}

// String returns the convention's name, or "Ayanamsa(n)" for a value that is not one.
func (a Ayanamsa) String() string {
	if a >= Lahiri && int(a) < len(ayanamsaEpochs) {
		return ayanamsaEpochs[a].name
	}
	return fmt.Sprintf("Ayanamsa(%d)", int(a))
}

// generalPrecession returns the accumulated general precession in longitude since J2000.0, in
// degrees, at Terrestrial Time jde (IAU 1976, Lieske).
func generalPrecession(jde float64) float64 {
	T := (jde - 2451545) / 36525
	return T * (5029.0966 + T*(1.11113-float64(0.000006*T))) / 3600
}

// Offset returns the ayanamsa at t in degrees: the convention's value at its reference instant
// carried to t by the IAU 1976 general precession in longitude (about 50.3″ a year). A tropical
// longitude less this offset is a sidereal longitude. Published tables for one convention differ
// among themselves by arcseconds to an arcminute, depending on the precession model. A value
// that is not one of the named conventions is an error.
func (a Ayanamsa) Offset(t time.Time) (float64, error) {
	if a < Lahiri || int(a) >= len(ayanamsaEpochs) {
		return 0, fmt.Errorf("astro: unknown ayanamsa %d (available: Lahiri, FaganBradley, Raman, Krishnamurti)", int(a))
	}
	ep := ayanamsaEpochs[a]
	return ep.degs + generalPrecession(jde(julianDay(t))) - generalPrecession(ep.jd), nil
}

// SiderealSign returns the sign of a sidereal zodiac, as Vedic (Jyotisha) and Western sidereal
// astrology use: twelve equal signs fixed against the stars, offset from the tropical zodiac by
// the ayanamsa a at t. The longitude is referred to the mean equinox first (the nutation in
// longitude, under 0.006°, is removed), as the ayanamsa is. t must be the instant e was
// computed for. An unknown ayanamsa is an error.
func (e Ecliptic) SiderealSign(a Ayanamsa, t time.Time) (Sign, error) {
	off, err := a.Offset(t)
	if err != nil {
		return Sign{}, err
	}
	dpsi, _ := nutation(jde(julianDay(t)))
	return SignAt(e.Longitude - dpsi - off), nil
}
