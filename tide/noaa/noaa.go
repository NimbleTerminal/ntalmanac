// Copyright (c) 2026 Neomantra Corp.

// Package noaa embeds NOAA CO-OPS harmonic tide stations as a tide pack: the
// ones NOAA publishes with usable constants, a mean sea level reference and
// plausible datums. SOURCE.md beside the pack records where and when the data
// was retrieved, its provenance, how many stations it holds of those NOAA
// listed, and the stations left out, with the reason. Importing this package
// adds the pack, a few hundred kilobytes, to a binary; package tide alone
// embeds no stations.
package noaa

import (
	_ "embed"
	"sync"

	"nimbleterminal.dev/ntalmanac/tide"
)

//go:embed stations.ntpack
var packData []byte

var (
	packOnce sync.Once
	pack     *tide.Pack
)

// Pack returns the embedded pack, parsed on the first call. It panics only if
// the embedded file is corrupt, which the package's tests rule out.
func Pack() *tide.Pack {
	packOnce.Do(func() {
		p, err := tide.ParsePack(packData)
		if err != nil {
			panic("noaa: embedded stations.ntpack: " + err.Error())
		}
		pack = p
	})
	return pack
}

// Station returns the embedded station with NOAA id, as (*tide.Pack).Station
// does: a fresh copy, or an error naming an id that is not in the pack.
func Station(id string) (*tide.Station, error) { return Pack().Station(id) }

// Nearest returns the embedded station nearest to (lat, lon) and its distance
// in kilometers, as (*tide.Pack).Nearest does.
func Nearest(lat, lon float64) (tide.StationInfo, float64, error) {
	return Pack().Nearest(lat, lon)
}
