// Copyright (c) 2026 Neomantra Corp.

package noaa

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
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

// noaaHiLo is one row of a pinned NOAA datagetter high/low file in
// ../testdata/noaa (see SOURCE.md there). With time_zone=gmt, T is UTC.
type noaaHiLo struct {
	T    time.Time
	V    float64 // meters above MLLW
	Kind tide.EventKind
}

// loadNOAAHiLo parses ../testdata/noaa/name as package tide's tests parse
// their oracles.
func loadNOAAHiLo(t *testing.T, name string) []noaaHiLo {
	t.Helper()
	b, err := os.ReadFile("../testdata/noaa/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Predictions []struct {
			T    string `json:"t"`
			V    string `json:"v"`
			Type string `json:"type"`
		} `json:"predictions"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	out := make([]noaaHiLo, len(raw.Predictions))
	for i, p := range raw.Predictions {
		tm, err := time.ParseInLocation("2006-01-02 15:04", p.T, time.UTC)
		if err != nil {
			t.Fatalf("%s row %d: %v", name, i, err)
		}
		v, err := strconv.ParseFloat(p.V, 64)
		if err != nil {
			t.Fatalf("%s row %d: %v", name, i, err)
		}
		var kind tide.EventKind
		switch p.Type {
		case "H":
			kind = tide.High
		case "L":
			kind = tide.Low
		default:
			t.Fatalf("%s row %d: type %q, want H or L", name, i, p.Type)
		}
		out[i] = noaaHiLo{T: tm, V: v, Kind: kind}
	}
	return out
}

// TestPackStationsMatchNOAA compares every published June high/low for these
// reference stations, using MLLW except at MSL-only Eugene Island.
func TestPackStationsMatchNOAA(t *testing.T) {
	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, 0)
	for _, id := range []string{"9414290", "8729840", "1612340", "8764311"} {
		t.Run(id, func(t *testing.T) {
			name := "hilo-" + id + "-2026-06.json"
			want := loadNOAAHiLo(t, name)
			if len(want) < 50 {
				t.Fatalf("%s: %d rows, want at least 50 for the month", name, len(want))
			}
			for i, w := range want {
				if w.T.Before(from) || !w.T.Before(to) {
					t.Fatalf("%s row %d at %s is outside [%s, %s)", name, i, w.T.Format(time.RFC3339), from.Format(time.RFC3339), to.Format(time.RFC3339))
				}
			}
			s, err := Station(id)
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Extremes(from, to, s.DefaultDatum())
			if err != nil {
				t.Fatal(err)
			}
			label := id + " " + s.Name
			// On June 12 the MSL curve at Eugene Island dips and rises by
			// 0.17 mm. Both extremes round to the same millimeter in NOAA's
			// six-minute series. NOAA omits this pair from its high/low list.
			if id == "8764311" {
				start := from.AddDate(0, 0, 11).Add(13*time.Hour + 55*time.Minute)
				end := start.Add(45 * time.Minute)
				i := sort.Search(len(got), func(i int) bool { return !got[i].Time.Before(start) })
				j := sort.Search(len(got), func(i int) bool { return !got[i].Time.Before(end) })
				if j-i != 2 || got[i].Kind != tide.Low || got[i+1].Kind != tide.High ||
					math.Round(got[i].Height*1000) != 198 || math.Round(got[i+1].Height*1000) != 198 {
					t.Fatalf("expected the submillimeter low/high pair, got %v", got[i:j])
				}
				got = append(got[:i], got[j:]...)
			}
			if len(got) != len(want) {
				t.Errorf("%s: %d extremes, NOAA has %d", label, len(got), len(want))
				n := min(len(got), len(want))
				for i := 0; i < n; i++ {
					if got[i].Kind != want[i].Kind || got[i].Time.Sub(want[i].T).Abs() > 30*time.Minute {
						t.Logf("%s: first mismatch at index %d: got %s %s, NOAA %s %s", label, i,
							got[i].Kind, got[i].Time.Format(time.RFC3339), want[i].Kind, want[i].T.Format(time.RFC3339))
						return
					}
				}
				// The common prefix pairs up, so the difference is at the end.
				for _, g := range got[n:] {
					t.Logf("%s: unmatched trailing event: got %s %s", label, g.Kind, g.Time.Format(time.RFC3339))
				}
				for _, w := range want[n:] {
					t.Logf("%s: unmatched trailing event: NOAA %s %s", label, w.Kind, w.T.Format(time.RFC3339))
				}
				return
			}
			if id == "8764311" && (s.DefaultDatum() != tide.MSL || len(s.Datums) != 1) {
				t.Fatal("expected Eugene Island to be MSL-only")
			}
			var maxDt time.Duration
			var maxDh float64
			for i, w := range want {
				g := got[i]
				dt, dh := g.Time.Sub(w.T).Abs(), math.Abs(g.Height-w.V)
				maxDt, maxDh = max(maxDt, dt), max(maxDh, dh)
				if g.Kind != w.Kind || dt > 6*time.Minute || dh > 0.03 {
					t.Errorf("%s: event %d is %s %.3f m at %s, NOAA %s %.3f m at %s (Δt %v, Δh %.3f m; want the same kind, Δt ≤ 6m, Δh ≤ 0.03 m)",
						label, i, g.Kind, g.Height, g.Time.Format(time.RFC3339), w.Kind, w.V, w.T.Format(time.RFC3339), dt, dh)
				}
			}
			t.Logf("%s: %d extremes, max |Δt| %v, max |Δh| %.4f m", label, len(want), maxDt, maxDh)
		})
	}
}

var allYears = flag.Bool("all-years", false, "TestYearBoundaries: check every January 1 from 1990 through 2060, not a spread of them")

// boundaryYears are the years whose January 1 TestYearBoundaries checks: every one from 1990
// through 2060 with -all-years, and otherwise every tenth and the six from 2026.
func boundaryYears() []int {
	var years []int
	for y := 1990; y <= 2060; y++ {
		if *allYears || y%10 == 0 || y >= 2026 && y <= 2031 {
			years = append(years, y)
		}
	}
	return years
}

// boundaryCheck is what checkBoundary found about one station's events across one January 1.
type boundaryCheck struct {
	problems []string
	across   []string // adjacent extremes out of order in height, one in each year's curve
	atB      int      // events at exactly 00:00:00 UTC on January 1
	atBNear  int      // of those, ones with a neighbour within 2 hours
}

// checkBoundary checks s's extremes over 13 hours either side of b, 00:00 UTC on a January 1,
// about its default datum: they alternate in kind, no high is lower than an adjacent low or low
// higher than an adjacent high, splitting the range near b gives the same events, and State at b
// has a Prev and a Next of different kinds. A high and a low out of order that lie either side of
// b, one in each year's curve, are the exception Extremes documents: they are listed in across,
// not as problems.
func checkBoundary(s *tide.Station, b time.Time) boundaryCheck {
	var c boundaryCheck
	where := fmt.Sprintf("station %s %s, %s: ", s.ID, s.Name, b.Format("2006-01-02"))
	fail := func(format string, args ...any) { c.problems = append(c.problems, where+fmt.Sprintf(format, args...)) }
	datum := s.DefaultDatum()
	from, to := b.Add(-13*time.Hour), b.Add(13*time.Hour)
	evs, err := s.Extremes(from, to, datum)
	if err != nil {
		fail("Extremes: %v", err)
		return c
	}
	for i, e := range evs {
		if i > 0 {
			p := evs[i-1]
			if e.Kind == p.Kind {
				fail("%v then %v: not alternating", p, e)
			}
			if e.Kind == tide.High && e.Height < p.Height || e.Kind == tide.Low && e.Height > p.Height {
				msg := fmt.Sprintf("%v then %v: a high lower than the low beside it", p, e)
				if p.Time.Before(b) && e.Time.After(b) {
					c.across = append(c.across, where+msg)
				} else {
					fail("%s", msg)
				}
			}
		}
		if e.Time.Equal(b) {
			// The step's height is the side that makes it an extreme. Just before b is the
			// old year's curve, to within the rate times a nanosecond.
			hOld, errOld := s.Height(b.Add(-time.Nanosecond), datum)
			hNew, errNew := s.Height(b, datum)
			want, side := math.Max(hOld, hNew), "higher"
			if e.Kind == tide.Low {
				want, side = math.Min(hOld, hNew), "lower"
			}
			if errOld != nil || errNew != nil || math.Abs(e.Height-want) > 1e-9 {
				fail("%v at the boundary: height %v, want the %s of the old year's %v and the new year's %v (%v, %v)",
					e, e.Height, side, hOld, hNew, errOld, errNew)
			}
			c.atB++
			if i > 0 && b.Sub(evs[i-1].Time) < 2*time.Hour || i+1 < len(evs) && evs[i+1].Time.Sub(b) < 2*time.Hour {
				c.atBNear++
			}
		}
	}
	for _, cut := range []time.Duration{-10 * time.Minute, -time.Second, 0, time.Second, 10 * time.Minute} {
		lo, err := s.Extremes(from, b.Add(cut), datum)
		if err != nil {
			fail("Extremes: %v", err)
			return c
		}
		hi, err := s.Extremes(b.Add(cut), to, datum)
		if err != nil {
			fail("Extremes: %v", err)
			return c
		}
		if split := append(lo, hi...); !sameEvents(split, evs) {
			fail("split at %v gives %v, the whole range %v", cut, split, evs)
		}
	}
	st, err := s.State(b, datum)
	switch {
	case err != nil:
		fail("State: %v", err)
	case st.Prev.Kind == st.Next.Kind:
		fail("State: Prev %v and Next %v are the same kind", st.Prev, st.Next)
	}
	return c
}

func sameEvents(a, b []tide.Event) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Time.Equal(b[i].Time) || a[i].Height != b[i].Height || a[i].Kind != b[i].Kind {
			return false
		}
	}
	return true
}

// TestYearBoundaries checks every packed station across 00:00 UTC on January 1 of
// boundaryYears(), where each year's constants make the height curve step (see checkBoundary).
// It logs the pairs out of order in height either side of a boundary that Extremes allows, how
// many events fall exactly on a boundary, and how many of those have a neighbour within two hours.
// Under the race detector, unless -all-years is given, it checks every twentieth station only:
// enough to run the checks concurrently, in a time CI allows.
func TestYearBoundaries(t *testing.T) {
	infos := Pack().Stations()
	if raceDetector && !*allYears {
		var sample []tide.StationInfo
		for i := 0; i < len(infos); i += 20 {
			sample = append(sample, infos[i])
		}
		infos = sample
	}
	years := boundaryYears()
	jobs := make(chan string)
	var (
		mu               sync.Mutex
		problems, across []string
		atB, near        int
		wg               sync.WaitGroup
	)
	for range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				s, err := Station(id)
				if err != nil {
					mu.Lock()
					problems = append(problems, err.Error())
					mu.Unlock()
					continue
				}
				for _, y := range years {
					c := checkBoundary(s, time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC))
					mu.Lock()
					problems, across = append(problems, c.problems...), append(across, c.across...)
					atB, near = atB+c.atB, near+c.atBNear
					mu.Unlock()
				}
			}
		}()
	}
	for _, info := range infos {
		jobs <- info.ID
	}
	close(jobs)
	wg.Wait()

	sort.Strings(problems)
	for i, p := range problems {
		if i == 30 {
			t.Errorf("... and %d more", len(problems)-i)
			break
		}
		t.Error(p)
	}
	sort.Strings(across)
	for i, p := range across {
		if i == 5 {
			t.Logf("... and %d more", len(across)-i)
			break
		}
		t.Log(p)
	}
	t.Logf("%d stations × %d January 1s (%d–%d): %d problems; %d pairs out of order either side of a boundary; %d events at exactly 00:00:00, %d of them with a neighbour within 2 h",
		len(infos), len(years), years[0], years[len(years)-1], len(problems), len(across), atB, near)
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

func TestEugeneIslandMSLHeights(t *testing.T) {
	st, err := Station("8764311")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../testdata/noaa/6min-8764311-2026-06.json")
	if err != nil {
		t.Fatal(err)
	}
	var ref struct{ Predictions []struct{ T, V string } }
	if err := json.Unmarshal(data, &ref); err != nil {
		t.Fatal(err)
	}
	if len(ref.Predictions) != 30*240 {
		t.Fatalf("June has %d six-minute predictions", len(ref.Predictions))
	}
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	var squares, peak float64
	for i, row := range ref.Predictions {
		at := start.Add(time.Duration(i) * 6 * time.Minute)
		if row.T != at.Format("2006-01-02 15:04") {
			t.Fatalf("row %d time %s, want %v", i, row.T, at)
		}
		want, err := strconv.ParseFloat(row.V, 64)
		if err != nil {
			t.Fatal(err)
		}
		got, err := st.Height(at, tide.MSL)
		if err != nil {
			t.Fatal(err)
		}
		d := got - want
		squares += d * d
		peak = max(peak, math.Abs(d))
	}
	rms := math.Sqrt(squares / float64(len(ref.Predictions)))
	t.Logf("Eugene Island MSL heights: RMS %.6f m, max %.6f m", rms, peak)
	if rms > .03 || peak > .06 {
		t.Error("six-minute height accuracy outside target")
	}
}
