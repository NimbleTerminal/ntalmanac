// Copyright (c) 2026 Neomantra Corp.

// Package tide predicts tides offline from a NOAA station's published
// harmonic constituents. It depends only on the Go standard library.
//
// Heights are meters. Constituent phases are degrees (Greenwich epoch, NOAA
// phase_GMT) and speeds are degrees per hour. Times are UTC.
//
// Package tide embeds no stations. Package nimbleterminal.dev/ntalmanac/tide/noaa
// embeds NOAA's harmonic stations as a Pack, which replaces the Stamford
// Harbor station and the Stamford function this package used to have:
// noaa.Station("8469198") is that station. A station outside the pack is
// built with ParseNOAA from NOAA's harcon and datums payloads, with the name,
// position and time zone added by ParseNOAAStations and Station.ApplyInfo, and
// a set of stations is written and read with EncodePack and ParsePack.
package tide

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// NOAA datum (level) names, as the datums payload spells them. These are the
// only names ParseNOAA keeps in Station.Datums; NOAA's ranges (GT, MN, DHQ,
// DLQ) and intervals (HWI, LWI) are not levels and are dropped.
const (
	STND   = "STND"   // station datum, the zero of the other values
	MHHW   = "MHHW"   // mean higher high water
	MHW    = "MHW"    // mean high water
	DTL    = "DTL"    // mean diurnal tide level
	MTL    = "MTL"    // mean tide level
	MSL    = "MSL"    // mean sea level
	MLW    = "MLW"    // mean low water
	MLLW   = "MLLW"   // mean lower low water, the default datum (also chosen by "")
	NAVD88 = "NAVD88" // North American Vertical Datum of 1988
	LAT    = "LAT"    // lowest astronomical tide (not a latitude)
	HAT    = "HAT"    // highest astronomical tide
)

// Constituent is one harmonic constituent of a station, using NOAA's name.
type Constituent struct {
	Name      string  // NOAA spelling: "M2", "K1", "2MK3", "LAM2", ...
	Amplitude float64 // meters
	Phase     float64 // degrees, Greenwich epoch (NOAA phase_GMT)
	Speed     float64 // degrees per hour
}

// Station is a NOAA harmonic tide station. Its methods only read it, so a
// Station is safe for concurrent use as long as nothing mutates it.
type Station struct {
	ID       string  // NOAA station id, e.g. "8469198"
	Name     string  // station name, e.g. "Stamford Harbor"
	Lat, Lon float64 // degrees north, degrees east
	// Datums holds levels in meters above station datum (STND), by NOAA name
	// (see MLLW etc.). An MSL-only station, one whose constants NOAA
	// publishes but not its datums, has only MSL, at 0: its heights are
	// relative to mean sea level and its station datum is unknown. It has no
	// MLLW, so ask for heights about DefaultDatum() rather than "".
	Datums       map[string]float64
	Constituents []Constituent
	Source       string // where the data came from

	Region      string        // NOAA's "state" value as spelled: "CT", "Fiji", or "" (named Region because Station already has a State method)
	UTCOffset   time.Duration // NOAA timezonecorr: fixed standard-time offset from UTC; no daylight saving
	ObservesDST bool          // NOAA observedst: the place observes daylight saving
}

// StationInfo is the NOAA station-list metadata for one station: what
// ParseNOAAStations reads and Station.ApplyInfo copies onto a Station.
type StationInfo struct {
	ID, Name, Region string
	Lat, Lon         float64
	UTCOffset        time.Duration
	ObservesDST      bool
}

type noaaStationList struct {
	Stations []struct {
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		State        string   `json:"state"`
		Lat          *float64 `json:"lat"`
		Lng          *float64 `json:"lng"`
		TimezoneCorr *int     `json:"timezonecorr"`
		ObserveDST   bool     `json:"observedst"`
	} `json:"stations"`
}

// ParseNOAAStations parses a NOAA mdapi stations payload, either stations.json
// or stations/{id}.json. Every station needs a non-empty id, a latitude within
// ±90, a longitude within ±180, and an integer timezonecorr from -12 to 14
// hours; a missing or null value is an error rather than 0. The state and
// observedst values are optional ("" and false when absent). An empty list is
// an error.
func ParseNOAAStations(data []byte) ([]StationInfo, error) {
	var l noaaStationList
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("tide: parse stations: %w", err)
	}
	if len(l.Stations) == 0 {
		return nil, errors.New("tide: stations payload has no stations")
	}
	infos := make([]StationInfo, 0, len(l.Stations))
	for i, s := range l.Stations {
		if s.ID == "" {
			return nil, fmt.Errorf("tide: station %d has no id", i)
		}
		if s.Lat == nil || s.Lng == nil {
			return nil, fmt.Errorf("tide: station %s has a null or missing lat or lng", s.ID)
		}
		if !(math.Abs(*s.Lat) <= 90) {
			return nil, fmt.Errorf("tide: station %s has out-of-range latitude %v", s.ID, *s.Lat)
		}
		if !(math.Abs(*s.Lng) <= 180) {
			return nil, fmt.Errorf("tide: station %s has out-of-range longitude %v", s.ID, *s.Lng)
		}
		if s.TimezoneCorr == nil {
			return nil, fmt.Errorf("tide: station %s has a null or missing timezonecorr", s.ID)
		}
		if *s.TimezoneCorr < -12 || *s.TimezoneCorr > 14 {
			return nil, fmt.Errorf("tide: station %s has out-of-range timezonecorr %d (want -12 to 14)", s.ID, *s.TimezoneCorr)
		}
		infos = append(infos, StationInfo{
			ID: s.ID, Name: s.Name, Region: s.State,
			Lat: *s.Lat, Lon: *s.Lng,
			UTCOffset:   time.Duration(*s.TimezoneCorr) * time.Hour,
			ObservesDST: s.ObserveDST,
		})
	}
	return infos, nil
}

// ApplyInfo copies info onto s. If s.ID is set and differs from info.ID it is
// an error naming both, and s is left unchanged.
func (s *Station) ApplyInfo(info StationInfo) error {
	if s.ID != "" && s.ID != info.ID {
		return fmt.Errorf("tide: station %q cannot take the metadata of station %q", s.ID, info.ID)
	}
	s.ID, s.Name, s.Region = info.ID, info.Name, info.Region
	s.Lat, s.Lon = info.Lat, info.Lon
	s.UTCOffset, s.ObservesDST = info.UTCOffset, info.ObservesDST
	return nil
}

// StandardZone returns a fixed zone at UTCOffset, named like "UTC-05:00". It
// has no daylight saving, whatever ObservesDST says.
func (s *Station) StandardZone() *time.Location {
	sign, d := '+', s.UTCOffset
	if d < 0 {
		sign, d = '-', -d
	}
	name := fmt.Sprintf("UTC%c%02d:%02d", sign, int(d/time.Hour), int(d%time.Hour/time.Minute))
	return time.FixedZone(name, int(s.UTCOffset/time.Second))
}

type noaaHarcon struct {
	Self      string   `json:"self"`
	Units     string   `json:"units"`
	Name      string   `json:"name"`
	Lat       *float64 `json:"lat"`
	Lon       *float64 `json:"lng"`
	Harmonics []struct {
		Name      string   `json:"name"`
		Amplitude *float64 `json:"amplitude"`
		PhaseGMT  *float64 `json:"phase_GMT"`
		Speed     float64  `json:"speed"`
	} `json:"HarmonicConstituents"`
}

// The datums payload carries no station name or position. Its "LAT" key is
// the lowest astronomical tide, not a latitude, so never match it to Lat.
type noaaDatums struct {
	Self  string   `json:"self"`
	Units string   `json:"units"`
	LAT   *float64 `json:"LAT"`
	HAT   *float64 `json:"HAT"`
	// Datums is the "datums" value as sent, decoded into a noaaDatumList
	// later: nil when the key is absent, the bytes null when it is null.
	Datums json.RawMessage `json:"datums"`
}

type noaaDatumList []struct {
	Name  string   `json:"name"`
	Value *float64 `json:"value"` // nil for JSON null or a missing value
}

// listedLevels are the datums-list entries that are levels; the rest of the
// list (ranges and intervals) is dropped.
var listedLevels = map[string]bool{
	STND: true, MHHW: true, MHW: true, DTL: true, MTL: true,
	MSL: true, MLW: true, MLLW: true, NAVD88: true,
}

var stationIDRe = regexp.MustCompile(`/stations/([^/.]+)[/.]`)

// ParseNOAA builds a Station from the NOAA mdapi payloads
// stations/{id}/harcon.json?units=metric and
// stations/{id}/datums.json?units=metric.
//
// The ID is taken from the harcon "self" URL. If both payloads identify a
// station, the IDs must match. Amplitude and phase_GMT must be non-null.
// Name, Lat and Lon are filled only
// if the harcon payload carries them (the real ones currently do not;
// ParseNOAAStations and ApplyInfo add them from the station metadata).
// Constituent names are kept exactly as NOAA spells them; a name that is
// empty, repeated, or not one this package can predict is an error.
//
// Datums keeps only levels: STND, MHHW, MHW, DTL, MTL, MSL, MLW, MLLW and
// NAVD88 from the datums list, plus the payload's top-level LAT and HAT when
// they are present and not null. NOAA's ranges and intervals (GT, MN, DHQ,
// DLQ, HWI, LWI) are dropped. A level whose value is null or missing is left
// out rather than read as 0, so asking for it later is an error naming it.
// The datums payload must have a "datums" key; one without it (such as {},
// JSON null, an error body or a harcon payload) is an error. The datums must
// include a non-null MSL, since predictions are computed about it, with one
// exception. A payload whose "datums" key is present with the value null or
// an empty list, and whose LAT and HAT are null or missing, gives an MSL-only
// station with Datums {"MSL": 0}. NOAA serves such payloads ("datums": null)
// for stations whose constants it publishes but not their datums. An
// MSL-only station's heights are relative to mean sea level and its station
// datum is unknown (see DefaultDatum).
//
// A payload whose "units" field is present must say "meters"
// (units=metric); feet are rejected.
func ParseNOAA(harcon, datums []byte) (*Station, error) {
	var h noaaHarcon
	if err := json.Unmarshal(harcon, &h); err != nil {
		return nil, fmt.Errorf("tide: parse harcon: %w", err)
	}
	if h.Units != "" && h.Units != "meters" {
		return nil, fmt.Errorf("tide: harcon units %q, want \"meters\" (request units=metric)", h.Units)
	}
	if len(h.Harmonics) == 0 {
		return nil, errors.New("tide: harcon has no HarmonicConstituents")
	}
	var d noaaDatums
	if err := json.Unmarshal(datums, &d); err != nil {
		return nil, fmt.Errorf("tide: parse datums: %w", err)
	}
	if d.Units != "" && d.Units != "meters" {
		return nil, fmt.Errorf("tide: datums units %q, want \"meters\" (request units=metric)", d.Units)
	}
	if d.Datums == nil { // the key is absent, or the payload is JSON null
		return nil, errors.New("tide: datums payload has no datums")
	}
	var list noaaDatumList
	if err := json.Unmarshal(d.Datums, &list); err != nil {
		return nil, fmt.Errorf("tide: parse datums: %w", err)
	}
	// NOAA serves constants without datums for some stations: "datums" is
	// null and so are LAT and HAT.
	mslOnly := len(list) == 0 && d.LAT == nil && d.HAT == nil

	s := &Station{
		Name:         h.Name,
		Datums:       make(map[string]float64, len(list)),
		Constituents: make([]Constituent, 0, len(h.Harmonics)),
		Source:       "NOAA CO-OPS mdapi",
	}
	if h.Lat != nil {
		s.Lat = *h.Lat
	}
	if h.Lon != nil {
		s.Lon = *h.Lon
	}
	if m := stationIDRe.FindStringSubmatch(h.Self); m != nil {
		s.ID = m[1]
		if dm := stationIDRe.FindStringSubmatch(d.Self); dm != nil && dm[1] != s.ID {
			return nil, fmt.Errorf("tide: harcon station %q differs from datums station %q", s.ID, dm[1])
		}
	}

	seen := make(map[string]bool, len(h.Harmonics))
	var unknown []string
	for i, c := range h.Harmonics {
		if c.Name == "" {
			return nil, fmt.Errorf("tide: harcon constituent %d has no name", i)
		}
		if seen[c.Name] {
			return nil, fmt.Errorf("tide: harcon has duplicate constituent %q", c.Name)
		}
		seen[c.Name] = true
		if _, ok := nodalTable[c.Name]; !ok {
			unknown = append(unknown, strconv.Quote(c.Name))
		}
		if !(c.Speed > 0 && c.Speed <= 1000) {
			return nil, fmt.Errorf("tide: constituent %q has out-of-range speed %v", c.Name, c.Speed)
		}
		if c.Amplitude == nil {
			return nil, fmt.Errorf("tide: constituent %q has null or missing amplitude", c.Name)
		}
		if c.PhaseGMT == nil {
			return nil, fmt.Errorf("tide: constituent %q has null or missing phase_GMT", c.Name)
		}
		if !(math.Abs(*c.Amplitude) <= 100) || !(math.Abs(*c.PhaseGMT) <= 36000) {
			return nil, fmt.Errorf("tide: constituent %q has out-of-range amplitude %v or phase %v", c.Name, *c.Amplitude, *c.PhaseGMT)
		}
		s.Constituents = append(s.Constituents, Constituent{
			Name: c.Name, Amplitude: *c.Amplitude, Phase: *c.PhaseGMT, Speed: c.Speed,
		})
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("tide: constituents not in the nodal table: %s", strings.Join(unknown, ", "))
	}
	for _, v := range list {
		if !listedLevels[v.Name] {
			continue
		}
		if v.Value == nil {
			if v.Name == MSL {
				return nil, errors.New(`tide: datum "MSL" has a null or missing value`)
			}
			continue // unavailable; DatumOffset names it if asked for
		}
		if !(math.Abs(*v.Value) <= 10000) {
			return nil, fmt.Errorf("tide: datum %q has out-of-range value %v", v.Name, *v.Value)
		}
		s.Datums[v.Name] = *v.Value
	}
	if d.LAT != nil {
		if !(math.Abs(*d.LAT) <= 10000) {
			return nil, fmt.Errorf("tide: datum %q has out-of-range value %v", LAT, *d.LAT)
		}
		s.Datums[LAT] = *d.LAT
	}
	if d.HAT != nil {
		if !(math.Abs(*d.HAT) <= 10000) {
			return nil, fmt.Errorf("tide: datum %q has out-of-range value %v", HAT, *d.HAT)
		}
		s.Datums[HAT] = *d.HAT
	}
	if mslOnly {
		s.Datums[MSL] = 0
	}
	if _, ok := s.Datums["MSL"]; !ok {
		return nil, errors.New(`tide: datums payload has no "MSL" datum`)
	}
	return s, nil
}

// DatumOffset returns the height of datum above MSL in meters, for converting
// a prediction (which is computed about MSL) to that datum: height in datum =
// height about MSL - DatumOffset(datum). The empty name means MLLW. The error
// for an unknown datum names it and lists the available ones, sorted.
func (s *Station) DatumOffset(datum string) (float64, error) {
	if datum == "" {
		datum = MLLW
	}
	v, ok := s.Datums[datum]
	msl, hasMSL := s.Datums["MSL"]
	if !ok || !hasMSL {
		missing := datum
		if ok {
			missing = "MSL"
		}
		return 0, fmt.Errorf("tide: station %s has no datum %q (available: %s)",
			s.ID, missing, strings.Join(s.datumNames(), ", "))
	}
	return v - msl, nil
}

// DefaultDatum returns MLLW if the station has it, otherwise MSL. Pass it to
// Height, State or Extremes for heights about whatever the station is
// referenced to: an MSL-only station (see Station.Datums) has no MLLW, and
// there the empty datum name, which always means MLLW, is an error.
func (s *Station) DefaultDatum() string {
	if _, ok := s.Datums[MLLW]; ok {
		return MLLW
	}
	return MSL
}

func (s *Station) datumNames() []string {
	names := make([]string, 0, len(s.Datums))
	for n := range s.Datums {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
