// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"
)

func angleDiffDeg(a, b float64) float64 {
	d := math.Mod(a-b+540, 360) - 180
	if d < -180 {
		d += 360
	}
	return math.Abs(d)
}

func TestUSNOCelnavStarsAriesAndPlanets(t *testing.T) {
	b, err := os.ReadFile("testdata/celnav-2026-06-12T1927Z.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Properties struct {
			Data []struct {
				Object        string `json:"object"`
				NavStarNumber any    `json:"nav_star_number"`
				AlmanacData   struct {
					Dec float64 `json:"dec"`
					GHA float64 `json:"gha"`
					Hc  float64 `json:"hc"`
					Zn  float64 `json:"zn"`
				} `json:"almanac_data"`
				AltitudeCorrections struct {
					PA   float64 `json:"pa"`
					Refr float64 `json:"refr"`
				} `json:"altitude_corrections"`
			} `json:"data"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
	frame := NewStarFrame(at, stamfordLat, stamfordLon)

	var starCount, planetCount int
	var worstStarEq, worstStarAlt, worstStarAz float64
	var worstPlanetEq, worstPlanetAlt, worstPlanetAz float64

	for _, row := range raw.Properties.Data {
		switch row.Object {
		case "Sun", "Moon":
			continue
		case "ARIES":
			got := SiderealTime(at)
			errDeg := angleDiffDeg(got, row.AlmanacData.GHA)
			t.Logf("Aries GHA: got %.6f°, USNO %.6f° (err %.6f°)", got, row.AlmanacData.GHA, errDeg)
			if errDeg > 0.002 {
				t.Errorf("SiderealTime = %.6f°, want %.6f° ± 0.002°", got, row.AlmanacData.GHA)
			}
			lst := LocalSiderealTime(at, stamfordLon)
			if angleDiffDeg(lst, norm360(got+stamfordLon)) > 1e-12 {
				t.Errorf("LocalSiderealTime = %.6f°, want %.6f°", lst, norm360(got+stamfordLon))
			}
		case "Venus", "Mars", "Jupiter", "Saturn", "Mercury":
			planetCount++
			ps, err := Planet(PlanetName(row.Object), at, stamfordLat, stamfordLon)
			if err != nil {
				t.Fatalf("Planet(%q): %v", row.Object, err)
			}
			wantAppAlt := row.AlmanacData.Hc - row.AltitudeCorrections.Refr - row.AltitudeCorrections.PA
			dGHA := angleDiffDeg(ps.GHA, row.AlmanacData.GHA) * cosd(row.AlmanacData.Dec)
			dDec := math.Abs(ps.Dec - row.AlmanacData.Dec)
			eqErr := math.Hypot(dGHA, dDec)
			altErr := math.Abs(ps.Altitude - wantAppAlt)
			azErr := angleDiffDeg(ps.Azimuth, row.AlmanacData.Zn)
			worstPlanetEq = math.Max(worstPlanetEq, eqErr)
			worstPlanetAlt = math.Max(worstPlanetAlt, altErr)
			worstPlanetAz = math.Max(worstPlanetAz, azErr)
			t.Logf("Planet %-7s V=%+5.2f eqErr=%.4f° altErr=%.4f° azErr=%.4f°", row.Object, ps.Vmag, eqErr, altErr, azErr)
			if eqErr > 0.03 || altErr > 0.03 || azErr > 0.03 {
				t.Errorf("%s: got GHA %.4f Dec %.4f Alt %.4f Az %.4f; USNO GHA %.4f Dec %.4f Alt %.4f Az %.4f",
					row.Object, ps.GHA, ps.Dec, ps.Altitude, ps.Azimuth,
					row.AlmanacData.GHA, row.AlmanacData.Dec, wantAppAlt, row.AlmanacData.Zn)
			}
		default:
			if row.NavStarNumber == nil {
				t.Fatalf("unexpected USNO object %q", row.Object)
			}
			starCount++
			st, ok := StarByName(row.Object)
			if !ok {
				t.Fatalf("StarByName(%q) not found", row.Object)
			}
			if num, isNum := row.NavStarNumber.(float64); isNum && st.NavNumber != int(num) {
				t.Errorf("%s: NavNumber = %d, USNO has %d", row.Object, st.NavNumber, int(num))
			}

			_, dec, gha := StarEquatorial(st, at)
			dGHA := angleDiffDeg(gha, row.AlmanacData.GHA) * cosd(row.AlmanacData.Dec)
			dDec := math.Abs(dec - row.AlmanacData.Dec)
			eqErr := math.Hypot(dGHA, dDec)

			pos := StarPosition(st, at, stamfordLat, stamfordLon)
			fPos := frame.Position(st)
			if math.Abs(pos.Altitude-fPos.Altitude) > 1e-9 || angleDiffDeg(pos.Azimuth, fPos.Azimuth) > 1e-9 {
				t.Errorf("%s: StarPosition %+v != StarFrame.Position %+v", row.Object, pos, fPos)
			}

			wantAppAlt := row.AlmanacData.Hc - row.AltitudeCorrections.Refr
			altErr := math.Abs(pos.Altitude - wantAppAlt)
			azErr := angleDiffDeg(pos.Azimuth, row.AlmanacData.Zn)
			worstStarEq = math.Max(worstStarEq, eqErr)
			worstStarAlt = math.Max(worstStarAlt, altErr)
			worstStarAz = math.Max(worstStarAz, azErr)

			// Near the horizon (Alpheratz at 1.3°), Sæmundsson vs USNO's atmospheric model differs
			// by ~0.01° in refraction; everywhere else agreement is < 0.003°.
			altTol := 0.005
			if row.AlmanacData.Hc < 5 {
				altTol = 0.02
			}
			if eqErr > 0.002 || altErr > altTol || azErr > 0.005 {
				t.Errorf("%s: eqErr=%.5f° altErr=%.5f° azErr=%.5f° (got alt %.4f az %.4f, USNO %.4f %.4f)",
					row.Object, eqErr, altErr, azErr, pos.Altitude, pos.Azimuth, wantAppAlt, row.AlmanacData.Zn)
			}
		}
	}

	if starCount != 28 {
		t.Fatalf("checked %d USNO stars, want 28", starCount)
	}
	if planetCount != 3 {
		t.Fatalf("checked %d USNO planets, want 3 (Venus, Mars, Jupiter)", planetCount)
	}
	t.Logf("28 USNO stars: worst eq %.5f° (%.2f″), alt %.5f°, az %.5f°", worstStarEq, worstStarEq*3600, worstStarAlt, worstStarAz)
	t.Logf("3 USNO planets: worst eq %.5f°, alt %.5f°, az %.5f°", worstPlanetEq, worstPlanetAlt, worstPlanetAz)
}

func TestCatalogInvariants(t *testing.T) {
	all := Stars(MaxCatalogMagnitude)
	if len(all) != 8884 {
		t.Fatalf("len(Stars(6.5)) = %d, want 8884", len(all))
	}
	if all[0].Name != "Sirius" || all[0].HR != 2491 || all[0].Vmag > -1.4 {
		t.Fatalf("brightest star = %+v, want Sirius (HR 2491)", all[0])
	}
	for i := 1; i < len(all); i++ {
		if all[i].Vmag < all[i-1].Vmag {
			t.Fatalf("catalog not sorted at %d: %v < %v", i, all[i].Vmag, all[i-1].Vmag)
		}
	}
	if got := Stars(-10); got != nil {
		t.Errorf("Stars(-10) = %v, want nil", got)
	}
	// Mutating the returned slice must not affect subsequent calls.
	sub := Stars(1.0)
	origName := sub[0].Name
	sub[0].Name = "mutated"
	if Stars(1.0)[0].Name != origName {
		t.Fatal("Stars slice mutation leaked into catalog")
	}

	nav := NavigationalStars()
	if len(nav) != 58 {
		t.Fatalf("len(NavigationalStars()) = %d, want 58", len(nav))
	}
	for i := 0; i < 57; i++ {
		if nav[i].NavNumber != i+1 || nav[i].Name == "" {
			t.Errorf("nav[%d] = %+v, want NavNumber %d", i, nav[i], i+1)
		}
	}
	if nav[57].Name != "Polaris" || nav[57].NavNumber != 0 {
		t.Errorf("nav[57] = %+v, want Polaris", nav[57])
	}

	for _, q := range []string{"sirius", "POLARIS", "Alpha Centauri", "Al Na'ir", "Kaus"} {
		if _, ok := StarByName(q); !ok {
			t.Errorf("StarByName(%q) failed", q)
		}
	}
}

func TestPolarisStaysNorthAtStamford(t *testing.T) {
	polaris, ok := StarByName("Polaris")
	if !ok {
		t.Fatal("missing Polaris")
	}
	start := time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)
	for h := 0; h < 24; h += 3 {
		p := StarPosition(polaris, start.Add(time.Duration(h)*time.Hour), stamfordLat, stamfordLon)
		// Polaris lies within ~0.65° of the north celestial pole, so its altitude stays near
		// Stamford's latitude (41.05°) and its azimuth near 0°/360° all day and night.
		if math.Abs(p.Altitude-stamfordLat) > 1.0 || angleDiffDeg(p.Azimuth, 0) > 1.0 {
			t.Errorf("hour %d: Polaris = %+v, want alt ≈ %.2f° az ≈ 0°", h, p, stamfordLat)
		}
	}
}

func TestStarFrameZeroAllocAndDirectionAgreement(t *testing.T) {
	at := time.Date(2026, 6, 12, 3, 0, 0, 0, time.UTC)
	f := NewStarFrame(at, stamfordLat, stamfordLon)

	// Warm up sync.Once catalog load.
	var count int
	f.ForEachCatalogStar(2.0, func(s Star, e, n, u float64) {
		count++
		e2, n2, u2 := f.Direction(s)
		if math.Abs(e-e2) > 1e-12 || math.Abs(n-n2) > 1e-12 || math.Abs(u-u2) > 1e-12 {
			t.Fatalf("%s: ForEachCatalogStar (%v,%v,%v) != Direction (%v,%v,%v)", s.Name, e, n, u, e2, n2, u2)
		}
		norm := math.Sqrt(e*e + n*n + u*u)
		if math.Abs(norm-1) > 1e-9 {
			t.Fatalf("%s: unit norm = %v", s.Name, norm)
		}
	})
	if count < 40 {
		t.Fatalf("count(Vmag<=2.0) = %d, want >= 40", count)
	}

	allocs := testing.AllocsPerRun(10, func() {
		f.ForEachCatalogStar(6.5, func(_ Star, _, _, _ float64) {})
	})
	if allocs != 0 {
		t.Errorf("ForEachCatalogStar allocated %v times per run, want 0", allocs)
	}
}

func TestStarRGBAndPlanetsAPI(t *testing.T) {
	rBlue, _, bBlue := StarRGB(-0.2)
	rSun, gSun, bSun := StarRGB(0.65)
	rRed, _, bRed := StarRGB(1.75)
	if !(bBlue > rBlue && bBlue == 1) {
		t.Errorf("blue star RGB = (%v, _, %v)", rBlue, bBlue)
	}
	if !(rSun == 1 && gSun > 0.85 && bSun > 0.75) {
		t.Errorf("solar star RGB = (%v, %v, %v)", rSun, gSun, bSun)
	}
	if !(rRed == 1 && rRed > bRed*2) {
		t.Errorf("red star RGB = (%v, _, %v)", rRed, bRed)
	}

	at := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
	ps := Planets(at, stamfordLat, stamfordLon)
	if len(ps) != 5 || ps[0].Name != Mercury || ps[1].Name != Venus || ps[4].Name != Saturn {
		t.Fatalf("Planets = %+v", ps)
	}
	if _, err := Planet("Pluto", at, stamfordLat, stamfordLon); err == nil {
		t.Error("Planet(Pluto) succeeded, want error")
	}
}

// No star is at least as bright as a magnitude that is not a number.
func TestStarsNaNMagnitude(t *testing.T) {
	if got := Stars(math.NaN()); len(got) != 0 {
		t.Errorf("Stars(NaN) returned %d stars, want none", len(got))
	}
	n := 0
	NewStarFrame(time.Date(2026, 6, 12, 2, 0, 0, 0, time.UTC), stamfordLat, stamfordLon).
		ForEachCatalogStar(math.NaN(), func(Star, float64, float64, float64) { n++ })
	if n != 0 {
		t.Errorf("ForEachCatalogStar(NaN) visited %d stars, want none", n)
	}
	if all := Stars(math.Inf(1)); len(all) != len(Stars(MaxCatalogMagnitude)) {
		t.Errorf("Stars(+Inf) returned %d stars, want the whole catalog", len(all))
	}
}

// A nil table has no boundaries, like the zero value: every lookup is the empty Constellation.
func TestNilConstellationTable(t *testing.T) {
	var table *ConstellationTable
	at := time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)
	vega, _ := StarByName("Vega")
	for name, got := range map[string]Constellation{
		"ConstellationJ2000":  table.ConstellationJ2000(279.2, 38.8),
		"ConstellationOfDate": table.ConstellationOfDate(279.2, 38.8, at),
		"Constellation":       table.Constellation(SunEcliptic(at), at),
		"StarConstellation":   table.StarConstellation(vega),
	} {
		if got != (Constellation{}) {
			t.Errorf("%s on a nil table = %+v, want the empty Constellation", name, got)
		}
	}
}
