// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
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
	// NOAA-published Stamford relations: MHW 2.259 m and NAVD88 1.230 m above MLLW.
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
		{"datums not a list", goodHarcon, `{"datums":5}`},
		{"zero constituents", `{"HarmonicConstituents":[]}`, goodDatums},
		{"no constituents key", `{}`, goodDatums},
		{"missing MSL", goodHarcon, `{"datums":[{"name":"MLLW","value":2.004}]}`},
		{"levels but no MSL", goodHarcon, `{"datums":[{"name":"STND","value":0},{"name":"MHHW","value":2.1},{"name":"MHW","value":2}]}`},
		{"only a range", goodHarcon, `{"datums":[{"name":"GT","value":1.1}]}`},
		{"only a null level", goodHarcon, `{"datums":[{"name":"MLLW","value":null}]}`},
		{"LAT without a datums list", goodHarcon, `{"datums":[],"LAT":1.0}`},
		{"HAT with null datums", goodHarcon, `{"datums":null,"HAT":1.0}`},
		{"no datums, in feet", goodHarcon, `{"units":"feet","datums":null}`},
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

	// A payload without a "datums" key is not a datums payload at all.
	harcon, err := stationFS.ReadFile("stations/8469198/harcon.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, datums string }{
		{"empty object", `{}`},
		{"JSON null", `null`},
		{"a harcon payload", string(harcon)},
		{"an error body", `{"error":{"message":"x"}}`},
	} {
		s, err := ParseNOAA([]byte(goodHarcon), []byte(c.datums))
		if err == nil || !strings.Contains(err.Error(), "datums payload has no datums") {
			t.Errorf("%s as datums: got %+v, %v; want the error %q", c.name, s, err, "tide: datums payload has no datums")
		}
	}

	// A "datums" key that is null or an empty list, with no LAT or HAT, is an
	// MSL-only station, not an error.
	for _, datums := range []string{
		`{"units":"meters","datums":null,"LAT":null,"HAT":null}`,
		`{"datums":null}`,
		`{"datums":[]}`,
	} {
		s, err := ParseNOAA([]byte(goodHarcon), []byte(datums))
		if err != nil {
			t.Errorf("%s: %v, want an MSL-only station", datums, err)
			continue
		}
		if want := map[string]float64{MSL: 0}; !reflect.DeepEqual(s.Datums, want) {
			t.Errorf("%s: Datums = %v, want %v", datums, s.Datums, want)
		}
	}
}

// narragansett is NOAA station 8454658 (Narragansett Pier, RI) from the
// pinned payloads in testdata/stations/8454658. NOAA publishes its harmonic
// constituents but no datums.
func narragansett(t *testing.T) *Station {
	t.Helper()
	harcon, err := os.ReadFile("testdata/stations/8454658/harcon.json")
	if err != nil {
		t.Fatal(err)
	}
	datums, err := os.ReadFile("testdata/stations/8454658/datums.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseNOAA(harcon, datums)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestParseNOAANoDatums(t *testing.T) {
	s := narragansett(t)
	if s.ID != "8454658" || len(s.Constituents) != 37 {
		t.Errorf("station %q with %d constituents, want 8454658 with 37", s.ID, len(s.Constituents))
	}
	if want := map[string]float64{MSL: 0}; !reflect.DeepEqual(s.Datums, want) {
		t.Errorf("Datums = %v, want %v", s.Datums, want)
	}
	if got := s.DefaultDatum(); got != MSL {
		t.Errorf("DefaultDatum() = %q, want %q", got, MSL)
	}

	at := time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)
	if h, err := s.Height(at, MSL); err != nil || math.IsNaN(h) || math.IsInf(h, 0) {
		t.Errorf("Height(MSL) = %v, %v; want a finite height", h, err)
	}
	// The empty name still means MLLW, which this station does not have.
	for _, datum := range []string{"", MLLW} {
		h, err := s.Height(at, datum)
		if err == nil || !strings.Contains(err.Error(), `"MLLW"`) || !strings.Contains(err.Error(), "available: MSL") {
			t.Errorf("Height(%q) = %v, %v; want an error naming \"MLLW\" and listing MSL", datum, h, err)
		}
	}

	// About MSL, a semidiurnal tide (M2 0.475 m) has about four extremes a
	// day, alternating, with the highs above MSL and the lows below it.
	evs, err := s.Extremes(at, at.Add(24*time.Hour), MSL)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) < 3 {
		t.Fatalf("%d extremes in a day, want at least 3: %+v", len(evs), evs)
	}
	for i, ev := range evs {
		if i > 0 && (ev.Kind == evs[i-1].Kind || !ev.Time.After(evs[i-1].Time)) {
			t.Errorf("extremes %d, %d do not alternate: %+v, %+v", i-1, i, evs[i-1], ev)
		}
		if (ev.Kind == High) != (ev.Height > 0) {
			t.Errorf("extreme %d: %+v, want highs above MSL and lows below it", i, ev)
		}
	}
}

func TestDefaultDatum(t *testing.T) {
	if got := Stamford().DefaultDatum(); got != MLLW {
		t.Errorf("Stamford DefaultDatum() = %q, want %q", got, MLLW)
	}
	if got := (&Station{Datums: map[string]float64{MSL: 3, MHW: 4}}).DefaultDatum(); got != MSL {
		t.Errorf("without MLLW, DefaultDatum() = %q, want %q", got, MSL)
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
	other := strings.Replace(string(datums), "/stations/8469198/", "/stations/1234567/", 1)
	if _, err := ParseNOAA(harcon, []byte(other)); err == nil || !strings.Contains(err.Error(), "8469198") || !strings.Contains(err.Error(), "1234567") {
		t.Fatalf("mismatched station IDs: got %v, want an error naming both stations", err)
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

// NOAA's datums payload mixes levels with ranges (GT, MN, DHQ, DLQ) and
// intervals in hours (HWI, LWI). Only levels are datums.
func TestDatumsAreLevelsOnly(t *testing.T) {
	s := Stamford()
	for _, name := range []string{"GT", "MN", "DHQ", "DLQ", "HWI", "LWI"} {
		if _, ok := s.Datums[name]; ok {
			t.Errorf("Datums has %q, which is not a level", name)
		}
		if _, err := s.DatumOffset(name); err == nil {
			t.Errorf("DatumOffset(%q): want an error", name)
		}
		if h, err := s.Height(time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC), name); err == nil {
			t.Errorf("Height(%q) = %v: want an error", name, h)
		}
	}
	want := []string{"DTL", "HAT", "LAT", "MHHW", "MHW", "MLLW", "MLW", "MSL", "MTL", "NAVD88", "STND"}
	if got := s.datumNames(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("datums = %v, want %v", got, want)
	}
	// LAT and HAT are top-level keys of the payload.
	if s.Datums[LAT] != 1.446 || s.Datums[HAT] != 4.949 {
		t.Errorf("LAT, HAT = %v, %v; want 1.446, 4.949", s.Datums[LAT], s.Datums[HAT])
	}
	_, err := s.DatumOffset("LWI")
	if err == nil {
		t.Fatal("DatumOffset(LWI): want an error")
	}
	msg := err.Error()
	if i := strings.Index(msg, "available:"); i < 0 || strings.Contains(msg[i:], "GT") || strings.Contains(msg[i:], "HWI") || !strings.Contains(msg[i:], "NAVD88") {
		t.Errorf("error should list only levels: %q", msg)
	}
}

func TestDatumOffsetMissing(t *testing.T) {
	// A station without MSL cannot convert to any datum.
	noMSL := &Station{ID: "x", Datums: map[string]float64{"MLLW": 2, "MHW": 4}}
	_, err := noMSL.DatumOffset("MLLW")
	if err == nil || !strings.Contains(err.Error(), `"MSL"`) || !strings.Contains(err.Error(), "MHW, MLLW") {
		t.Errorf("no MSL: err = %v, want one naming \"MSL\" and listing MHW, MLLW", err)
	}
	// A station without NAVD88.
	noNAVD := &Station{ID: "y", Datums: map[string]float64{"MSL": 3, "MLLW": 2}}
	if off, err := noNAVD.DatumOffset("MLLW"); err != nil || off != -1 {
		t.Errorf("MLLW: %v, %v; want -1, nil", off, err)
	}
	_, err = noNAVD.DatumOffset("NAVD88")
	if err == nil || !strings.Contains(err.Error(), `"NAVD88"`) || !strings.Contains(err.Error(), "MLLW, MSL") {
		t.Errorf("no NAVD88: err = %v, want one naming \"NAVD88\" and listing MLLW, MSL", err)
	}
	if _, err := noNAVD.Height(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "NAVD88"); err == nil {
		t.Error("Height(NAVD88) on a station without it: want an error")
	}
}

func TestParseNOAABadValues(t *testing.T) {
	const m2 = `{"name":"M2","amplitude":1.1,"phase_GMT":113.6,"speed":28.984104}`
	const k1 = `{"name":"K1","amplitude":0.1,"phase_GMT":10,"speed":15.0410686}`
	const goodDatums = `{"datums":[{"name":"MSL","value":3.175},{"name":"MLLW","value":2.004}]}`
	harcon := func(cs ...string) []byte {
		return []byte(`{"HarmonicConstituents":[` + strings.Join(cs, ",") + `]}`)
	}
	cases := []struct {
		name           string
		harcon, datums []byte
		want           []string // substrings of the error
	}{
		{"missing amplitude", harcon(`{"name":"M2","phase_GMT":0,"speed":28.9}`), []byte(goodDatums), []string{"M2", "amplitude"}},
		{"null amplitude", harcon(`{"name":"M2","amplitude":null,"phase_GMT":0,"speed":28.9}`), []byte(goodDatums), []string{"M2", "amplitude"}},
		{"missing phase", harcon(`{"name":"M2","amplitude":1,"speed":28.9}`), []byte(goodDatums), []string{"M2", "phase_GMT"}},
		{"null phase", harcon(`{"name":"M2","amplitude":1,"phase_GMT":null,"speed":28.9}`), []byte(goodDatums), []string{"M2", "phase_GMT"}},
		// Predictions are computed about MSL, so a null MSL is fatal.
		{"null MSL", harcon(m2), []byte(`{"datums":[{"name":"MSL","value":null},{"name":"MLLW","value":2.004}]}`), []string{`"MSL"`, "null"}},
		{"missing MSL value", harcon(m2), []byte(`{"datums":[{"name":"MSL"},{"name":"MLLW","value":2.004}]}`), []string{`"MSL"`, "null"}},
		// A payload with any level but no MSL is not MSL-only.
		{"LAT without MSL", harcon(m2), []byte(`{"datums":[],"LAT":1.0}`), []string{`no "MSL" datum`}},
		{"levels without MSL", harcon(m2), []byte(`{"datums":[{"name":"STND","value":0},{"name":"MHW","value":2}]}`), []string{`no "MSL" datum`}},
		{"unknown constituents", harcon(m2, `{"name":"XX9","amplitude":0.1,"phase_GMT":0,"speed":30}`, `{"name":"m2","amplitude":0.1,"phase_GMT":0,"speed":28.98}`), []byte(goodDatums), []string{`"XX9"`, `"m2"`, "nodal table"}},
		{"duplicate constituent", harcon(m2, k1, m2), []byte(goodDatums), []string{`"M2"`, "duplicate"}},
		{"empty name", harcon(m2, `{"name":"","amplitude":0.1,"phase_GMT":0,"speed":30}`), []byte(goodDatums), []string{"no name"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, err := ParseNOAA(c.harcon, c.datums)
			if err == nil {
				t.Fatalf("expected error, got %+v", s)
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %s", err, w)
				}
			}
		})
	}
	if _, err := ParseNOAA(harcon(`{"name":"M2","amplitude":0,"phase_GMT":0,"speed":28.9}`), []byte(goodDatums)); err != nil {
		t.Fatalf("explicit zero amplitude and phase: %v", err)
	}
	// Any other null or missing level is skipped: the station loads, and asking
	// for that datum is an error naming it and listing the available levels.
	s, err := ParseNOAA(harcon(m2), []byte(`{"datums":[{"name":"MSL","value":3.175},{"name":"MLLW","value":2.004},{"name":"NAVD88","value":null},{"name":"MHW"}]}`))
	if err != nil {
		t.Fatalf("null NAVD88: %v", err)
	}
	if got := s.datumNames(); strings.Join(got, ",") != "MLLW,MSL" {
		t.Errorf("datums = %v, want MLLW, MSL", got)
	}
	for _, name := range []string{NAVD88, MHW} {
		_, err := s.DatumOffset(name)
		if err == nil || !strings.Contains(err.Error(), `"`+name+`"`) || !strings.Contains(err.Error(), "available: MLLW, MSL") {
			t.Errorf("DatumOffset(%s): err = %v, want one naming it and listing MLLW, MSL", name, err)
		}
	}

	// Null non-level entries (ranges, intervals) and a null top-level LAT/HAT are ignored.
	s, err = ParseNOAA(harcon(m2, k1), []byte(`{"LAT":null,"HAT":4.9,"datums":[{"name":"MSL","value":3},{"name":"GT","value":null}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Datums[LAT]; ok || s.Datums[HAT] != 4.9 || len(s.Datums) != 2 {
		t.Errorf("Datums = %v, want MSL and HAT only", s.Datums)
	}
}

func TestParseNOAAStations(t *testing.T) {
	data, err := stationFS.ReadFile("stations/8469198/station.json")
	if err != nil {
		t.Fatal(err)
	}
	infos, err := ParseNOAAStations(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 {
		t.Fatalf("len = %d, want 1", len(infos))
	}
	got := infos[0]
	want := StationInfo{
		ID: "8469198", Name: "Stamford Harbor", Region: "CT",
		Lat: 41.0383, Lon: -73.5467,
		UTCOffset: -5 * time.Hour, ObservesDST: true,
	}
	if got != want {
		t.Errorf("info = %+v, want %+v", got, want)
	}

	const st = `{"id":"1","name":"X","state":"Fiji","lat":-18,"lng":178,"timezonecorr":12,"observedst":false}`
	for _, c := range []struct {
		name, json string
		want       []string // substrings of the error
	}{
		{"empty object", `{}`, []string{"no stations"}},
		{"malformed", `{"stations":[`, nil},
		{"empty id", `{"stations":[{"id":""}]}`, []string{"id"}},
		{"latitude 91", `{"stations":[{"id":"1","lat":91,"lng":0,"timezonecorr":0}]}`, []string{"1", "latitude"}},
		{"longitude 181", `{"stations":[{"id":"1","lat":0,"lng":181,"timezonecorr":0}]}`, []string{"1", "longitude"}},
		{"missing position", `{"stations":[{"id":"1","timezonecorr":0}]}`, []string{"1", "lat"}},
		{"offset -13", `{"stations":[{"id":"1","lat":0,"lng":0,"timezonecorr":-13}]}`, []string{"1", "timezonecorr"}},
		{"offset 15", `{"stations":[{"id":"1","lat":0,"lng":0,"timezonecorr":15}]}`, []string{"1", "timezonecorr"}},
		{"missing offset", `{"stations":[{"id":"1","lat":0,"lng":0}]}`, []string{"1", "timezonecorr"}},
		{"fractional offset", `{"stations":[{"id":"1","lat":0,"lng":0,"timezonecorr":5.5}]}`, nil},
		{"one bad of two", `{"stations":[` + st + `,{"id":"2","lat":95,"lng":0,"timezonecorr":0}]}`, []string{"2", "latitude"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			infos, err := ParseNOAAStations([]byte(c.json))
			if err == nil {
				t.Fatalf("expected error, got %+v", infos)
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}

	// Bounds are inclusive; the state is kept as NOAA spells it, and may be empty.
	infos, err = ParseNOAAStations([]byte(`{"stations":[` + st + `,{"id":"2","name":"Y","lat":-90,"lng":-180,"timezonecorr":-12},{"id":"3","lat":90,"lng":180,"timezonecorr":14}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 3 || infos[0].Region != "Fiji" || infos[0].UTCOffset != 12*time.Hour || infos[0].ObservesDST ||
		infos[1].Region != "" || infos[1].UTCOffset != -12*time.Hour || infos[2].UTCOffset != 14*time.Hour {
		t.Errorf("infos = %+v", infos)
	}
}

func TestApplyInfo(t *testing.T) {
	info := StationInfo{
		ID: "8469198", Name: "Stamford Harbor", Region: "CT",
		Lat: 41.0383, Lon: -73.5467, UTCOffset: -5 * time.Hour, ObservesDST: true,
	}
	var s Station
	if err := s.ApplyInfo(info); err != nil {
		t.Fatal(err)
	}
	if s.ID != info.ID || s.Name != info.Name || s.Region != "CT" || s.Lat != info.Lat || s.Lon != info.Lon ||
		s.UTCOffset != -5*time.Hour || !s.ObservesDST {
		t.Errorf("station = %+v", s)
	}
	// The same id is fine.
	if err := s.ApplyInfo(info); err != nil {
		t.Errorf("same id: %v", err)
	}
	other := info
	other.ID = "1234567"
	before := s
	err := s.ApplyInfo(other)
	if err == nil || !strings.Contains(err.Error(), "8469198") || !strings.Contains(err.Error(), "1234567") {
		t.Fatalf("different id: err = %v, want one naming both ids", err)
	}
	if !reflect.DeepEqual(s, before) {
		t.Errorf("station changed on error: %+v", s)
	}
}

func TestStandardZone(t *testing.T) {
	s := &Station{UTCOffset: -5 * time.Hour, ObservesDST: true}
	z := s.StandardZone()
	if got := time.Date(2026, 7, 1, 12, 0, 0, 0, z).UTC(); !got.Equal(time.Date(2026, 7, 1, 17, 0, 0, 0, time.UTC)) {
		t.Errorf("noon in zone = %v UTC, want 17:00", got)
	}
	if z.String() != "UTC-05:00" {
		t.Errorf("zone name = %q, want UTC-05:00", z)
	}
	if got := (&Station{UTCOffset: 12 * time.Hour}).StandardZone().String(); got != "UTC+12:00" {
		t.Errorf("zone name = %q, want UTC+12:00", got)
	}
	if got := (&Station{}).StandardZone().String(); got != "UTC+00:00" {
		t.Errorf("zone name = %q, want UTC+00:00", got)
	}
}

func TestStamfordMetadata(t *testing.T) {
	s := Stamford()
	if s.Region != "CT" || s.UTCOffset != -5*time.Hour || !s.ObservesDST {
		t.Errorf("region %q offset %v observesDST %v, want CT -5h true", s.Region, s.UTCOffset, s.ObservesDST)
	}
}
