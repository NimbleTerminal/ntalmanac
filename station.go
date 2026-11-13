// Copyright (c) 2026 Neomantra Corp.

// Package nttide predicts tides offline from a NOAA station's published
// harmonic constituents. It depends only on the Go standard library.
//
// Heights are meters. Constituent phases are degrees (Greenwich epoch, NOAA
// phase_GMT) and speeds are degrees per hour.
package nttide

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Constituent is one harmonic constituent of a station, using NOAA's name.
type Constituent struct {
	Name      string  // NOAA spelling: "M2", "K1", "2MK3", "LAM2", ...
	Amplitude float64 // meters
	Phase     float64 // degrees, Greenwich epoch (NOAA phase_GMT)
	Speed     float64 // degrees per hour
}

// Station is a NOAA harmonic tide station.
type Station struct {
	ID, Name     string
	Lat, Lon     float64            // degrees north, degrees east
	Datums       map[string]float64 // meters above station datum (STND), by NOAA name
	Constituents []Constituent
	Source       string // where the data came from
}

type noaaHarcon struct {
	Self      string   `json:"self"`
	Units     string   `json:"units"`
	Name      string   `json:"name"`
	Lat       *float64 `json:"lat"`
	Lon       *float64 `json:"lng"`
	Harmonics []struct {
		Name      string  `json:"name"`
		Amplitude float64 `json:"amplitude"`
		PhaseGMT  float64 `json:"phase_GMT"`
		Speed     float64 `json:"speed"`
	} `json:"HarmonicConstituents"`
}

// The datums payload carries no station name or position. Its "LAT" key is
// the lowest astronomical tide, not a latitude, so never match it to Lat.
type noaaDatums struct {
	Units  string `json:"units"`
	Datums []struct {
		Name  string  `json:"name"`
		Value float64 `json:"value"`
	} `json:"datums"`
}

var stationIDRe = regexp.MustCompile(`/stations/([^/.]+)[/.]`)

// ParseNOAA builds a Station from the NOAA mdapi payloads
// stations/{id}/harcon.json?units=metric and
// stations/{id}/datums.json?units=metric.
//
// The ID is taken from the harcon "self" URL. Name, Lat and Lon are filled only
// if the harcon payload carries them (the real ones currently do not;
// Stamford() adds them from the station metadata).
// Constituent names are kept exactly as NOAA spells them. The datums must
// include MSL, since DatumOffset converts relative to it. A payload whose
// "units" field is present must say "meters" (units=metric); feet are rejected.
func ParseNOAA(harcon, datums []byte) (*Station, error) {
	var h noaaHarcon
	if err := json.Unmarshal(harcon, &h); err != nil {
		return nil, fmt.Errorf("nttide: parse harcon: %w", err)
	}
	if h.Units != "" && h.Units != "meters" {
		return nil, fmt.Errorf("nttide: harcon units %q, want \"meters\" (request units=metric)", h.Units)
	}
	if len(h.Harmonics) == 0 {
		return nil, errors.New("nttide: harcon has no HarmonicConstituents")
	}
	var d noaaDatums
	if err := json.Unmarshal(datums, &d); err != nil {
		return nil, fmt.Errorf("nttide: parse datums: %w", err)
	}
	if d.Units != "" && d.Units != "meters" {
		return nil, fmt.Errorf("nttide: datums units %q, want \"meters\" (request units=metric)", d.Units)
	}
	if len(d.Datums) == 0 {
		return nil, errors.New("nttide: datums payload has no datums")
	}

	s := &Station{
		Name:         h.Name,
		Datums:       make(map[string]float64, len(d.Datums)),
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
	}

	for i, c := range h.Harmonics {
		if c.Name == "" {
			return nil, fmt.Errorf("nttide: harcon constituent %d has no name", i)
		}
		if !(c.Speed > 0) {
			return nil, fmt.Errorf("nttide: constituent %q has non-positive speed %v", c.Name, c.Speed)
		}
		s.Constituents = append(s.Constituents, Constituent{
			Name: c.Name, Amplitude: c.Amplitude, Phase: c.PhaseGMT, Speed: c.Speed,
		})
	}
	for _, v := range d.Datums {
		s.Datums[v.Name] = v.Value
	}
	if _, ok := s.Datums["MSL"]; !ok {
		return nil, errors.New(`nttide: datums payload has no "MSL" datum`)
	}
	return s, nil
}

// DatumOffset returns the height of datum above MSL in meters, for converting
// a prediction (which is computed about MSL) to that datum: height in datum =
// height about MSL - DatumOffset(datum). The error for an unknown datum names
// it and lists the available ones, sorted.
func (s *Station) DatumOffset(datum string) (float64, error) {
	v, ok := s.Datums[datum]
	msl, hasMSL := s.Datums["MSL"]
	if !ok || !hasMSL {
		missing := datum
		if ok {
			missing = "MSL"
		}
		return 0, fmt.Errorf("nttide: station %s has no datum %q (available: %s)",
			s.ID, missing, strings.Join(s.datumNames(), ", "))
	}
	return v - msl, nil
}

func (s *Station) datumNames() []string {
	names := make([]string, 0, len(s.Datums))
	for n := range s.Datums {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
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
