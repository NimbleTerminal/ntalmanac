// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"fmt"
	"os"
)

// stamfordDir holds NOAA's payloads for the test station 8469198, Stamford
// Harbor, CT, as cmd/ntstations downloads them.
const stamfordDir = "testdata/stations/8469198"

// Stamford returns station 8469198 (Stamford Harbor, CT) built from the
// payloads in stamfordDir. Each call builds a fresh station that the caller
// may modify. It panics if the pinned test data does not parse.
func Stamford() *Station {
	read := func(name string) []byte {
		b, err := os.ReadFile(stamfordDir + "/" + name)
		if err != nil {
			panic(err)
		}
		return b
	}
	s, err := ParseNOAA(read("harcon.json"), read("datums.json"))
	if err != nil {
		panic(err)
	}
	// station.json carries the name, position, region and time zone, which the other two lack.
	infos, err := ParseNOAAStations(read("station.json"))
	if err != nil {
		panic(err)
	}
	if len(infos) != 1 {
		panic(fmt.Sprintf("%s/station.json lists %d stations, want 1", stamfordDir, len(infos)))
	}
	if err := s.ApplyInfo(infos[0]); err != nil {
		panic(err)
	}
	s.Source = "NOAA CO-OPS mdapi, station 8469198 Stamford Harbor CT, retrieved 2026-11-13 (public domain); see testdata/stations/8469198/SOURCE.md"
	return s
}
