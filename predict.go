// Copyright (c) 2026 Neomantra Corp.

package nttide

import (
	"fmt"
	"math"
	"time"
)

// Height returns the predicted water level at t, in meters above datum (a
// NOAA datum name such as "MLLW", "MHW" or "NAVD88").
//
// It sums the station's harmonic constituents about MSL,
//
//	MSL + Σ f·H·cos(speed·hours + (V0+u) − κ)
//
// with hours measured from 00:00 UTC on January 1 of t's (UTC) year, V0 at
// that instant and f, u at mid-year (NOAA's convention; see nodal.go), then
// converts to datum. A constituent missing from the nodal table is an error.
func (s *Station) Height(t time.Time, datum string) (float64, error) {
	off, err := s.DatumOffset(datum)
	if err != nil {
		return 0, err
	}
	t = t.UTC()
	yt := yearConstants(t.Year())
	hours := t.Sub(yt.start).Hours()
	var sum float64
	for _, c := range s.Constituents {
		ya, ok := yt.args[c.Name]
		if !ok {
			return 0, fmt.Errorf("nttide: station %s constituent %q is not in the nodal table", s.ID, c.Name)
		}
		arg := (float64(c.Speed*hours) + ya.vu - c.Phase) * d2r
		sum = float64(ya.f*c.Amplitude*math.Cos(arg)) + sum
	}
	return sum - off, nil
}
