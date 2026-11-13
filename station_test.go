// Copyright (c) 2026 Neomantra Corp.

package nttide

import (
	"math"
	"strings"
	"testing"
)

func TestStamfordConstituents(t *testing.T) {
	s := Stamford()
	if s.ID != "8469198" {
		t.Errorf("ID = %q, want 8469198", s.ID)
	}
	if s.Name != "Stamford Harbor" {
		t.Errorf("Name = %q", s.Name)
	}
	if math.Abs(s.Lat-41.0383) > 1e-4 || math.Abs(s.Lon+73.5467) > 1e-4 {
		t.Errorf("Lat/Lon = %v, %v", s.Lat, s.Lon)
	}
	if s.Source == "" {
		t.Error("Source is empty")
	}
	if got := len(s.Constituents); got != 37 {
		t.Fatalf("len(Constituents) = %d, want 37", got)
	}
	var m2 *Constituent
	for i := range s.Constituents {
		if s.Constituents[i].Name == "M2" {
			m2 = &s.Constituents[i]
		}
	}
	if m2 == nil {
		t.Fatal("no M2 constituent")
	}
	if math.Abs(m2.Amplitude-1.116) > 0.001 {
		t.Errorf("M2 amplitude = %v, want 1.116±0.001", m2.Amplitude)
	}
	if math.Abs(m2.Speed-28.9841042) > 1e-6 {
		t.Errorf("M2 speed = %v, want 28.9841042±1e-6", m2.Speed)
	}
	if math.Abs(m2.Phase-113.6) > 1e-9 {
		t.Errorf("M2 phase = %v, want 113.6 (phase_GMT)", m2.Phase)
	}
}

func TestStamfordDatums(t *testing.T) {
	s := Stamford()
	d := s.Datums
	// Matches newlock.city data/city.yaml: mhw_above_mllw_m 2.259, navd88_to_mllw_m 1.230.
	if got := d["MHW"] - d["MLLW"]; math.Abs(got-2.259) > 0.01 {
		t.Errorf("MHW-MLLW = %v, want 2.259±0.01", got)
	}
	if got := d["NAVD88"] - d["MLLW"]; math.Abs(got-1.230) > 0.01 {
		t.Errorf("NAVD88-MLLW = %v, want 1.230±0.01", got)
	}
	off, err := s.DatumOffset("MLLW")
	if err != nil {
		t.Fatal(err)
	}
	if want := d["MLLW"] - d["MSL"]; math.Abs(off-want) > 1e-12 {
		t.Errorf("DatumOffset(MLLW) = %v, want %v", off, want)
	}
	if off >= 0 {
		t.Errorf("MLLW should be below MSL, offset %v", off)
	}
	if off, err := s.DatumOffset("MSL"); err != nil || off != 0 {
		t.Errorf("DatumOffset(MSL) = %v, %v; want 0, nil", off, err)
	}
}

func TestDatumOffsetUnknown(t *testing.T) {
	_, err := Stamford().DatumOffset("NAVD")
	if err == nil {
		t.Fatal("expected error for unknown datum")
	}
	msg := err.Error()
	if !strings.Contains(msg, `"NAVD"`) || !strings.Contains(msg, "MLLW") {
		t.Errorf("error %q should name \"NAVD\" and list available datums including MLLW", msg)
	}
	if i, j := strings.Index(msg, "MHHW"), strings.Index(msg, "MLLW"); i < 0 || j < 0 || i > j {
		t.Errorf("available datums not sorted in %q", msg)
	}
}

func TestParseNOAAErrors(t *testing.T) {
	const goodHarcon = `{"HarmonicConstituents":[{"name":"M2","amplitude":1.1,"phase_GMT":113.6,"speed":28.984104}]}`
	const goodDatums = `{"datums":[{"name":"MSL","value":3.175},{"name":"MLLW","value":2.004}]}`
	if _, err := ParseNOAA([]byte(goodHarcon), []byte(goodDatums)); err != nil {
		t.Fatalf("good input failed: %v", err)
	}
	const metersHarcon = `{"units":"meters","HarmonicConstituents":[{"name":"M2","amplitude":1.1,"phase_GMT":113.6,"speed":28.984104}]}`
	const metersDatums = `{"units":"meters","datums":[{"name":"MSL","value":3.175}]}`
	if _, err := ParseNOAA([]byte(metersHarcon), []byte(metersDatums)); err != nil {
		t.Fatalf(`"units":"meters" input failed: %v`, err)
	}
	cases := []struct {
		name           string
		harcon, datums string
	}{
		{"empty harcon", ``, goodDatums},
		{"empty datums", goodHarcon, ``},
		{"malformed harcon", `{"HarmonicConstituents":`, goodDatums},
		{"malformed datums", goodHarcon, `{"datums":[`},
		{"zero constituents", `{"HarmonicConstituents":[]}`, goodDatums},
		{"no constituents key", `{}`, goodDatums},
		{"missing MSL", goodHarcon, `{"datums":[{"name":"MLLW","value":2.004}]}`},
		{"no datums", goodHarcon, `{"datums":[]}`},
		{"unnamed constituent", `{"HarmonicConstituents":[{"amplitude":1,"phase_GMT":0,"speed":28.9}]}`, goodDatums},
		{"nonpositive speed", `{"HarmonicConstituents":[{"name":"M2","amplitude":1,"phase_GMT":0,"speed":0}]}`, goodDatums},
		{"harcon in feet", `{"units":"feet","HarmonicConstituents":[{"name":"M2","amplitude":3.6,"phase_GMT":113.6,"speed":28.984104}]}`, goodDatums},
		{"datums in feet", goodHarcon, `{"units":"feet","datums":[{"name":"MSL","value":10.4}]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if s, err := ParseNOAA([]byte(c.harcon), []byte(c.datums)); err == nil {
				t.Errorf("expected error, got %+v", s)
			}
		})
	}
}

func TestStamfordIsCopy(t *testing.T) {
	a := Stamford()
	a.Name = "mutated"
	a.Lat = 0
	a.Constituents[0].Amplitude = 99
	a.Constituents = a.Constituents[:1]
	a.Datums["MLLW"] = 99
	delete(a.Datums, "MSL")

	b := Stamford()
	if b.Name != "Stamford Harbor" || b.Lat == 0 {
		t.Errorf("scalar fields leaked: %q %v", b.Name, b.Lat)
	}
	if len(b.Constituents) != 37 || b.Constituents[0].Amplitude == 99 {
		t.Error("Constituents leaked")
	}
	if b.Datums["MLLW"] == 99 {
		t.Error("Datums leaked")
	}
	if _, ok := b.Datums["MSL"]; !ok {
		t.Error("Datums deletion leaked")
	}
}

func TestParseNOAAFields(t *testing.T) {
	harcon, err := stationFS.ReadFile("stations/8469198/harcon.json")
	if err != nil {
		t.Fatal(err)
	}
	datums, err := stationFS.ReadFile("stations/8469198/datums.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseNOAA(harcon, datums)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "8469198" {
		t.Errorf("ID = %q, want 8469198 from the self URL", s.ID)
	}
	// The datums payload has a "LAT" (lowest astronomical tide) key; it is not a latitude.
	if s.Lat != 0 || s.Lon != 0 {
		t.Errorf("Lat/Lon = %v, %v; payloads carry no position", s.Lat, s.Lon)
	}
	if s.Datums["MSL"] != 3.175 || s.Datums["NAVD88"] != 3.234 {
		t.Errorf("datums not stored as given: %v", s.Datums)
	}
	if s.Constituents[0].Name != "M2" || s.Constituents[36].Name != "MS4" {
		t.Errorf("constituent order/names changed: %q ... %q", s.Constituents[0].Name, s.Constituents[36].Name)
	}
}
