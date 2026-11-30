// Copyright (c) 2026 Neomantra Corp.

package ntalmanac_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/tide"
	"nimbleterminal.dev/ntalmanac/tide/noaa"
)

// TestGuideOutput runs the examples of the guide in docs/hugo/content/guide and checks that the
// output each page prints is what the library produces. When an example changes, change it here
// and on its page together.
func TestGuideOutput(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ny, err := time.LoadLocation("America/New_York")
	must(err)
	stamford, err := noaa.Station("8469198")
	must(err)
	at := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
	lat, lon := 41.04, -73.54

	// want maps a page to the text it must contain.
	want := map[string][]string{}
	add := func(page string, b *strings.Builder) { want[page] = append(want[page], b.String()) }

	{ // getting-started: a complete program
		var b strings.Builder
		info, km, err := noaa.Nearest(lat, lon)
		must(err)
		st, err := noaa.Station(info.ID)
		must(err)
		day := time.Date(2026, 6, 12, 0, 0, 0, 0, ny)
		clock := func(x time.Time) string { return x.Round(time.Minute).In(ny).Format("15:04") }
		datum := st.DefaultDatum()
		fmt.Fprintf(&b, "%s (%s), %.1f km away · heights m above %s\n", st.Name, st.ID, km, datum)
		events, err := st.Extremes(day, day.AddDate(0, 0, 1), datum)
		must(err)
		for _, e := range events {
			fmt.Fprintf(&b, "  %s  %-4s %5.2f\n", clock(e.Time), e.Kind, e.Height)
		}
		sun := astro.SunEvents(day, ny, st.Lat, st.Lon)
		fmt.Fprintf(&b, "  sunrise %s  sunset %s\n", clock(sun.Rise), clock(sun.Set))
		phase := astro.MoonPhase(day.Add(12 * time.Hour))
		fmt.Fprintf(&b, "  moon: %s, %.0f%% lit\n", phase.Name, phase.Illumination*100)
		add("getting-started", &b)
	}

	{ // stations
		var b strings.Builder
		info, km, err := noaa.Nearest(39.74, -104.99)
		must(err)
		fmt.Fprintf(&b, "%s %s (%s), %.0f km\n", info.ID, info.Name, info.Region, km)
		add("stations", &b)

		b.Reset()
		info, km, err = noaa.Nearest(-17.0, -179.9)
		must(err)
		fmt.Fprintf(&b, "finds %s, at %.1f°E, %.0f km away", "Suva, Fiji", info.Lon, km)
		if info.Region != "Fiji" || !strings.HasPrefix(info.Name, "SUVA") {
			t.Errorf("nearest to the antimeridian point is %s %s (%s), not Suva", info.ID, info.Name, info.Region)
		}
		add("stations", &b)

		b.Reset()
		_, err = noaa.Station("0000000")
		fmt.Fprintf(&b, "`%v`", err)
		add("stations", &b)

		b.Reset()
		fmt.Fprintf(&b, "The pack has %s of the", comma(noaa.Pack().Len()))
		add("stations", &b)
	}

	{ // tides
		var b strings.Builder
		s, err := stamford.State(at, stamford.DefaultDatum())
		must(err)
		fmt.Fprintf(&b, "%.2f m, rising=%v\n", s.Height, s.Rising)
		fmt.Fprintf(&b, "last %s %.2f m at %s\n", s.Prev.Kind, s.Prev.Height, s.Prev.Time.Format("15:04Z"))
		fmt.Fprintf(&b, "next %s %.2f m in %s\n", s.Next.Kind, s.Next.Height, s.Next.Time.Sub(at).Round(time.Second))
		add("tides", &b)

		b.Reset()
		from := time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)
		events, err := stamford.Extremes(from, from.Add(24*time.Hour), stamford.DefaultDatum())
		must(err)
		for _, e := range events {
			fmt.Fprintf(&b, "%s %-4s %5.2f\n", e.Time.Format("15:04:05Z"), e.Kind, e.Height)
		}
		add("tides", &b)

		b.Reset()
		three := 0
		for d := time.Date(2026, 1, 1, 0, 0, 0, 0, ny); d.Year() == 2026; d = d.AddDate(0, 0, 1) {
			ev, err := stamford.Extremes(d, d.AddDate(0, 0, 1), "")
			must(err)
			if len(ev) == 3 {
				three++
			}
		}
		fmt.Fprintf(&b, "Stamford has only three on %d days of 2026", three)
		add("tides", &b)

		// time: the next low water in three zones
		b.Reset()
		next := s.Next.Time
		for _, z := range []*time.Location{time.UTC, ny, stamford.StandardZone()} {
			b.Reset()
			fmt.Fprintf(&b, "// %s", next.In(z).Format("15:04 MST"))
			add("time", &b)
		}
	}

	{ // datums
		var b strings.Builder
		missing := 0
		for _, d := range []string{tide.MLLW, tide.MSL, tide.MHW, tide.NAVD88} {
			h, err := stamford.Height(at, d)
			must(err)
			fmt.Fprintf(&b, "%-6s %+.2f\n", d, h)
		}
		add("datums", &b)

		b.Reset()
		_, err := stamford.Height(at, "CD")
		fmt.Fprintf(&b, "%v\n", err)
		add("datums", &b)

		b.Reset()
		pier, err := noaa.Station("8454658")
		must(err)
		_, err = pier.Height(at, "")
		fmt.Fprintf(&b, "// %v\n", err)
		add("datums", &b)

		b.Reset()
		mslOnly := 0
		for _, i := range noaa.Pack().Stations() {
			st, err := noaa.Station(i.ID)
			must(err)
			if _, ok := st.Datums[tide.NAVD88]; !ok {
				missing++
			}
			if st.DefaultDatum() == tide.MSL {
				mslOnly++
			}
		}
		fmt.Fprintf(&b, "%d of the %s packed stations do not have it.", missing, comma(noaa.Pack().Len()))
		add("datums", &b)
		b.Reset()
		fmt.Fprintf(&b, "NOAA publishes no datums for %d of the packed stations", mslOnly)
		add("datums", &b)
	}

	{ // sun-moon
		var b strings.Builder
		sun, moon := astro.Sun(at, lat, lon), astro.Moon(at, lat, lon)
		fmt.Fprintf(&b, "Sun  alt %.1f° az %.1f°\n", sun.Altitude, sun.Azimuth)
		fmt.Fprintf(&b, "Moon alt %.1f° az %.1f°\n", moon.Altitude, moon.Azimuth)
		add("sun-moon", &b)

		b.Reset()
		p := astro.MoonPhase(at)
		fmt.Fprintf(&b, "%s, %.0f%% lit, %.1f days old\n", p.Name, p.Illumination*100, p.AgeDays)
		add("sun-moon", &b)

		b.Reset()
		day := time.Date(2026, 6, 12, 0, 0, 0, 0, ny)
		fmt.Fprintf(&b, "astronomical dusk exists, at %s;", astro.SunEvents(day, ny, lat, lon).AstroDusk.In(ny).Format("15:04"))
		add("sun-moon", &b)
	}

	{ // planets-stars
		var b strings.Builder
		night := time.Date(2026, 6, 13, 2, 30, 0, 0, time.UTC)
		for _, p := range astro.Planets(night, lat, lon) {
			if p.Altitude > 0 {
				fmt.Fprintf(&b, "%-7s alt %4.1f° az %5.1f° V %+.1f\n", p.Name, p.Altitude, p.Azimuth, p.Vmag)
			}
		}
		add("planets-stars", &b)

		b.Reset()
		fmt.Fprintf(&b, "%d stars at 1.5, all %s at 6.5", len(astro.Stars(1.5)), comma(len(astro.Stars(6.5))))
		add("planets-stars", &b)
	}

	{ // almanac: seasons, phases, apsides and the zodiac
		var b strings.Builder
		seasons, err := astro.Seasons(2026)
		must(err)
		for _, x := range seasons {
			fmt.Fprintf(&b, "%-17s %s\n", x.Kind, x.Time.Format("2 Jan 15:04 UTC"))
		}
		add("almanac", &b)

		b.Reset()
		from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		phases, err := astro.MoonPhases(from, from.AddDate(0, 1, 0))
		must(err)
		for _, p := range phases {
			fmt.Fprintf(&b, "%-13s %s\n", p.Name, p.Time.Format("2 Jan 15:04 UTC"))
		}
		add("almanac", &b)

		b.Reset()
		apsides, err := astro.MoonApsides(from, from.AddDate(0, 1, 0))
		must(err)
		for _, a := range apsides {
			fmt.Fprintf(&b, "%-7s %s  %.0f km\n", a.Kind, a.Time.Format("2 Jan 15:04 UTC"), a.DistanceKm)
		}
		add("almanac", &b)

		b.Reset()
		sun := astro.SunEcliptic(at)
		trop := sun.TropicalSign()
		sid, err := sun.SiderealSign(astro.Lahiri, at)
		must(err)
		fmt.Fprintf(&b, "longitude %.2f°\n", sun.Longitude)
		fmt.Fprintf(&b, "tropical  %s %.1f°\n", trop.Name, trop.Degrees)
		fmt.Fprintf(&b, "sidereal  %s %.1f° (Lahiri)\n", sid.Name, sid.Degrees)
		add("almanac", &b)

		b.Reset()
		row := func(name string, e astro.Ecliptic) {
			s, err := e.SiderealSign(astro.Lahiri, at)
			must(err)
			fmt.Fprintf(&b, "%-8s %-12s %s\n", name, e.TropicalSign().Name, s.Name)
		}
		row("Sun", astro.SunEcliptic(at))
		row("Moon", astro.MoonEcliptic(at))
		for _, n := range []astro.PlanetName{astro.Mercury, astro.Venus, astro.Mars, astro.Jupiter, astro.Saturn} {
			e, err := astro.PlanetEcliptic(n, at)
			must(err)
			row(string(n), e)
		}
		add("almanac", &b)

		for _, a := range []astro.Ayanamsa{astro.Lahiri, astro.FaganBradley, astro.Raman, astro.Krishnamurti} {
			b.Reset()
			off, err := a.Offset(at)
			must(err)
			fmt.Fprintf(&b, "| %.2f° |", off)
			add("almanac", &b)
		}

		// The supermoon and the Sun's days in three constellations.
		b.Reset()
		year := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		all, err := astro.MoonPhases(year, year.AddDate(1, 0, 0))
		must(err)
		var close []string
		for _, p := range all {
			if d := astro.MoonDistance(p.Time); p.Name == "full moon" && d < 360000 {
				close = append(close, fmt.Sprintf("the full moon of %s qualifies, at %s km", p.Time.Format("2 January"), comma(int(d+0.5))))
			}
		}
		if len(close) != 1 {
			t.Errorf("full moons of 2026 within 360,000 km: %v, the guide says one", close)
		} else {
			b.WriteString(close[0])
			add("almanac", &b)
		}

	}

	{ // facts the pages state in prose
		var b strings.Builder
		from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		events, err := stamford.Extremes(from, from.AddDate(0, 1, 0), "")
		must(err)
		var top tide.Event
		for _, e := range events {
			if e.Kind == tide.High && e.Height > top.Height {
				top = e
			}
		}
		fmt.Fprintf(&b, "highest high water of June follows on the %dth, at %.2f m above MLLW", top.Time.Day(), top.Height)
		add("almanac", &b)

		b.Reset()
		la, err := time.LoadLocation("America/Los_Angeles")
		must(err)
		day := time.Date(2026, 6, 12, 0, 0, 0, 0, la)
		low := func(id string) tide.Event {
			st, err := noaa.Station(id)
			must(err)
			ev, err := st.Extremes(day, day.AddDate(0, 0, 1), st.DefaultDatum())
			must(err)
			return ev[0]
		}
		fmt.Fprintf(&b, "the low water there is `%.2f m` about MSL, while the San Francisco station (`9414290`) a few kilometers away reports the same low as `%.2f m` about MLLW", low("9414305").Height, low("9414290").Height)
		add("datums", &b)

		oslo, err := time.LoadLocation("Europe/Oslo")
		must(err)
		if ev := astro.SunEvents(time.Date(2026, 6, 21, 0, 0, 0, 0, oslo), oslo, 78.22, 15.65); ev.HasRise || ev.HasSet {
			t.Error("sun-moon says the Sun neither rises nor sets at Longyearbyen on 21 June")
		}
		london, err := time.LoadLocation("Europe/London")
		must(err)
		if ev := astro.SunEvents(time.Date(2026, 6, 12, 0, 0, 0, 0, london), london, 55.95, -3.19); !ev.NauticalDusk.IsZero() || !ev.AstroDusk.IsZero() {
			t.Error("sun-moon says Edinburgh has no nautical or astronomical dusk on 12 June")
		}
		b.Reset()
		none := 0
		for d := time.Date(2026, 1, 1, 0, 0, 0, 0, ny); d.Year() == 2026; d = d.AddDate(0, 0, 1) {
			if !astro.MoonEvents(d, ny, lat, lon).HasRise {
				none++
			}
		}
		fmt.Fprintf(&b, "(%d days without a moonrise at Stamford in 2026)", none)
		add("sun-moon", &b)
	}

	{ // packs
		var b strings.Builder
		var mine []*tide.Station
		for _, i := range noaa.Pack().Stations() {
			if i.Region == "CT" || i.Region == "NY" {
				st, err := noaa.Station(i.ID)
				must(err)
				mine = append(mine, st)
			}
		}
		data, err := tide.EncodePack(mine, noaa.Pack().Source())
		must(err)
		pack, err := tide.ParsePack(data)
		must(err)
		fmt.Fprintf(&b, "That is %d stations in %s bytes.", pack.Len(), comma(len(data)))
		add("packs", &b)
	}

	for page, texts := range want {
		path := filepath.Join("docs", "hugo", "content", "guide", page+".md")
		data, err := os.ReadFile(path)
		must(err)
		for _, text := range texts {
			if !strings.Contains(string(data), text) {
				t.Errorf("%s does not contain what the library now prints:\n%s", path, text)
			}
		}
	}
}

// comma formats n with thousands separators, as the guide writes counts.
func comma(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
