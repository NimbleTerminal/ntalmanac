// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"math"
	"testing"
	"time"
)

func checkPosition(t *testing.T, what string, p Position) {
	t.Helper()
	if !(p.Altitude >= -90 && p.Altitude <= 90) || !(p.Azimuth >= 0 && p.Azimuth < 360) {
		t.Fatalf("%s = %+v, want Altitude in [-90, 90] and Azimuth in [0, 360)", what, p)
	}
}

// FuzzSunMoonAndPlanets exercises Sun, Moon, MoonPhase, SiderealTime, Planets,
// and StarFrame over arbitrary instants and observer coordinates.
func FuzzSunMoonAndPlanets(f *testing.F) {
	f.Add(int64(1781289420), 41.0534, -73.5387)
	f.Add(int64(0), 0.0, 0.0)
	f.Add(int64(1767225600), 89.999, 179.999)
	f.Add(int64(1782000000), -89.999, -180.0)

	const minUnix = -62135596800 // 0001-01-01T00:00:00Z
	const maxUnix = 253402300799 // 9999-12-31T23:59:59Z
	polaris, _ := StarByName("Polaris")

	f.Fuzz(func(t *testing.T, unixSec int64, lat, lon float64) {
		if unixSec < minUnix || unixSec > maxUnix {
			return
		}
		if !(lat >= -90 && lat <= 90) || !(lon >= -180 && lon <= 180) {
			return
		}
		at := time.Unix(unixSec, 0).UTC()

		checkPosition(t, "Sun", Sun(at, lat, lon))
		checkPosition(t, "Moon", Moon(at, lat, lon))

		ph := MoonPhase(at)
		if !(ph.Illumination >= 0 && ph.Illumination <= 1) || !(ph.AgeDays >= 0 && ph.AgeDays <= synodicMonth) || ph.Name == "" {
			t.Fatalf("MoonPhase(%s) = %+v", at, ph)
		}

		if gst := SiderealTime(at); !(gst >= 0 && gst < 360) {
			t.Fatalf("SiderealTime(%s) = %v", at, gst)
		}
		if lst := LocalSiderealTime(at, lon); !(lst >= 0 && lst < 360) {
			t.Fatalf("LocalSiderealTime(%s, %v) = %v", at, lon, lst)
		}

		for _, pl := range Planets(at, lat, lon) {
			checkPosition(t, string(pl.Name), pl.Position)
			if !(pl.RA >= 0 && pl.RA < 360) || !(pl.Dec >= -90 && pl.Dec <= 90) || !(pl.GHA >= 0 && pl.GHA < 360) {
				t.Fatalf("planet %s equatorial out of range: %+v", pl.Name, pl)
			}
			if !(pl.DistanceAU > 0) || math.IsNaN(pl.Vmag) || math.IsInf(pl.Vmag, 0) {
				t.Fatalf("planet %s distance/mag invalid: %+v", pl.Name, pl)
			}
		}

		sf := NewStarFrame(at, lat, lon)
		checkPosition(t, "Polaris", sf.Position(polaris))
		e, n, u := sf.Direction(polaris)
		if norm := math.Sqrt(e*e + n*n + u*u); !(math.Abs(norm-1) < 1e-6) {
			t.Fatalf("Direction norm = %v (%v, %v, %v)", norm, e, n, u)
		}
	})
}

// FuzzEventsAndStars checks daily SunEvents/MoonEvents consistency (including
// polar day/night and DST zones), arbitrary Star projections, and StarByName.
func FuzzEventsAndStars(f *testing.F) {
	f.Add(int64(1781222400), 41.0534, -73.5387, int8(-4), 101.287, -16.716, -553.0, -1205.0, "Sirius")
	f.Add(int64(1772928000), 41.0534, -73.5387, int8(-5), 0.0, 89.9, 38.0, -15.0, "Polaris")
	f.Add(int64(1782000000), 89.5, 0.0, int8(0), 359.999, -89.9, 0.0, 0.0, "unknown")

	const minUnix = -62135596800
	const maxUnix = 253402300799

	f.Fuzz(func(t *testing.T, unixSec int64, lat, lon float64, tzHours int8, ra, dec, pmRA, pmDec float64, query string) {
		_, _ = StarByName(query)

		if unixSec < minUnix || unixSec > maxUnix {
			return
		}
		if !(lat >= -90 && lat <= 90) || !(lon >= -180 && lon <= 180) {
			return
		}
		off := int(tzHours%15) * 3600
		loc := time.FixedZone("FZ", off)
		day := time.Unix(unixSec, 0).In(loc)
		start, end := localDay(day, loc)

		se := SunEvents(day, loc, lat, lon)
		if se.HasRise == se.Rise.IsZero() || se.HasSet == se.Set.IsZero() {
			t.Fatalf("SunEvents HasRise/HasSet mismatch: %+v", se)
		}
		if se.HasRise && (se.Rise.Before(start) || se.Rise.After(end)) {
			t.Fatalf("SunEvents Rise %s outside [%s, %s]", se.Rise, start, end)
		}
		if se.HasSet && (se.Set.Before(start) || se.Set.After(end)) {
			t.Fatalf("SunEvents Set %s outside [%s, %s]", se.Set, start, end)
		}

		me := MoonEvents(day, loc, lat, lon)
		if me.HasRise == me.Rise.IsZero() || me.HasSet == me.Set.IsZero() {
			t.Fatalf("MoonEvents HasRise/HasSet mismatch: %+v", me)
		}
		if me.HasRise && (me.Rise.Before(start) || me.Rise.After(end)) {
			t.Fatalf("MoonEvents Rise %s outside [%s, %s]", me.Rise, start, end)
		}
		if me.HasSet && (me.Set.Before(start) || me.Set.After(end)) {
			t.Fatalf("MoonEvents Set %s outside [%s, %s]", me.Set, start, end)
		}

		if !(ra >= 0 && ra < 360) || !(dec >= -90 && dec <= 90) || !(math.Abs(pmRA) <= 50000) || !(math.Abs(pmDec) <= 50000) {
			return
		}
		st := Star{RA: ra, Dec: dec, PMRA: pmRA, PMDec: pmDec}
		raApp, decApp, gha := StarEquatorial(st, day)
		if !(raApp >= 0 && raApp < 360) || !(decApp >= -90 && decApp <= 90) || !(gha >= 0 && gha < 360) {
			t.Fatalf("StarEquatorial(%+v) = (%v, %v, %v)", st, raApp, decApp, gha)
		}
		checkPosition(t, "StarPosition", StarPosition(st, day, lat, lon))
	})
}

// FuzzStarRGB feeds arbitrary float64 values (including NaN and ±Inf) to StarRGB.
func FuzzStarRGB(f *testing.F) {
	for _, bv := range []float64{-0.4, 0, 0.65, 1.5, 2.2, -100, 100, math.NaN(), math.Inf(1), math.Inf(-1)} {
		f.Add(bv)
	}
	f.Fuzz(func(t *testing.T, bv float64) {
		r, g, b := StarRGB(bv)
		if !(r >= 0 && r <= 1) || !(g >= 0 && g <= 1) || !(b >= 0 && b <= 1) {
			t.Fatalf("StarRGB(%v) = (%v, %v, %v) outside [0, 1]", bv, r, g, b)
		}
		if m := math.Max(r, math.Max(g, b)); math.Abs(m-1) > 1e-9 {
			t.Fatalf("StarRGB(%v) peak = %v, want 1", bv, m)
		}
	})
}

// FuzzAlmanac exercises the ecliptic places, the zodiac signs and constellations, the seasons,
// and the Moon's phase and apsis finders over arbitrary instants.
func FuzzAlmanac(f *testing.F) {
	f.Add(int64(1781289420), 30)
	f.Add(int64(0), 1)
	f.Add(int64(-2208988800), 400)
	f.Add(int64(4102444800), 0)

	const minUnix = -62135596800 // 0001-01-01T00:00:00Z
	const maxUnix = 253402300799 // 9999-12-31T23:59:59Z

	f.Fuzz(func(t *testing.T, unixSec int64, days int) {
		if unixSec < minUnix || unixSec > maxUnix || days < 0 || days > 400 {
			return
		}
		at := time.Unix(unixSec, 0).UTC()
		places := []Ecliptic{SunEcliptic(at), MoonEcliptic(at)}
		for _, name := range []PlanetName{Mercury, Venus, Mars, Jupiter, Saturn} {
			e, err := PlanetEcliptic(name, at)
			if err != nil {
				t.Fatal(err)
			}
			places = append(places, e)
		}
		for _, e := range places {
			if !(e.Longitude >= 0 && e.Longitude < 360) || !(e.Latitude >= -90 && e.Latitude <= 90) {
				t.Fatalf("ecliptic place %+v at %v", e, at)
			}
			signs := []Sign{e.TropicalSign()}
			for _, a := range []Ayanamsa{Lahiri, FaganBradley, Raman, Krishnamurti} {
				s, err := e.SiderealSign(a, at)
				if err != nil {
					t.Fatal(err)
				}
				signs = append(signs, s)
			}
			for _, s := range signs {
				if s.Index < 0 || s.Index > 11 || s.Name != signNames[s.Index] || !(s.Degrees >= 0 && s.Degrees < 30) {
					t.Fatalf("sign %+v at %v", s, at)
				}
			}
		}
		if d := MoonDistance(at); !(d > 350000 && d < 410000) {
			t.Fatalf("MoonDistance %v at %v", d, at)
		}
		if s, err := Seasons(at.Year()); err == nil {
			for k := 1; k < 4; k++ {
				if !s[k].Time.After(s[k-1].Time) {
					t.Fatalf("seasons of %d are out of order: %+v", at.Year(), s)
				}
			}
		} else if at.Year() >= 1000 && at.Year() <= 3000 {
			t.Fatal(err)
		}

		to := at.Add(time.Duration(days) * 24 * time.Hour)
		phases, err := MoonPhases(at, to)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range phases {
			if p.Time.Before(at) || !p.Time.Before(to) || (i > 0 && !p.Time.After(phases[i-1].Time)) {
				t.Fatalf("phase %d of %v in [%v, %v)", i, phases, at, to)
			}
		}
		apsides, err := MoonApsides(at, to)
		if err != nil {
			t.Fatal(err)
		}
		for i, a := range apsides {
			if a.Time.Before(at) || !a.Time.Before(to) || (i > 0 && !a.Time.After(apsides[i-1].Time)) ||
				(a.Kind != Perigee && a.Kind != Apogee) {
				t.Fatalf("apsis %d of %v in [%v, %v)", i, apsides, at, to)
			}
		}
	})
}

// FuzzParseConstellationTable feeds arbitrary bytes to the parser of caller-supplied boundary
// tables. It must never panic; a table it accepts has well-formed rows ending in the south polar
// cap, so every position on the sky falls in one of the table's own constellations.
func FuzzParseConstellationTable(f *testing.F) {
	f.Add([]byte("# synthetic\n0 12 0 Ori\n0 24 -90 Oct\n"), 90.0, 30.0)
	f.Add([]byte("0.0000 24.0000  88.0000 UMi\n  8.0000 14.5000  86.5000 UMi\n  0.0000 24.0000 -90.0000 Oct"), 0.0, 90.0)
	f.Add([]byte(""), 0.0, 0.0)
	f.Add([]byte("0 24 0 Ori"), 359.999, -90.0)
	f.Add([]byte("0 24 NaN Ori\n0 24 -90 Oct"), 180.0, 0.0)
	f.Add([]byte("0 25 -90 Oct\r\n\x00"), -720.5, 45.0)

	f.Fuzz(func(t *testing.T, data []byte, ra, dec float64) {
		table, err := ParseConstellationTable(data)
		if err != nil {
			if table != nil {
				t.Fatalf("ParseConstellationTable returned a table with error %v", err)
			}
			return
		}
		if table == nil || len(table.rows) == 0 {
			t.Fatal("ParseConstellationTable accepted input and returned no rows")
		}
		known := map[string]bool{}
		for i, r := range table.rows {
			known[r.con.Abbr] = true
			if len(r.con.Abbr) != 3 || r.con.Name == "" ||
				!(r.raLow >= 0 && r.raLow < r.raHigh && r.raHigh <= 24) || !(r.decLow >= -90 && r.decLow <= 90) {
				t.Fatalf("accepted row %d: %+v", i, r)
			}
			if i > 0 && r.decLow > table.rows[i-1].decLow {
				t.Fatalf("accepted row %d above the row before it: %+v", i, r)
			}
		}
		if last := table.rows[len(table.rows)-1]; last.raLow != 0 || last.raHigh != 24 || last.decLow != -90 {
			t.Fatalf("accepted a table that does not end in the south polar cap: %+v", last)
		}
		if math.IsNaN(ra) || math.IsInf(ra, 0) || !(dec >= -90 && dec <= 90) {
			return
		}
		at := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
		for _, got := range []Constellation{
			table.ConstellationJ2000(ra, dec),
			table.ConstellationOfDate(ra, dec, at),
			table.StarConstellation(Star{RA: ra, Dec: dec}),
			table.Constellation(Ecliptic{Longitude: ra, Latitude: dec}, at),
		} {
			if !known[got.Abbr] || got.Name == "" {
				t.Fatalf("(%v, %v) is in %+v, which is not a constellation of the table", ra, dec, got)
			}
		}
	})
}
