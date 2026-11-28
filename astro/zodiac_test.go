// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSignAt(t *testing.T) {
	cases := []struct {
		lon  float64
		name string
		idx  int
		deg  float64
	}{
		{0, "Aries", 0, 0}, {29.999, "Aries", 0, 29.999}, {30, "Taurus", 1, 0}, {81.85, "Gemini", 2, 21.85},
		{359.5, "Pisces", 11, 29.5}, {360, "Aries", 0, 0}, {-0.5, "Pisces", 11, 29.5}, {725, "Aries", 0, 5},
	}
	for _, c := range cases {
		got := SignAt(c.lon)
		if got.Name != c.name || got.Index != c.idx || math.Abs(got.Degrees-c.deg) > 1e-9 {
			t.Errorf("SignAt(%v) = %+v, want %s (%d) %.3f", c.lon, got, c.name, c.idx, c.deg)
		}
	}
}

// The tropical signs begin at the equinoxes and solstices by definition.
func TestTropicalSignAtSeasons(t *testing.T) {
	s, err := Seasons(2026)
	if err != nil {
		t.Fatal(err)
	}
	// An hour either side of each season, clear of the low-precision Sun's quarter-hour.
	want := [4][2]string{{"Pisces", "Aries"}, {"Gemini", "Cancer"}, {"Virgo", "Libra"}, {"Sagittarius", "Capricorn"}}
	for k, x := range s {
		before := SunEcliptic(x.Time.Add(-time.Hour)).TropicalSign().Name
		after := SunEcliptic(x.Time.Add(time.Hour)).TropicalSign().Name
		if before != want[k][0] || after != want[k][1] {
			t.Errorf("%v: Sun goes from %s to %s, want %s to %s", x.Kind, before, after, want[k][0], want[k][1])
		}
	}
}

func TestEclipticPlaces(t *testing.T) {
	at := utc(2026, 6, 12, 19, 27, 0)
	if e := SunEcliptic(at); e.Latitude != 0 || math.Abs(e.Longitude-81.848) > 0.01 {
		t.Errorf("SunEcliptic = %+v, want longitude 81.848", e)
	}
	// The ecliptic place of a planet must turn back into the RA and Dec it came from.
	_, eps := nutation(jde(julianDay(at)))
	for _, p := range Planets(at, 0, 0) {
		e, err := PlanetEcliptic(p.Name, at)
		if err != nil {
			t.Fatal(err)
		}
		ra, dec := toEquatorial(e.Longitude, e.Latitude, eps)
		if math.Abs(norm360(ra-p.RA+180)-180) > 1e-9 || math.Abs(dec-p.Dec) > 1e-9 {
			t.Errorf("%s: ecliptic %+v gives RA %.6f Dec %.6f, want %.6f %.6f", p.Name, e, ra, dec, p.RA, p.Dec)
		}
		if math.Abs(e.Latitude) > 8 {
			t.Errorf("%s: ecliptic latitude %.2f°", p.Name, e.Latitude)
		}
	}
	if _, err := PlanetEcliptic("Pluto", at); err == nil || !strings.Contains(err.Error(), "Pluto") {
		t.Errorf("PlanetEcliptic(Pluto): %v", err)
	}
	// The Moon's latitude never exceeds its orbit's inclination plus perturbations.
	for d := 0; d < 60; d++ {
		if e := MoonEcliptic(at.AddDate(0, 0, d)); math.Abs(e.Latitude) > 5.4 || e.Longitude < 0 || e.Longitude >= 360 {
			t.Errorf("MoonEcliptic day %d = %+v", d, e)
		}
	}
}

func TestAyanamsa(t *testing.T) {
	j2000 := utc(2000, 1, 1, 12, 0, 0)
	// Each convention's defining value at its own reference instant, and the values usually
	// quoted for 2000 (to the arcminute; tables differ beyond that).
	quoted := map[Ayanamsa]float64{Lahiri: 23 + 51.0/60, FaganBradley: 24 + 44.0/60, Raman: 22 + 24.0/60, Krishnamurti: 23 + 45.0/60}
	for a, want := range quoted {
		got, err := a.Offset(j2000)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(got-want) > 2.0/60 {
			t.Errorf("%v at J2000: %.4f°, usually quoted as %.2f°", a, got, want)
		}
		next, _ := a.Offset(j2000.AddDate(1, 0, 0))
		if rate := (next - got) * 3600; math.Abs(rate-50.29) > 0.2 {
			t.Errorf("%v grows %.2f″ a year, want the precession, 50.29″", a, rate)
		}
	}
	if got, _ := Lahiri.Offset(utc(1956, 3, 21, 0, 0, 0)); math.Abs(got-23.245525) > 1e-4 {
		t.Errorf("Lahiri on 1956-03-21: %.6f°, want 23.245525°", got)
	}
	for _, a := range []Ayanamsa{0, 5, -1} {
		if _, err := a.Offset(j2000); err == nil {
			t.Errorf("Ayanamsa(%d).Offset: no error", int(a))
		}
		if _, err := (Ecliptic{}).SiderealSign(a, j2000); err == nil {
			t.Errorf("SiderealSign with Ayanamsa(%d): no error", int(a))
		}
	}
	if Lahiri.String() != "Lahiri" || FaganBradley.String() != "Fagan-Bradley" || Ayanamsa(0).String() != "Ayanamsa(0)" {
		t.Error("Ayanamsa names are wrong")
	}
	// On 12 June 2026 the Sun is at 21.8° of tropical Gemini and, 24° back, in sidereal Taurus.
	at := utc(2026, 6, 12, 19, 27, 0)
	sun := SunEcliptic(at)
	if got := sun.TropicalSign(); got.Name != "Gemini" || math.Abs(got.Degrees-21.85) > 0.01 {
		t.Errorf("tropical Sun = %+v", got)
	}
	if got, _ := sun.SiderealSign(Lahiri, at); got.Name != "Taurus" || math.Abs(got.Degrees-27.62) > 0.02 {
		t.Errorf("Lahiri Sun = %+v", got)
	}
}

// realBoundaries exercises the published catalog when a developer supplies it.
func realBoundaries(t *testing.T) *ConstellationTable {
	t.Helper()
	path := os.Getenv("NTALMANAC_CONSTELLATIONS")
	if path == "" {
		t.Skip("set NTALMANAC_CONSTELLATIONS to a local VI/42 data.dat for catalog checks")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	table, err := ParseConstellationTable(data)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestParseConstellationTable(t *testing.T) {
	const sample = "# synthetic coverage for parser and lookup tests\n0 12 0 Ori\n0 24 -90 Oct\n"
	table, err := ParseConstellationTable([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if got := table.constellationB1875(1, 0, 0); got.Abbr != "Ori" {
		t.Errorf("east boundary: %+v", got)
	}
	if got := table.constellationB1875(-1, 0, 0); got.Abbr != "Oct" {
		t.Errorf("exclusive upper bound: %+v", got)
	}
	at := utc(2026, 6, 12, 19, 27, 0)
	for _, got := range []Constellation{table.Constellation(SunEcliptic(at), at), table.ConstellationOfDate(90, 30, at), table.ConstellationJ2000(90, 30), table.StarConstellation(Star{RA: 90, Dec: 30})} {
		if got.Abbr != "Ori" {
			t.Errorf("synthetic northern quadrant: %+v", got)
		}
	}
	for _, bad := range []string{"", "0 24 0 Ori", "0 24 -90 Xyz", "0 25 -90 Oct", "0 0 -90 Oct", "0 24 NaN Ori\n0 24 -90 Oct", "0 24 0 Ori\n0 24 10 Ori\n0 24 -90 Oct", "0 24 Oct", "oops 24 0 Ori"} {
		if _, err := ParseConstellationTable([]byte(bad)); err == nil {
			t.Errorf("accepted invalid table %q", bad)
		}
	}
}

func TestConstellationTable(t *testing.T) {
	rows := realBoundaries(t).rows
	seen := map[string]bool{}
	for i, r := range rows {
		seen[r.con.Abbr] = true
		if r.con.Name == "" || !(r.raLow >= 0 && r.raLow < r.raHigh && r.raHigh <= 24) || r.decLow < -90 || r.decLow > 90 {
			t.Errorf("row %d: %+v", i, r)
		}
		if i > 0 && r.decLow > rows[i-1].decLow {
			t.Errorf("row %d: declination %.4f is above the row before it", i, r.decLow)
		}
	}
	for abbr, name := range map[string]string{"Oph": "Ophiuchus", "Cha": "Chamaeleon", "PsA": "Piscis Austrinus", "Boo": "Boötes"} {
		if constellationNames[abbr] != name {
			t.Errorf("%s is named %q, want %q", abbr, constellationNames[abbr], name)
		}
	}
	if len(constellationNames) != 88 {
		t.Errorf("%d constellation names, want 88", len(constellationNames))
	}
	if len(rows) != 357 || len(seen) != 88 {
		t.Errorf("%d rows naming %d constellations, want 357 and 88", len(rows), len(seen))
	}
	if last := rows[len(rows)-1]; last.decLow != -90 || last.raLow != 0 || last.raHigh != 24 {
		t.Errorf("the last row is %+v, want the whole south polar cap", last)
	}
}

// The test positions Roman's catalog gives for checking an implementation (CDS VI/42 ReadMe),
// for the equinox B1950.0.
func TestConstellationRomanCases(t *testing.T) {
	table := realBoundaries(t)
	b1950 := utc(1949, 12, 31, 22, 9, 50)
	cases := []struct {
		raHours, dec float64
		want         string
	}{
		{9.0, 65.0, "UMa"}, {23.5, -20.0, "Aqr"}, {5.12, 9.12, "Ori"}, {9.4555, -19.9, "Hya"},
		{12.8888, 22.0, "Com"}, {15.6687, -12.1234, "Lib"}, {19.0, -40.0, "CrA"}, {6.2222, -81.1234, "Men"},
	}
	for _, c := range cases {
		if got := table.ConstellationOfDate(c.raHours*15, c.dec, b1950); got.Abbr != c.want {
			t.Errorf("(%.4fh, %+.4f°) B1950: %s, want %s", c.raHours, c.dec, got.Abbr, c.want)
		}
	}
}

func TestStarConstellations(t *testing.T) {
	table := realBoundaries(t)
	want := map[string]string{
		"Sirius": "CMa", "Vega": "Lyr", "Polaris": "UMi", "Betelgeuse": "Ori", "Antares": "Sco", "Spica": "Vir",
		"Regulus": "Leo", "Aldebaran": "Tau", "Canopus": "Car", "Achernar": "Eri", "Fomalhaut": "PsA",
		"Acrux": "Cru", "Arcturus": "Boo", "Capella": "Aur",
	}
	for name, abbr := range want {
		s, ok := StarByName(name)
		if !ok {
			t.Fatalf("no star %s", name)
		}
		if got := table.StarConstellation(s); got.Abbr != abbr {
			t.Errorf("%s is in %s (%s), want %s", name, got.Abbr, got.Name, abbr)
		}
		// The same answer from the star's place of date.
		at := utc(2026, 6, 12, 19, 27, 0)
		ra, dec, _ := StarEquatorial(s, at)
		if got := table.ConstellationOfDate(ra, dec, at); got.Abbr != abbr {
			t.Errorf("%s of date is in %s, want %s", name, got.Abbr, abbr)
		}
	}
	if got := table.ConstellationJ2000(0, -90); got.Abbr != "Oct" || got.Name != "Octans" {
		t.Errorf("the south pole is in %+v", got)
	}
	if got := table.ConstellationJ2000(0, 90); got.Abbr != "UMi" {
		t.Errorf("the north pole is in %+v", got)
	}
}

// The Sun crosses thirteen constellations in a year: the twelve of the zodiac and Ophiuchus.
func TestSunConstellations(t *testing.T) {
	table := realBoundaries(t)
	var order []string
	entered := map[string]time.Time{}
	for d := utc(2026, 1, 1, 0, 0, 0); d.Year() == 2026; d = d.Add(time.Hour) {
		c := table.Constellation(SunEcliptic(d), d).Abbr
		if len(order) == 0 || order[len(order)-1] != c {
			order = append(order, c)
			entered[c] = d
		}
	}
	want := "Sgr Cap Aqr Psc Ari Tau Gem Cnc Leo Vir Lib Sco Oph Sgr"
	if got := strings.Join(order, " "); got != want {
		t.Errorf("the Sun's constellations in 2026: %s, want %s", got, want)
	}
	// It enters Ophiuchus at the end of November and leaves in the third week of December.
	if d := entered["Oph"]; d.Month() != time.November || d.Day() < 28 {
		t.Errorf("the Sun enters Ophiuchus on %s", d.Format("2 January"))
	}
}
