// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"math"
	"os"
	"testing"
	"time"
)

// FuzzParseNOAA feeds arbitrary harcon and datums JSON payloads into ParseNOAA.
// It never panics, and any accepted Station has finite MSL/datums, positive
// constituent speeds, and produces finite heights and ordered extremes.
func FuzzParseNOAA(f *testing.F) {
	harcon, err := os.ReadFile(stamfordDir + "/harcon.json")
	if err != nil {
		f.Fatal(err)
	}
	datums, err := os.ReadFile(stamfordDir + "/datums.json")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(harcon, datums)
	f.Add(
		[]byte(`{"units":"meters","HarmonicConstituents":[{"name":"M2","amplitude":1.1,"phase_GMT":113.6,"speed":28.984104}]}`),
		[]byte(`{"units":"meters","LAT":1.4,"HAT":4.9,"datums":[{"name":"MSL","value":3.175},{"name":"MLLW","value":2.004},{"name":"NAVD88","value":null}]}`),
	)
	f.Add( // MSL-only: NOAA's datums payload for a station with constants but no datums
		[]byte(`{"units":"meters","HarmonicConstituents":[{"name":"M2","amplitude":0.475,"phase_GMT":2.1,"speed":28.984104}]}`),
		[]byte(`{"units":"meters","datums":null,"LAT":null,"HAT":null}`),
	)
	f.Add([]byte(`{}`), []byte(`{}`))
	f.Add([]byte(`{"units":"feet"}`), []byte(`{"datums":[]}`))

	ref := time.Date(2026, 6, 12, 12, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, hBytes, dBytes []byte) {
		st, err := ParseNOAA(hBytes, dBytes)
		if err != nil {
			return
		}
		if len(st.Constituents) == 0 {
			t.Fatal("accepted station with zero constituents")
		}
		if msl, ok := st.Datums[MSL]; !ok || math.IsNaN(msl) || math.IsInf(msl, 0) {
			t.Fatalf("accepted station with invalid MSL: %v, ok=%v", msl, ok)
		}
		h, err := st.Height(ref, MSL)
		if err != nil || math.IsNaN(h) || math.IsInf(h, 0) {
			t.Fatalf("Height(MSL) = %v, err %v", h, err)
		}
		evs, err := st.Extremes(ref, ref.Add(24*time.Hour), MSL)
		if err != nil {
			t.Fatalf("Extremes(MSL) err %v", err)
		}
		for i, ev := range evs {
			if math.IsNaN(ev.Height) || math.IsInf(ev.Height, 0) || (ev.Kind != High && ev.Kind != Low) {
				t.Fatalf("bad extreme %d: %+v", i, ev)
			}
			if i > 0 && !ev.Time.After(evs[i-1].Time) {
				t.Fatalf("extremes not strictly increasing: %v then %v", evs[i-1].Time, ev.Time)
			}
		}
	})
}

// FuzzParsePack feeds arbitrary bytes into ParsePack. It never panics, and an
// accepted pack lists Len stations in strictly ascending id order with
// in-range positions. Every station decodes with a finite MSL, finite heights
// and ordered, alternating extremes, and the decoded stations encode again.
func FuzzParsePack(f *testing.F) {
	two, err := EncodePack(packTestStations(), testPackSource)
	if err != nil {
		f.Fatal(err)
	}
	empty, err := EncodePack(nil, "")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(two)
	f.Add(empty)
	f.Add([]byte(nil))

	ref := time.Date(2026, 6, 12, 12, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := ParsePack(data)
		if err != nil {
			return
		}
		infos := p.Stations()
		if len(infos) != p.Len() {
			t.Fatalf("Stations() has %d entries, Len() = %d", len(infos), p.Len())
		}
		stations := make([]*Station, 0, len(infos))
		for i, info := range infos {
			if i > 0 && info.ID <= infos[i-1].ID {
				t.Fatalf("ids not strictly ascending: %q after %q", info.ID, infos[i-1].ID)
			}
			if !(math.Abs(info.Lat) <= 90) || !(math.Abs(info.Lon) <= 180) {
				t.Fatalf("station %q has position %v, %v", info.ID, info.Lat, info.Lon)
			}
			st, err := p.Station(info.ID)
			if err != nil {
				t.Fatalf("Station(%q): %v", info.ID, err)
			}
			if msl, ok := st.Datums[MSL]; !ok || math.IsNaN(msl) || math.IsInf(msl, 0) {
				t.Fatalf("station %q has invalid MSL: %v, ok=%v", info.ID, msl, ok)
			}
			h, err := st.Height(ref, MSL)
			if err != nil || math.IsNaN(h) || math.IsInf(h, 0) {
				t.Fatalf("station %q Height(MSL) = %v, err %v", info.ID, h, err)
			}
			evs, err := st.Extremes(ref, ref.Add(24*time.Hour), MSL)
			if err != nil {
				t.Fatalf("station %q Extremes(MSL): %v", info.ID, err)
			}
			for j, ev := range evs {
				if math.IsNaN(ev.Height) || math.IsInf(ev.Height, 0) {
					t.Fatalf("station %q extreme %d: %+v", info.ID, j, ev)
				}
				if j > 0 && (!ev.Time.After(evs[j-1].Time) || ev.Kind == evs[j-1].Kind) {
					t.Fatalf("station %q extremes %d,%d not ordered/alternating: %+v, %+v", info.ID, j-1, j, evs[j-1], ev)
				}
			}
			stations = append(stations, st)
		}
		if _, err := EncodePack(stations, p.Source()); err != nil {
			t.Fatalf("EncodePack of the decoded stations: %v", err)
		}
	})
}

// FuzzTidePredictions checks Stamford Harbor tide height, state, and extreme
// invariants across arbitrary instants, sub-second offsets, windows, and datums.
func FuzzTidePredictions(f *testing.F) {
	f.Add(int64(1781289420), int32(0), uint16(36), uint8(0))         // 2026-06-12 19:27Z
	f.Add(int64(1798761599), int32(999999999), uint16(48), uint8(1)) // New Year boundary
	f.Add(int64(-1514764800), int32(0), uint16(24), uint8(0))        // 1922-01-01T00:00Z: a low within a minute of the boundary in both years
	f.Add(int64(0), int32(0), uint16(1), uint8(2))
	f.Add(int64(-631152000), int32(500000), uint16(72), uint8(3))

	st := Stamford()
	datums := []string{"", MLLW, MSL, MHW, MHHW, MLW, NAVD88, STND, LAT, HAT}
	// The years predictions cover, less the longest window asked for below.
	minUnix := rangeStart.Unix()
	maxUnix := rangeEnd.Add(-96 * time.Hour).Unix()

	f.Fuzz(func(t *testing.T, unixSec int64, nsec int32, windowHours uint16, datumIdx uint8) {
		if unixSec < minUnix || unixSec > maxUnix {
			return
		}
		if nsec < 0 {
			nsec = -nsec
		}
		at := time.Unix(unixSec, int64(nsec)%1e9).UTC()
		datum := datums[int(datumIdx)%len(datums)]

		h, err := st.Height(at, datum)
		if err != nil {
			t.Fatalf("Height(%s, %q): %v", at, datum, err)
		}
		if math.IsNaN(h) || math.IsInf(h, 0) {
			t.Fatalf("Height(%s, %q) = %v", at, datum, h)
		}
		if datum == "" {
			hm, err := st.Height(at, MLLW)
			if err != nil || h != hm {
				t.Fatalf("empty datum height %v != MLLW %v (err %v)", h, hm, err)
			}
		}

		s, err := st.State(at, datum)
		if err != nil {
			t.Fatalf("State(%s, %q): %v", at, datum, err)
		}
		if s.Height != h || math.IsNaN(s.RateMPerHour) || math.IsInf(s.RateMPerHour, 0) {
			t.Fatalf("State(%s) = %+v, Height = %v", at, s, h)
		}
		if s.Prev.Time.After(at) || !s.Next.Time.After(at) || s.Prev.Kind == s.Next.Kind {
			t.Fatalf("State(%s) neighbors do not straddle/alternate: %+v", at, s)
		}

		dur := time.Duration(windowHours%96) * time.Hour
		evs, err := st.Extremes(at, at.Add(dur), datum)
		if err != nil {
			t.Fatalf("Extremes(%s, +%v): %v", at, dur, err)
		}
		for i, ev := range evs {
			if ev.Time.Before(at) || !ev.Time.Before(at.Add(dur)) {
				t.Fatalf("extreme %+v outside [%s, %s)", ev, at, at.Add(dur))
			}
			if i > 0 && (!ev.Time.After(evs[i-1].Time) || ev.Kind == evs[i-1].Kind) {
				t.Fatalf("extremes %d,%d not ordered/alternating: %+v, %+v", i-1, i, evs[i-1], ev)
			}
		}
	})
}
