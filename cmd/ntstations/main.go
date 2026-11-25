// Copyright (c) 2026 Neomantra Corp.

// Command ntstations downloads every NOAA CO-OPS harmonic tide station and
// writes them as a tide pack with a SOURCE.md provenance record. In the same
// run it refreshes the Stamford test data, so the pack and the test data come
// from one retrieval. It is the only program in this module that uses the
// network; run it with `task stations:update`.
//
// NOAA's gateway refuses a client that sends too fast (HTTP 403), so requests
// start at least -interval apart (default 1s), retries included, with at most
// four in flight. A full run makes about 2,750 requests and takes roughly 45
// minutes at the default interval. With -cache, each response is also kept in
// that directory and read back on a later run instead of being fetched, so a
// run that was refused or interrupted resumes where it stopped. The pack and
// SOURCE.md do not depend on the cache or the interval.
//
// A station that NOAA's data leaves unusable is skipped and listed in
// SOURCE.md with the reason. So is one whose datums do not fit its tide: among
// the levels it has, MLLW <= MSL <= MHHW must hold, and each of MLLW, MLW,
// MHW, MHHW, LAT and HAT must lie within 1.5 × the sum of its amplitudes of
// MSL. A station whose constants NOAA publishes without datums is packed as
// MSL-only, with heights relative to mean sea level, and listed in SOURCE.md.
// A download that fails, after retries, writes no output file (the cache
// keeps what was fetched).
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nimbleterminal.dev/ntalmanac/tide"
)

// fixtureID is the station whose raw payloads -fixture refreshes.
const fixtureID = "8469198"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stderr, time.Now))
}

// config is what the flags set.
type config struct {
	base, out, source, fixture string
	opt                        options
}

// run is the testable body of main. now gives the retrieval time recorded in
// the pack and SOURCE.md, and the current time for Retry-After dates.
func run(ctx context.Context, args []string, stderr io.Writer, now func() time.Time) int {
	c := config{opt: options{Now: now}}
	fs := flag.NewFlagSet("ntstations", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.out, "out", "tide/noaa/stations.ntpack", "pack to write")
	fs.StringVar(&c.source, "source", "tide/noaa/SOURCE.md", "provenance record to write")
	fs.StringVar(&c.fixture, "fixture", "tide/testdata/stations/8469198",
		"directory to refresh with station "+fixtureID+"'s harcon.json, datums.json and station.json, as served (empty: none)")
	fs.StringVar(&c.base, "base", "https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi", "NOAA CO-OPS mdapi root URL")
	fs.DurationVar(&c.opt.Interval, "interval", time.Second,
		"least time between the starts of any two requests, retries included (NOAA refuses a client that sends too fast)")
	fs.StringVar(&c.opt.Cache, "cache", "",
		"directory to keep each response in, and to read it back from on a later run instead of fetching it (empty: none)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "ntstations: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if c.opt.Interval < 0 {
		fmt.Fprintf(stderr, "ntstations: -interval %v is negative\n", c.opt.Interval)
		return 2
	}
	if err := update(ctx, stderr, now().UTC(), c); err != nil {
		fmt.Fprintf(stderr, "ntstations: %v\n", err)
		return 1
	}
	return 0
}

// update downloads, builds and writes the pack, SOURCE.md and, unless
// c.fixture is empty, the fixture station's raw files.
func update(ctx context.Context, stderr io.Writer, retrieved time.Time, c config) error {
	var keep []string
	if c.fixture != "" {
		keep = []string{fixtureID}
	}
	r, err := build(ctx, &http.Client{Timeout: 2 * time.Minute}, c.base, keep, c.opt)
	if err != nil {
		return err
	}
	if len(r.Stations) == 0 {
		return fmt.Errorf("no station to pack: all %d listed were skipped", len(r.Skipped))
	}
	pack, err := tide.EncodePack(r.Stations, "NOAA CO-OPS mdapi, retrieved "+retrieved.UTC().Format("2006-01-02")+"; see tide/noaa/SOURCE.md")
	if err != nil {
		return err
	}
	sum := sha256.Sum256(pack)
	files := []file{
		{c.out, pack},
		{c.source, []byte(sourceMarkdown(r, c.base, retrieved, hex.EncodeToString(sum[:])))},
	}
	if c.fixture != "" {
		// The tide tests parse the fixture, so refresh it only with a station
		// that made it into the pack.
		if err := packed(r, fixtureID); err != nil {
			return fmt.Errorf("fixture %w", err)
		}
		for _, name := range []string{"harcon.json", "datums.json", "station.json"} {
			b, ok := r.Raw[fixtureID+"/"+name]
			if !ok {
				return fmt.Errorf("fixture station %s: %s was not downloaded", fixtureID, name)
			}
			files = append(files, file{filepath.Join(c.fixture, name), b})
		}
	}
	if err := writeAll(files); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "ntstations: %d listed, %d packed, %d skipped; %d responses, %d from the cache; wrote %s (%d bytes)\n",
		len(r.Stations)+len(r.Skipped), len(r.Stations), len(r.Skipped), r.Responses, r.FromCache, c.out, len(pack))
	return nil
}

// packed reports why station id is not among r.Stations: every reason it was
// skipped, or that it was not listed.
func packed(r *result, id string) error {
	for _, s := range r.Stations {
		if s.ID == id {
			return nil
		}
	}
	var why []string
	for _, s := range r.Skipped {
		if s.ID == id {
			why = append(why, s.Reason)
		}
	}
	if len(why) == 0 {
		return fmt.Errorf("station %s is not in the station list", id)
	}
	return fmt.Errorf("station %s was skipped: %s", id, strings.Join(why, "; "))
}

type file struct {
	path string
	data []byte
}

// writeAll writes each file to a temporary file beside it, and renames them
// into place only once all are written, so a failure before the renames
// leaves every file as it was.
func writeAll(files []file) error {
	var temps []string
	defer func() {
		for _, t := range temps {
			os.Remove(t) // already renamed, unless something failed
		}
	}()
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return err
		}
		t, err := writeTemp(f.path, f.data)
		if err != nil {
			return err
		}
		temps = append(temps, t)
	}
	for i, f := range files {
		if err := os.Rename(temps[i], f.path); err != nil {
			return err
		}
	}
	return nil
}

// writeFile replaces path with data through a temporary file, so path never
// holds part of data.
func writeFile(path string, data []byte) error {
	t, err := writeTemp(path, data)
	if err != nil {
		return err
	}
	if err := os.Rename(t, path); err != nil {
		os.Remove(t)
		return err
	}
	return nil
}

// writeTemp writes data to a new temporary file beside path, with mode 0644,
// and returns its name. On error it leaves no temporary file.
func writeTemp(path string, data []byte) (string, error) {
	t, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return "", err
	}
	_, err = t.Write(data)
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(t.Name(), 0o644)
	}
	if err != nil {
		os.Remove(t.Name())
		return "", err
	}
	return t.Name(), nil
}
