// Copyright (c) 2026 Neomantra Corp.

package nttide

import (
	"embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed stations
var stationFS embed.FS

const stamfordSource = "NOAA CO-OPS mdapi, station 8469198 Stamford Harbor CT, retrieved 2026-11-13 (public domain); see stations/8469198/SOURCE.md"

var (
	stamfordOnce sync.Once
	stamford     *Station
)

// Stamford returns the embedded NOAA station 8469198 (Stamford Harbor, CT).
// Each call returns a fresh copy that the caller may modify.
func Stamford() *Station {
	stamfordOnce.Do(func() {
		s, err := loadEmbedded("8469198")
		if err != nil {
			panic(err) // the embedded data is pinned and covered by tests
		}
		stamford = s
	})
	return stamford.clone()
}

// loadEmbedded parses stations/{id}/{harcon,datums,station}.json.
func loadEmbedded(id string) (*Station, error) {
	read := func(name string) ([]byte, error) {
		return stationFS.ReadFile("stations/" + id + "/" + name)
	}
	harcon, err := read("harcon.json")
	if err != nil {
		return nil, err
	}
	datums, err := read("datums.json")
	if err != nil {
		return nil, err
	}
	s, err := ParseNOAA(harcon, datums)
	if err != nil {
		return nil, fmt.Errorf("station %s: %w", id, err)
	}
	// station.json carries the name and position, which the other two lack.
	meta, err := read("station.json")
	if err != nil {
		return nil, err
	}
	var m struct {
		Stations []struct {
			ID   string  `json:"id"`
			Name string  `json:"name"`
			Lat  float64 `json:"lat"`
			Lng  float64 `json:"lng"`
		} `json:"stations"`
	}
	if err := json.Unmarshal(meta, &m); err != nil || len(m.Stations) != 1 || m.Stations[0].ID != id {
		return nil, fmt.Errorf("station %s: bad station.json", id)
	}
	s.ID = id
	s.Name, s.Lat, s.Lon = m.Stations[0].Name, m.Stations[0].Lat, m.Stations[0].Lng
	s.Source = stamfordSource
	return s, nil
}
