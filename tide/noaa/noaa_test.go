// Copyright (c) 2026 Neomantra Corp.

package noaa

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"nimbleterminal.dev/ntalmanac/tide"
)

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// sourceMD returns the text of SOURCE.md.
func sourceMD(t *testing.T) string {
	t.Helper()
	md, err := os.ReadFile("SOURCE.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(md)
}

// sourceCount returns the number on SOURCE.md's counts line "- label: N".
func sourceCount(t *testing.T, md, label string) int {
	t.Helper()
	m := regexp.MustCompile(`(?m)^ *- ` + regexp.QuoteMeta(label) + `: (\d+)$`).FindStringSubmatch(md)
	if m == nil {
		t.Fatalf("SOURCE.md has no line %q", "- "+label+": N")
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestPackContents checks every embedded station: ids strictly ascending, each
// decodes with MSL, has MLLW exactly when it is the default datum, finite
// levels and heights, and high and low waters over 2026-06-12 UTC that
// alternate, about its default datum. The stations whose default is MSL are
// the MSL-only ones SOURCE.md counts. A station with no extreme that day (a
// near-constant tide) is logged; there must be fewer than 20.
func TestPackContents(t *testing.T) {
	p := Pack()
	if n := p.Len(); n < 1360 {
		t.Fatalf("Pack().Len() = %d, want at least 1360", n)
	}
	day := time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)
	var none []string
	mslOnly := 0
	infos := p.Stations()
	for i, info := range infos {
		if i > 0 && info.ID <= infos[i-1].ID {
			t.Errorf("station %d: id %q is not after %q", i, info.ID, infos[i-1].ID)
		}
		s, err := p.Station(info.ID)
		if err != nil {
			t.Errorf("Station(%q): %v", info.ID, err)
			continue
		}
		datum := s.DefaultDatum()
		if datum == tide.MSL {
			mslOnly++
		}
		if _, ok := s.Datums[tide.MSL]; !ok {
			t.Errorf("station %s %s has no MSL", s.ID, s.Name)
		}
		if _, ok := s.Datums[tide.MLLW]; ok != (datum == tide.MLLW) {
			t.Errorf("station %s %s: has MLLW %v, but DefaultDatum() = %q", s.ID, s.Name, ok, datum)
		}
		for name, v := range s.Datums {
			if !finite(v) {
				t.Errorf("station %s %s: datum %s = %v", s.ID, s.Name, name, v)
			}
		}
		for h := 0; h <= 24; h++ {
			at := day.Add(time.Duration(h) * time.Hour)
			if v, err := s.Height(at, datum); err != nil || !finite(v) {
				t.Errorf("station %s %s: Height(%s, %s) = %v, %v", s.ID, s.Name, at.Format(time.RFC3339), datum, v, err)
			}
		}
		evs, err := s.Extremes(day, day.Add(24*time.Hour), datum)
		if err != nil {
			t.Errorf("station %s %s: Extremes: %v", s.ID, s.Name, err)
			continue
		}
		if len(evs) == 0 {
			t.Logf("station %s %s (%s) has no high or low water on 2026-06-12 UTC", s.ID, s.Name, s.Region)
			none = append(none, s.ID)
		}
		for j, ev := range evs {
			if !finite(ev.Height) || (ev.Kind != tide.High && ev.Kind != tide.Low) {
				t.Errorf("station %s %s: extreme %d is %+v", s.ID, s.Name, j, ev)
			}
			if j > 0 && (!ev.Time.After(evs[j-1].Time) || ev.Kind == evs[j-1].Kind) {
				t.Errorf("station %s %s: extremes %d, %d are not ordered and alternating: %+v, %+v", s.ID, s.Name, j-1, j, evs[j-1], ev)
			}
		}
	}
	if len(none) >= 20 {
		t.Errorf("%d stations have no extreme on 2026-06-12 UTC, want fewer than 20: %v", len(none), none)
	}
	if want := sourceCount(t, sourceMD(t), "MSL-only (no published datums)"); mslOnly != want {
		t.Errorf("%d stations default to MSL, but SOURCE.md counts %d MSL-only", mslOnly, want)
	}
}

// TestAnchorageInPack checks that a station with NOAA's extended constituent
// set is packed whole.
func TestAnchorageInPack(t *testing.T) {
	s, err := Station("9455920")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Constituents) != 120 || s.Region != "AK" {
		t.Errorf("station 9455920 %s has %d constituents and state %q, want 120 and %q", s.Name, len(s.Constituents), s.Region, "AK")
	}
}

// stamfordFromJSON builds station 8469198 from the pinned NOAA JSON in
// ../testdata/stations/8469198, as cmd/ntstations builds it for the pack.
func stamfordFromJSON(t *testing.T) *tide.Station {
	t.Helper()
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile("../testdata/stations/8469198/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	s, err := tide.ParseNOAA(read("harcon.json"), read("datums.json"))
	if err != nil {
		t.Fatal(err)
	}
	infos, err := tide.ParseNOAAStations(read("station.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 {
		t.Fatalf("station.json lists %d stations, want 1", len(infos))
	}
	if err := s.ApplyInfo(infos[0]); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestStamfordMatchesJSON checks that the pack's Stamford is the station the
// pinned NOAA JSON gives: metadata, position to 1e-7°, every constituent and
// every datum exactly, but LAT and HAT, which the pack rounds to the
// millimeter.
func TestStamfordMatchesJSON(t *testing.T) {
	got, err := Station("8469198")
	if err != nil {
		t.Fatal(err)
	}
	want := stamfordFromJSON(t)
	if got.ID != want.ID || got.Name != want.Name || got.Region != want.Region {
		t.Errorf("id, name, state = %q, %q, %q; want %q, %q, %q", got.ID, got.Name, got.Region, want.ID, want.Name, want.Region)
	}
	if math.Abs(got.Lat-want.Lat) > 1e-7 || math.Abs(got.Lon-want.Lon) > 1e-7 {
		t.Errorf("position = %v, %v; want %v, %v within 1e-7°", got.Lat, got.Lon, want.Lat, want.Lon)
	}
	if got.UTCOffset != want.UTCOffset || got.ObservesDST != want.ObservesDST {
		t.Errorf("UTCOffset, ObservesDST = %v, %v; want %v, %v", got.UTCOffset, got.ObservesDST, want.UTCOffset, want.ObservesDST)
	}
	if len(got.Constituents) != len(want.Constituents) {
		t.Fatalf("%d constituents, want %d", len(got.Constituents), len(want.Constituents))
	}
	for i, c := range got.Constituents {
		if c != want.Constituents[i] {
			t.Errorf("constituent %d = %+v, want %+v", i, c, want.Constituents[i])
		}
	}
	if len(got.Datums) != len(want.Datums) {
		t.Errorf("datums %v, want %v", got.Datums, want.Datums)
	}
	for name, w := range want.Datums {
		g, ok := got.Datums[name]
		switch {
		case !ok:
			t.Errorf("datum %s missing, want %v", name, w)
		case name == tide.LAT || name == tide.HAT:
			if math.Abs(g-w) > 0.0005 {
				t.Errorf("datum %s = %v, want %v within 0.0005", name, g, w)
			}
		case g != w:
			t.Errorf("datum %s = %v, want %v", name, g, w)
		}
	}
}

func TestNearestKnownPlaces(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lat, lon float64
		regions  []string
		maxKm    float64
	}{
		{"New York Harbor", 40.7, -74.0, []string{"NY", "NJ"}, 30},
		{"Honolulu", 21.3, -157.86, []string{"HI"}, 20},
	} {
		info, km, err := Nearest(tc.lat, tc.lon)
		if err != nil {
			t.Errorf("%s: Nearest(%v, %v): %v", tc.name, tc.lat, tc.lon, err)
			continue
		}
		inRegion := false
		for _, r := range tc.regions {
			inRegion = inRegion || info.Region == r
		}
		if !inRegion || !(km <= tc.maxKm) {
			t.Errorf("%s: Nearest(%v, %v) = %s %s (%s) at %.2f km; want state %v within %v km",
				tc.name, tc.lat, tc.lon, info.ID, info.Name, info.Region, km, tc.regions, tc.maxKm)
		}
	}
}

// TestSourceRecord checks that SOURCE.md describes the embedded pack: its
// SHA-256 and its station count.
func TestSourceRecord(t *testing.T) {
	md := sourceMD(t)
	sum := sha256.Sum256(packData)
	if line := "- Pack SHA-256: `" + hex.EncodeToString(sum[:]) + "`\n"; !strings.Contains(md, line) {
		t.Errorf("SOURCE.md lacks the line %q", strings.TrimSuffix(line, "\n"))
	}
	if got, want := sourceCount(t, md, "Packed"), Pack().Len(); got != want {
		t.Errorf("SOURCE.md says %d packed, Pack().Len() = %d", got, want)
	}
}
