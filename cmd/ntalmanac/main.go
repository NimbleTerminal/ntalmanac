// Copyright (c) 2026 Neomantra Corp.

// Command ntalmanac prints a day table of high and low tides, sun times and moon phase for a NOAA
// harmonic tide station: one from the embedded pack of NOAA's harmonic stations (-station, default
// 8469198 Stamford Harbor, CT), or one loaded from NOAA's payloads (-harcon and -datums). Times, the
// days, -date and -at are in the system time zone, or the one -tz names; when that is not the
// station's own zone, each day's header names it. Not for navigation.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"time"
	_ "time/tzdata"

	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/tide"
	"nimbleterminal.dev/ntalmanac/tide/noaa"
)

const defaultStation = "8469198" // Stamford Harbor, CT

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now, time.Local))
}

// run is the testable body of main. now supplies the default -date, and local is the system time
// zone, which -tz overrides.
func run(args []string, stdout, stderr io.Writer, now func() time.Time, local *time.Location) int {
	fs := flag.NewFlagSet("ntalmanac", flag.ContinueOnError)
	fs.SetOutput(stderr)
	stationID := fs.String("station", defaultStation, "NOAA harmonic tide station id, from the embedded pack (use -harcon and -datums for a station outside it)")
	tz := fs.String("tz", "", "IANA time zone for times, the days, -date and -at, such as America/New_York (default the system time zone)")
	date := fs.String("date", "", "first day, YYYY-MM-DD in the display time zone (default today)")
	atClock := fs.String("at", "", "clock time HH:MM in the display time zone on each printed day for a celestial sight table (Aries, planets, navigational stars)")
	days := fs.Int("days", 1, "number of days to print")
	datum := fs.String("datum", "", "NOAA datum for heights (default MLLW, or MSL at a station NOAA publishes no datums for)")
	harconFile := fs.String("harcon", "", "NOAA harcon.json?units=metric for a custom station (requires -datums)")
	datumsFile := fs.String("datums", "", "NOAA datums.json?units=metric for a custom station (requires -harcon)")
	lat := fs.Float64("lat", 0, "station latitude, degrees north, for sun and moon (custom stations; harcon payloads usually lack it)")
	lon := fs.Float64("lon", 0, "station longitude, degrees east, for sun and moon (custom stations)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["station"] && (set["harcon"] || set["datums"]) {
		fmt.Fprintln(stderr, "ntalmanac: -station names a pack station and -harcon with -datums a custom one; give one or the other")
		return 2
	}
	if set["lat"] != set["lon"] {
		fmt.Fprintln(stderr, "ntalmanac: -lat and -lon must be given together")
		return 2
	}
	if set["lat"] {
		if !(*lat >= -90 && *lat <= 90) || !(*lon >= -180 && *lon <= 180) {
			fmt.Fprintf(stderr, "ntalmanac: -lat %v, -lon %v out of range (latitude -90..90, longitude -180..180)\n", *lat, *lon)
			return 2
		}
		if *harconFile == "" {
			fmt.Fprintln(stderr, "ntalmanac: -lat and -lon apply only to a custom station (-harcon and -datums)")
			return 2
		}
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "ntalmanac: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if *days < 1 {
		fmt.Fprintf(stderr, "ntalmanac: -days must be at least 1, got %d\n", *days)
		return 2
	}
	loc := local
	var err error
	if *tz != "" {
		if loc, err = time.LoadLocation(*tz); err != nil {
			fmt.Fprintf(stderr, "ntalmanac: bad -tz %q: %v\n", *tz, err)
			return 2
		}
	}

	var st *tide.Station
	custom := *harconFile != "" || *datumsFile != ""
	if custom {
		if *harconFile == "" || *datumsFile == "" {
			fmt.Fprintln(stderr, "ntalmanac: -harcon and -datums must be given together")
			return 2
		}
		h, err := os.ReadFile(*harconFile)
		if err != nil {
			fmt.Fprintf(stderr, "ntalmanac: %v\n", err)
			return 1
		}
		d, err := os.ReadFile(*datumsFile)
		if err != nil {
			fmt.Fprintf(stderr, "ntalmanac: %v\n", err)
			return 1
		}
		if st, err = tide.ParseNOAA(h, d); err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return 1
		}
		if set["lat"] {
			st.Lat, st.Lon = *lat, *lon
		}
	} else if st, err = noaa.Station(*stationID); err != nil {
		if inPack(*stationID) { // listed, but its record would not decode
			fmt.Fprintf(stderr, "ntalmanac: %v\n", err)
		} else {
			fmt.Fprintf(stderr, "ntalmanac: station %q is not in the embedded NOAA pack (%v); for a station outside it, download its harcon.json and datums.json (units=metric) and pass -harcon and -datums\n", *stationID, err)
		}
		return 1
	}

	switch {
	case !set["datum"]:
		*datum = st.DefaultDatum() // MLLW, or MSL at an MSL-only station
	case *datum == "":
		*datum = tide.MLLW // the library's meaning of ""; name it in the header
	}
	// A position is a pack station's, one given with -lat and -lon (0, 0 included), or one the
	// payload carried.
	hasPos := !custom || set["lat"] || st.Lat != 0 || st.Lon != 0
	if _, err := st.DatumOffset(*datum); err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}

	// The first day is a calendar date, not an instant: where loc's clocks skip midnight, that
	// date's midnight is an instant on the day before.
	var first calDate
	if *date == "" {
		first = dateOf(now().In(loc))
	} else {
		t, err := time.Parse("2006-01-02", *date)
		if err != nil {
			fmt.Fprintf(stderr, "ntalmanac: bad -date %q, want YYYY-MM-DD\n", *date)
			return 2
		}
		first = dateOf(t)
	}

	// The library predicts for a limited span of years. Check the table's first and last instants
	// before writing any part of it.
	if _, err = st.Height(first.start(loc), *datum); err == nil {
		_, err = st.Height(first.add(*days).start(loc).Add(-time.Nanosecond), *datum)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}

	var sightHM time.Time
	hasSight := *atClock != ""
	if hasSight {
		if sightHM, err = time.Parse("15:04", *atClock); err != nil {
			fmt.Fprintf(stderr, "ntalmanac: bad -at %q, want HH:MM\n", *atClock)
			return 2
		}
		if !hasPos {
			fmt.Fprintln(stderr, "ntalmanac: -at needs the station's position; give -lat and -lon")
			return 2
		}
	}

	// Validate every requested sight before writing any part of a multi-day table.
	sightAt := func(i int) time.Time {
		day := first.add(i)
		return time.Date(day.year, day.month, day.day, sightHM.Hour(), sightHM.Minute(), 0, 0, loc)
	}
	if hasSight {
		for i := 0; i < *days; i++ {
			// time.Date moves a clock time that loc skips to another hour, or another day.
			if at, day := sightAt(i), first.add(i); dateOf(at) != day || at.Hour() != sightHM.Hour() || at.Minute() != sightHM.Minute() {
				fmt.Fprintf(stderr, "ntalmanac: -at %s does not exist on %s in %s\n", *atClock, day, zoneName(loc, day.start(loc)))
				return 2
			}
		}
		for i := 0; i < *days; i++ {
			if _, err := st.State(sightAt(i), *datum); err != nil {
				fmt.Fprintf(stderr, "%v\n", err)
				return 1
			}
		}
	}
	for i := 0; i < *days; i++ {
		day := first.add(i)
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		var at time.Time
		if hasSight {
			at = sightAt(i)
		}
		if err := printDay(stdout, st, day, loc, *datum, zoneLabel(st, !custom, day.start(loc)), hasPos, at); err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return 1
		}
	}
	return 0
}

// calDate is a calendar date, held as numbers so that no zone's clock can move it to another day.
type calDate struct {
	year  int
	month time.Month
	day   int
}

// dateOf returns t's date in t's location.
func dateOf(t time.Time) calDate {
	y, m, d := t.Date()
	return calDate{y, m, d}
}

// add returns the date n days after c.
func (c calDate) add(n int) calDate {
	return dateOf(time.Date(c.year, c.month, c.day+n, 12, 0, 0, 0, time.UTC))
}

// format formats c, as a time at noon UTC that day, with layout, such as "2006-01-02" or "Mon".
func (c calDate) format(layout string) string {
	return time.Date(c.year, c.month, c.day, 12, 0, 0, 0, time.UTC).Format(layout)
}

// String formats c as YYYY-MM-DD.
func (c calDate) String() string { return c.format("2006-01-02") }

// start returns the first instant of c in loc, as astro.LocalDay gives it: its midnight, the first
// of two where loc's clocks repeat midnight, or the end of the gap where they skip it. c ends
// where c.add(1) starts. It is the day astro's SunEvents and MoonEvents report on.
func (c calDate) start(loc *time.Location) time.Time {
	start, _ := astro.LocalDay(c.year, c.month, c.day, loc)
	return start.In(loc)
}

// inPack reports whether the embedded pack lists station id.
func inPack(id string) bool {
	infos := noaa.Pack().Stations()
	i := sort.Search(len(infos), func(i int) bool { return infos[i].ID >= id })
	return i < len(infos) && infos[i].ID == id
}

// zoneLabel returns the " · times <zone>" that ends day's header, or "" when day's zone keeps the
// station's clock in day's year: its standard offset, the smaller of its January 1 and July 1
// offsets, is the station's UTCOffset, and it changes offset (January 1's differs from July 1's)
// exactly when the station ObservesDST, as NOAA publishes that flag. Only a pack station's zone is
// known (known true); a custom station always gets the label. The zone is named as zoneName names
// it at day.
func zoneLabel(st *tide.Station, known bool, day time.Time) string {
	loc := day.Location()
	_, jan := time.Date(day.Year(), 1, 1, 12, 0, 0, 0, loc).Zone()
	_, jul := time.Date(day.Year(), 7, 1, 12, 0, 0, 0, loc).Zone()
	if known && time.Duration(min(jan, jul))*time.Second == st.UTCOffset && (jan != jul) == st.ObservesDST {
		return ""
	}
	return " · times " + zoneName(loc, day)
}

// zoneName is how the CLI names loc to the user at instant t: by its name, such as
// America/New_York, except for the system zone Go names "Local" (read from /etc/localtime with TZ
// unset), which it names by its abbreviation and UTC offset at t, such as "EST (UTC-05:00)".
func zoneName(loc *time.Location, t time.Time) string {
	if loc.String() != "Local" {
		return loc.String()
	}
	abbr, off := t.In(loc).Zone()
	sign := '+'
	if off < 0 {
		sign, off = '-', -off
	}
	return fmt.Sprintf("%s (UTC%c%02d:%02d)", abbr, sign, off/3600, off%3600/60)
}

// printDay writes the block for calendar day day in loc, from its first instant to the next day's.
// zone ends the header (see zoneLabel). Sun, moon and the sight at (when not zero) need the
// station's position, so they print only when hasPos.
func printDay(w io.Writer, st *tide.Station, day calDate, loc *time.Location, datum, zone string, hasPos bool, at time.Time) error {
	start, end := astro.LocalDay(day.year, day.month, day.day, loc)
	events, err := st.Extremes(start, end, datum)
	if err != nil {
		return err
	}

	name := st.Name
	if name == "" {
		name = "Custom station"
	}
	if st.ID != "" {
		name += " (" + st.ID + ")"
	}
	fmt.Fprintf(w, "%s · %s (%s) · heights m above %s%s\n", name, day, day.format("Mon"), datum, zone)
	for _, e := range events {
		fmt.Fprintf(w, "  %s  %-4s %5.2f\n", minute(e.Time, loc), e.Kind, e.Height)
	}

	if !hasPos {
		return nil // no position, no sky
	}
	sun := astro.SunEvents(start, loc, st.Lat, st.Lon)
	fmt.Fprintf(w, "  sunrise %s  sunset %s  civil %s–%s\n",
		clock(sun.Rise, sun.HasRise, loc), clock(sun.Set, sun.HasSet, loc),
		clock(sun.CivilDawn, !sun.CivilDawn.IsZero(), loc), clock(sun.CivilDusk, !sun.CivilDusk.IsZero(), loc))

	moon := astro.MoonEvents(start, loc, st.Lat, st.Lon)
	noon := time.Date(day.year, day.month, day.day, 12, 0, 0, 0, loc)
	ph := astro.MoonPhase(noon)
	fmt.Fprintf(w, "  moon: %s %.0f%%  rise %s  set %s\n", ph.Name, ph.Illumination*100,
		clock(moon.Rise, moon.HasRise, loc), clock(moon.Set, moon.HasSet, loc))

	if !at.IsZero() {
		return printSight(w, st, at, datum)
	}
	return nil
}

func printSight(w io.Writer, st *tide.Station, at time.Time, datum string) error {
	ts, err := st.State(at, datum)
	if err != nil {
		return err
	}
	trend := "falling"
	if ts.Rising {
		trend = "rising"
	}
	sunPos := astro.Sun(at, st.Lat, st.Lon)
	moonPos := astro.Moon(at, st.Lat, st.Lon)
	gast := astro.SiderealTime(at)
	lst := astro.LocalSiderealTime(at, st.Lon)
	fmt.Fprintf(w, "  sight %s · tide %+.2f m (%s) · Aries GHA %.2f° · LST %.2f°\n",
		at.Format("15:04 MST"), ts.Height, trend, gast, lst)
	fmt.Fprintf(w, "    Sun   alt %+5.1f°  az %5.1f°    Moon  alt %+5.1f°  az %5.1f°\n",
		sunPos.Altitude, sunPos.Azimuth, moonPos.Altitude, moonPos.Azimuth)

	for _, p := range astro.Planets(at, st.Lat, st.Lon) {
		if p.Altitude <= 0 {
			continue
		}
		fmt.Fprintf(w, "    %-7s alt %+5.1f°  az %5.1f°  V %+4.1f\n", p.Name, p.Altitude, p.Azimuth, p.Vmag)
	}

	type visStar struct {
		star astro.Star
		pos  astro.Position
	}
	frame := astro.NewStarFrame(at, st.Lat, st.Lon)
	var up []visStar
	for _, s := range astro.NavigationalStars() {
		pos := frame.Position(s)
		if pos.Altitude > 5 {
			up = append(up, visStar{s, pos})
		}
	}
	sort.Slice(up, func(i, j int) bool { return up[i].star.Vmag < up[j].star.Vmag })
	if len(up) > 8 {
		up = up[:8]
	}
	for _, v := range up {
		fmt.Fprintf(w, "    ★ %-15s alt %+5.1f°  az %5.1f°  V %+4.2f\n", v.star.Name, v.pos.Altitude, v.pos.Azimuth, v.star.Vmag)
	}
	return nil
}

// clock formats t as local HH:MM, or an em dash when the event does not occur.
func clock(t time.Time, ok bool, loc *time.Location) string {
	if !ok {
		return "—"
	}
	return minute(t, loc)
}

// minute formats t as local HH:MM, rounded to the nearest minute as NOAA and USNO round theirs.
// An event in the last 30 s of its day would round to 00:00 of the next day, so it prints as 24:00.
func minute(t time.Time, loc *time.Location) string {
	r := t.Round(time.Minute).In(loc)
	if r.After(t) && r.Day() != t.In(loc).Day() {
		return "24:00"
	}
	return r.Format("15:04")
}
