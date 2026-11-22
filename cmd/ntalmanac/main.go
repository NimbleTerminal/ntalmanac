// Copyright (c) 2026 Neomantra Corp.

// Command ntalmanac prints a day table of high and low tides, sun times and moon phase for a NOAA
// station. Times are America/New_York. Not for navigation.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"
	_ "time/tzdata"

	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/tide"
)

const embeddedStation = "8469198"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now))
}

// run is the testable body of main. now supplies the default -date.
func run(args []string, stdout, stderr io.Writer, now func() time.Time) int {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		fmt.Fprintf(stderr, "ntalmanac: %v\n", err)
		return 1
	}

	fs := flag.NewFlagSet("ntalmanac", flag.ContinueOnError)
	fs.SetOutput(stderr)
	stationID := fs.String("station", embeddedStation, "NOAA station id (only "+embeddedStation+" Stamford Harbor is built in; use -harcon and -datums for others)")
	date := fs.String("date", "", "first day, YYYY-MM-DD in America/New_York (default today)")
	days := fs.Int("days", 1, "number of days to print")
	datum := fs.String("datum", "MLLW", "NOAA datum for heights")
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

	var st *tide.Station
	switch {
	case *harconFile != "" || *datumsFile != "":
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
	case *stationID == embeddedStation:
		st = tide.Stamford()
	default:
		fmt.Fprintf(stderr, "ntalmanac: station %s is not built in (only %s); download its harcon.json and datums.json (units=metric) and pass -harcon and -datums\n", *stationID, embeddedStation)
		return 1
	}

	if _, err := st.DatumOffset(*datum); err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}

	var first time.Time
	if *date == "" {
		y, m, d := now().In(loc).Date()
		first = time.Date(y, m, d, 0, 0, 0, 0, loc)
	} else if first, err = time.ParseInLocation("2006-01-02", *date, loc); err != nil {
		fmt.Fprintf(stderr, "ntalmanac: bad -date %q, want YYYY-MM-DD\n", *date)
		return 2
	}

	y, m, d := first.Date()
	for i := 0; i < *days; i++ {
		day := time.Date(y, m, d+i, 0, 0, 0, 0, loc)
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		if err := printDay(stdout, st, day, *datum); err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return 1
		}
	}
	return 0
}

// printDay writes the block for the local calendar day starting at midnight day.
func printDay(w io.Writer, st *tide.Station, day time.Time, datum string) error {
	loc := day.Location()
	next := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc)
	events, err := st.Extremes(day, next, datum)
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
	fmt.Fprintf(w, "%s · %s (%s) · heights m above %s\n", name, day.Format("2006-01-02"), day.Format("Mon"), datum)
	for _, e := range events {
		fmt.Fprintf(w, "  %s  %-4s %5.2f\n", minute(e.Time, loc), e.Kind, e.Height)
	}

	if st.Lat == 0 && st.Lon == 0 {
		return nil // no position, no sky
	}
	sun := astro.SunEvents(day, loc, st.Lat, st.Lon)
	fmt.Fprintf(w, "  sunrise %s  sunset %s  civil %s–%s\n",
		clock(sun.Rise, sun.HasRise, loc), clock(sun.Set, sun.HasSet, loc),
		clock(sun.CivilDawn, !sun.CivilDawn.IsZero(), loc), clock(sun.CivilDusk, !sun.CivilDusk.IsZero(), loc))

	moon := astro.MoonEvents(day, loc, st.Lat, st.Lon)
	noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, loc)
	ph := astro.MoonPhase(noon)
	fmt.Fprintf(w, "  moon: %s %.0f%%  rise %s  set %s\n", ph.Name, ph.Illumination*100,
		clock(moon.Rise, moon.HasRise, loc), clock(moon.Set, moon.HasSet, loc))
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
