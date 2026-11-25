// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

const testPackSource = "test pack, built from the Stamford test data"

// packTestStations returns Stamford and a copy of it relabelled as Honolulu,
// without NAVD88.
func packTestStations() []*Station {
	stamford := Stamford()
	second := stamford.clone()
	second.ID, second.Name, second.Region = "1612340", "Honolulu", "HI"
	second.Lat, second.Lon = 21.3033, -157.8645
	second.UTCOffset, second.ObservesDST = -10*time.Hour, false
	delete(second.Datums, NAVD88)
	return []*Station{stamford, second}
}

// clone returns a deep copy of s.
func (s *Station) clone() *Station {
	c := *s
	c.Datums = make(map[string]float64, len(s.Datums))
	for k, v := range s.Datums {
		c.Datums[k] = v
	}
	c.Constituents = append([]Constituent(nil), s.Constituents...)
	return &c
}

func encodeTestPack(t *testing.T, stations []*Station) []byte {
	t.Helper()
	data, err := EncodePack(stations, testPackSource)
	if err != nil {
		t.Fatalf("EncodePack: %v", err)
	}
	return data
}

func parseTestPack(t *testing.T, data []byte) *Pack {
	t.Helper()
	p, err := ParsePack(data)
	if err != nil {
		t.Fatalf("ParsePack: %v", err)
	}
	return p
}

func stationInfo(s *Station) StationInfo {
	return StationInfo{
		ID: s.ID, Name: s.Name, Region: s.Region, Lat: s.Lat, Lon: s.Lon,
		UTCOffset: s.UTCOffset, ObservesDST: s.ObservesDST,
	}
}

func TestPackRoundTrip(t *testing.T) {
	in := packTestStations()
	p := parseTestPack(t, encodeTestPack(t, in))

	if p.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", p.Len())
	}
	if p.Source() != testPackSource {
		t.Errorf("Source() = %q, want %q", p.Source(), testPackSource)
	}
	wantInfos := []StationInfo{stationInfo(in[1]), stationInfo(in[0])} // sorted by id
	if got := p.Stations(); !reflect.DeepEqual(got, wantInfos) {
		t.Errorf("Stations() = %+v\nwant %+v", got, wantInfos)
	}

	for _, want := range in {
		got, err := p.Station(want.ID)
		if err != nil {
			t.Fatalf("Station(%s): %v", want.ID, err)
		}
		if got.Source != testPackSource {
			t.Errorf("%s: Source = %q, want the pack source", want.ID, got.Source)
		}
		w := want.clone()
		w.Source = got.Source
		for _, d := range []string{LAT, HAT} {
			g, ok := got.Datums[d]
			if !ok || math.Abs(g-w.Datums[d]) > 0.0005 {
				t.Errorf("%s: datum %s = %v (present %v), want %v within 0.0005", want.ID, d, g, ok, w.Datums[d])
			}
			delete(got.Datums, d)
			delete(w.Datums, d)
		}
		if !reflect.DeepEqual(got.Datums, w.Datums) {
			t.Errorf("%s: Datums = %v\nwant %v", want.ID, got.Datums, w.Datums)
		}
		if len(got.Constituents) != len(w.Constituents) {
			t.Errorf("%s: %d constituents, want %d", want.ID, len(got.Constituents), len(w.Constituents))
		}
		for i := range got.Constituents {
			if i < len(w.Constituents) && got.Constituents[i] != w.Constituents[i] {
				t.Errorf("%s: constituent %d = %+v, want %+v", want.ID, i, got.Constituents[i], w.Constituents[i])
			}
		}
		got.Datums, got.Constituents, w.Datums, w.Constituents = nil, nil, nil, nil
		if !reflect.DeepEqual(got, w) {
			t.Errorf("%s: Station = %+v\nwant %+v", want.ID, got, w)
		}
	}

	// Each call returns an independent copy.
	a, err := p.Station("8469198")
	if err != nil {
		t.Fatal(err)
	}
	a.Datums[MSL] = 99
	a.Constituents[0].Amplitude = 99
	b, err := p.Station("8469198")
	if err != nil {
		t.Fatal(err)
	}
	if b.Datums[MSL] != in[0].Datums[MSL] || b.Constituents[0] != in[0].Constituents[0] {
		t.Error("modifying one Station result changed the next")
	}
}

// TestPackMSLOnly checks that a station NOAA publishes no datums for, whose
// only level is MSL at 0, round-trips through a pack beside one with datums.
func TestPackMSLOnly(t *testing.T) {
	s := narragansett(t)
	if err := s.ApplyInfo(StationInfo{
		ID: "8454658", Name: "NARRAGANSETT PIER", Region: "RI", Lat: 41.4217, Lon: -71.455,
		UTCOffset: -5 * time.Hour, ObservesDST: true,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := parseTestPack(t, encodeTestPack(t, []*Station{Stamford(), s})).Station(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]float64{MSL: 0}; !reflect.DeepEqual(got.Datums, want) {
		t.Errorf("Datums = %v, want %v", got.Datums, want)
	}
	if got.DefaultDatum() != MSL {
		t.Errorf("DefaultDatum() = %q, want %q", got.DefaultDatum(), MSL)
	}
	want := s.clone()
	want.Source = testPackSource
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Station = %+v\nwant %+v", got, want)
	}
}

func TestPackDeterministic(t *testing.T) {
	in := packTestStations()
	forward := encodeTestPack(t, in)
	reverse := encodeTestPack(t, []*Station{in[1], in[0]})
	if !bytes.Equal(forward, reverse) {
		t.Error("encoding the stations in reverse order changed the bytes")
	}
}

// TestPackRounding covers the values EncodePack rounds or normalises rather
// than rejects: LAT and HAT to the millimeter, positions to 1e-7 degrees, and
// phases into [0, 360).
func TestPackRounding(t *testing.T) {
	s := Stamford()
	s.Datums[LAT] = 0.62600005 // float32 noise, as NOAA publishes it
	s.Datums[HAT] = 4.9490001
	s.Lat, s.Lon = 41.03830000001, -73.54669999999
	s.Constituents[0].Phase = 360
	s.Constituents[1].Phase = -0.1
	s.Constituents[2].Phase = 400.3
	got, err := parseTestPack(t, encodeTestPack(t, []*Station{s})).Station(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Datums[LAT] != 0.626 || got.Datums[HAT] != 4.949 {
		t.Errorf("LAT, HAT = %v, %v, want 0.626, 4.949", got.Datums[LAT], got.Datums[HAT])
	}
	if got.Lat != 41.0383 || got.Lon != -73.5467 {
		t.Errorf("Lat, Lon = %v, %v, want 41.0383, -73.5467", got.Lat, got.Lon)
	}
	for i, want := range []float64{0, 359.9, 40.3} {
		if p := got.Constituents[i].Phase; p != want {
			t.Errorf("constituent %d phase = %v, want %v", i, p, want)
		}
	}
}

func TestEncodePackRejects(t *testing.T) {
	m2 := func(s *Station) *Constituent {
		for i := range s.Constituents {
			if s.Constituents[i].Name == "M2" {
				return &s.Constituents[i]
			}
		}
		panic("no M2")
	}
	cases := []struct {
		name string
		edit func(s []*Station) []*Station
		want []string // substrings of the error
	}{
		{"duplicate id", func(s []*Station) []*Station { s[1].ID = s[0].ID; return s }, []string{"8469198"}},
		{"empty id", func(s []*Station) []*Station { s[0].ID = ""; return s }, []string{"no id"}},
		{"name over 255 bytes", func(s []*Station) []*Station { s[0].Name = strings.Repeat("x", 256); return s }, []string{"8469198", "name", "256"}},
		{"amplitude not whole millimeters", func(s []*Station) []*Station { m2(s[0]).Amplitude = 0.12345; return s }, []string{"8469198", `"M2"`, "0.12345"}},
		{"amplitude over 65.535 m", func(s []*Station) []*Station { m2(s[0]).Amplitude = 70; return s }, []string{"8469198", `"M2"`, "70"}},
		{"latitude 91", func(s []*Station) []*Station { s[0].Lat = 91; return s }, []string{"8469198", "91"}},
		{"conflicting M2 speeds", func(s []*Station) []*Station { m2(s[1]).Speed += 1e-6; return s }, []string{`"M2"`, "1612340", "8469198"}},
		{"NaN longitude", func(s []*Station) []*Station { s[0].Lon = math.NaN(); return s }, []string{"8469198", "NaN"}},
		{"UTC offset not whole minutes", func(s []*Station) []*Station { s[0].UTCOffset += 30 * time.Second; return s }, []string{"8469198", "-4h59m30s"}},
		{"UTC offset over 18 h", func(s []*Station) []*Station { s[0].UTCOffset = 19 * time.Hour; return s }, []string{"8469198", "19h"}},
		{"unknown datum", func(s []*Station) []*Station { s[0].Datums["GT"] = 2.367; return s }, []string{"8469198", `"GT"`}},
		{"no MSL", func(s []*Station) []*Station { delete(s[0].Datums, MSL); return s }, []string{"8469198", `"MSL"`}},
		{"datum not whole millimeters", func(s []*Station) []*Station { s[0].Datums[MHW] = 4.2635; return s }, []string{"8469198", `"MHW"`, "4.2635"}},
		{"phase not whole tenths", func(s []*Station) []*Station { m2(s[0]).Phase = 113.65; return s }, []string{"8469198", `"M2"`, "113.65"}},
		{"repeated constituent", func(s []*Station) []*Station {
			s[0].Constituents = append(s[0].Constituents, *m2(s[0]))
			return s
		}, []string{"8469198", `"M2"`}},
		{"constituent not in the nodal table", func(s []*Station) []*Station { m2(s[0]).Name = "M2X"; return s }, []string{"8469198", `"M2X"`}},
		{"nil station", func(s []*Station) []*Station { return append(s, nil) }, []string{"nil"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := EncodePack(tc.edit(packTestStations()), testPackSource)
			if err == nil {
				t.Fatal("EncodePack succeeded, want an error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}

	t.Run("zero stations", func(t *testing.T) {
		data, err := EncodePack(nil, testPackSource)
		if err != nil {
			t.Fatalf("EncodePack(nil): %v", err)
		}
		p := parseTestPack(t, data)
		if p.Len() != 0 || len(p.Stations()) != 0 || p.Source() != testPackSource {
			t.Errorf("empty pack: Len %d, Stations %v, Source %q", p.Len(), p.Stations(), p.Source())
		}
	})
}

func TestParsePackRejects(t *testing.T) {
	valid := encodeTestPack(t, packTestStations())
	edited := func(edit func(b []byte)) []byte {
		b := append([]byte(nil), valid...)
		edit(b)
		return b
	}

	for n := 0; n < len(valid); n++ {
		if _, err := ParsePack(valid[:n]); err == nil {
			t.Errorf("ParsePack accepted the %d-byte prefix of a %d-byte pack", n, len(valid))
		}
	}
	if _, err := ParsePack(append(append([]byte(nil), valid...), 0)); err == nil {
		t.Error("ParsePack accepted a trailing byte")
	}
	if _, err := ParsePack(edited(func(b []byte) { b[0] = 'X' })); err == nil {
		t.Error("ParsePack accepted bad magic")
	}
	v2 := edited(func(b []byte) { binary.LittleEndian.PutUint16(b[8:], 2) })
	if _, err := ParsePack(v2); err == nil || !strings.Contains(err.Error(), "version 2") {
		t.Errorf("version 2: err = %v, want one naming version 2", err)
	}

	huge := edited(func(b []byte) { binary.LittleEndian.PutUint32(b[12:], 4_000_000_000) })
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := ParsePack(huge)
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Error("ParsePack accepted a pack claiming 4 billion stations")
	}
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 1<<20 {
		t.Errorf("ParsePack allocated %d bytes for a pack claiming 4 billion stations", alloc)
	}
}

// TestParsePackRejectsBadRecord edits single fields of a small pack whose
// layout is known, so each check in ParsePack is exercised on its own.
func TestParsePackRejectsBadRecord(t *testing.T) {
	station := func(id string) *Station {
		return &Station{
			ID:           id,
			Datums:       map[string]float64{MSL: 1},
			Constituents: []Constituent{{Name: "M2", Amplitude: 1, Phase: 10, Speed: 28.984104}},
		}
	}
	valid, err := EncodePack([]*Station{station("1"), station("2")}, "")
	if err != nil {
		t.Fatal(err)
	}
	// header 18 bytes (empty source) | name "M2" at 19, speed at 21 | index at 29 | records.
	const nameAt, speedAt, indexAt = 19, 21, 29
	rec := int(binary.LittleEndian.Uint32(valid[indexAt:]))
	if rec != indexAt+8 || string(valid[nameAt:nameAt+2]) != "M2" {
		t.Fatalf("unexpected layout: first record at %d", rec)
	}
	// record: id len, id, name len, region len, lat, lon, utc, flags, mask, MSL, bitmap, amp, phase.
	const idAt, latAt, utcAt, flagsAt, maskAt, bitmapAt, phaseAt = 1, 4, 12, 14, 15, 21, 24
	second := int(binary.LittleEndian.Uint32(valid[indexAt+4:]))
	if second-rec != phaseAt+2 {
		t.Fatalf("unexpected layout: record is %d bytes", second-rec)
	}
	if _, err := ParsePack(valid); err != nil {
		t.Fatalf("ParsePack(valid): %v", err)
	}

	cases := []struct {
		name string
		edit func(b []byte)
		want string
	}{
		{"name not in the nodal table", func(b []byte) { copy(b[nameAt:], "Z9") }, `"Z9"`},
		{"zero speed", func(b []byte) { binary.LittleEndian.PutUint64(b[speedAt:], 0) }, "speed"},
		{"NaN speed", func(b []byte) { binary.LittleEndian.PutUint64(b[speedAt:], math.Float64bits(math.NaN())) }, "speed"},
		{"record offset", func(b []byte) { binary.LittleEndian.PutUint32(b[indexAt+4:], uint32(second+1)) }, "offset"},
		{"ids out of order", func(b []byte) { b[rec+idAt], b[second+idAt] = '2', '1' }, "order"},
		{"repeated id", func(b []byte) { b[second+idAt] = '1' }, "order"},
		{"empty id", func(b []byte) { b[rec] = 0 }, "no id"},
		{"latitude", func(b []byte) { binary.LittleEndian.PutUint32(b[rec+latAt:], 900_000_001) }, "position"},
		{"UTC offset", func(b []byte) { binary.LittleEndian.PutUint16(b[rec+utcAt:], 18*60+1) }, "UTC offset"},
		{"unknown flag", func(b []byte) { b[rec+flagsAt] = 2 }, "flags"},
		{"unknown datum bit", func(b []byte) { binary.LittleEndian.PutUint16(b[rec+maskAt:], 1<<5|1<<11) }, "datum"},
		{"no MSL", func(b []byte) { binary.LittleEndian.PutUint16(b[rec+maskAt:], 1<<0) }, "MSL"},
		{"bitmap padding", func(b []byte) { b[rec+bitmapAt] |= 0x80 }, "bitmap"},
		{"phase 360", func(b []byte) { binary.LittleEndian.PutUint16(b[rec+phaseAt:], 3600) }, "phase"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), valid...)
			tc.edit(b)
			_, err := ParsePack(b)
			if err == nil {
				t.Fatal("ParsePack succeeded, want an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func TestPackStationUnknown(t *testing.T) {
	p := parseTestPack(t, encodeTestPack(t, packTestStations()))
	_, err := p.Station("0000000")
	if err == nil || !strings.Contains(err.Error(), `"0000000"`) {
		t.Errorf("Station(0000000): err = %v, want one naming \"0000000\"", err)
	}
}

// nearestTestPack builds a pack of four stations, each a copy of Stamford at
// another position: A near New York, B in Honolulu, C in Fiji (west of the
// antimeridian) and D at Utqiagvik.
func nearestTestPack(t *testing.T) *Pack {
	t.Helper()
	var stations []*Station
	for _, p := range []struct {
		id, name string
		lat, lon float64
	}{
		{"0000001", "A", 41.0, -73.5},
		{"0000002", "B", 21.3, -157.9},
		{"0000003", "C", -18.13, 178.42},
		{"0000004", "D", 71.36, -156.5},
	} {
		s := Stamford()
		s.ID, s.Name, s.Lat, s.Lon = p.id, p.name, p.lat, p.lon
		stations = append(stations, s)
	}
	return parseTestPack(t, encodeTestPack(t, stations))
}

func TestPackNearest(t *testing.T) {
	p := nearestTestPack(t)
	cases := []struct {
		name     string
		lat, lon float64
		want     string  // station name
		km       float64 // expected distance
		tol      float64
	}{
		{"near A", 40.7, -74.0, "A", 53.68, 0.05},
		{"across the antimeridian", -17.5, -179.9, "C", 191.15, 0.05},
		{"north pole", 90, 0, "D", 2 * math.Pi * 6371.0088 / 360 * (90 - 71.36), 0.05},
		{"exact match", 41.0, -73.5, "A", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, km, err := p.Nearest(tc.lat, tc.lon)
			if err != nil {
				t.Fatalf("Nearest(%v, %v): %v", tc.lat, tc.lon, err)
			}
			if got.Name != tc.want {
				t.Errorf("Nearest(%v, %v) = station %s, want %s", tc.lat, tc.lon, got.Name, tc.want)
			}
			if math.IsNaN(km) || math.Abs(km-tc.km) > tc.tol {
				t.Errorf("Nearest(%v, %v) distance = %v km, want %v ± %v", tc.lat, tc.lon, km, tc.km, tc.tol)
			}
		})
	}

	// The result carries the station's metadata.
	got, _, err := p.Nearest(41.0, -73.5)
	if err != nil {
		t.Fatal(err)
	}
	want := stationInfo(Stamford())
	want.ID, want.Name = "0000001", "A"
	want.Lat, want.Lon = 41.0, -73.5
	if got != want {
		t.Errorf("Nearest info = %+v, want %+v", got, want)
	}
}

func TestPackNearestTie(t *testing.T) {
	// Two stations at one position: the lower id wins.
	var stations []*Station
	for _, id := range []string{"0000002", "0000001"} {
		s := Stamford()
		s.ID, s.Name = id, "S"+id
		stations = append(stations, s)
	}
	p := parseTestPack(t, encodeTestPack(t, stations))
	got, _, err := p.Nearest(41, -73)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "0000001" {
		t.Errorf("tie went to %s, want 0000001", got.ID)
	}
}

func TestPackNearestRejects(t *testing.T) {
	p := nearestTestPack(t)
	for _, tc := range []struct {
		name     string
		lat, lon float64
		want     string
	}{
		{"latitude 91", 91, 0, "91"},
		{"latitude -91", -91, 0, "-91"},
		{"longitude 181", 0, 181, "181"},
		{"longitude -181", 0, -181, "-181"},
		{"NaN latitude", math.NaN(), 0, "NaN"},
		{"NaN longitude", 0, math.NaN(), "NaN"},
		{"infinite latitude", math.Inf(1), 0, "+Inf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := p.Nearest(tc.lat, tc.lon)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Nearest(%v, %v): err = %v, want one naming %q", tc.lat, tc.lon, err, tc.want)
			}
		})
	}

	empty := parseTestPack(t, encodeTestPack(t, nil))
	if _, _, err := empty.Nearest(0, 0); err == nil {
		t.Error("Nearest on an empty pack succeeded, want an error")
	}
}
