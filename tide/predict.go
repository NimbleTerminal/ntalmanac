// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"fmt"
	"math"
	"time"
)

// Predictions cover the years the astronomical arguments are evaluated for,
// 50 centuries either side of 2000 (see astroAt): -3000 to 6999.
const minYear, maxYear = -3000, 6999

var (
	rangeStart = time.Date(minYear, 1, 1, 0, 0, 0, 0, time.UTC)
	rangeEnd   = time.Date(maxYear+1, 1, 1, 0, 0, 0, 0, time.UTC) // exclusive
)

// checkInstant returns an error naming t if no prediction covers it.
func checkInstant(t time.Time) error {
	if t.Before(rangeStart) || !t.Before(rangeEnd) {
		return outOfRange(t)
	}
	return nil
}

func outOfRange(t time.Time) error {
	return fmt.Errorf("tide: %s is outside the years %d to %d that predictions cover", t.UTC().Format(time.RFC3339), minYear, maxYear)
}

// Height returns the predicted water level at t, in meters above datum (a
// NOAA datum level such as MLLW, MHW or NAVD88; "" means MLLW).
//
// It sums the station's harmonic constituents about MSL,
//
//	MSL + Σ f·H·cos(speed·hours + (V0+u) − κ)
//
// with hours measured from 00:00 UTC on January 1 of t's (UTC) year, V0 at
// that instant and f, u at mid-year (NOAA's convention; see nodal.go), then
// converts to datum. A constituent missing from the nodal table is an error,
// and so is a t outside the years -3000 to 6999, for which the astronomical
// arguments are not evaluated. The station's constants describe the tide of
// its own epoch, so a prediction far from it is arithmetic, not a forecast.
//
// Because each calendar year has its own constants, Height is discontinuous
// at 00:00 UTC on January 1: the curve steps by a few millimeters (3.3 mm
// into 2027, up to about 3 cm in some years). NOAA's predictions have the
// same step; Extremes and State do not report the step as a turning point
// (see Extremes for a turning point that falls on it).
func (s *Station) Height(t time.Time, datum string) (float64, error) {
	off, err := s.DatumOffset(datum)
	if err != nil {
		return 0, err
	}
	if err := checkInstant(t); err != nil {
		return 0, err
	}
	t = t.UTC()
	h, _, err := s.harmonic(yearConstants(t.Year()), t)
	return h - off, err
}

// harmonic returns the MSL-relative height at t and its time derivative in
// meters per hour, both within the one year's constants yt (which need not be
// t's own year; Extremes uses that to stay on one side of January 1).
func (s *Station) harmonic(yt *yearTable, t time.Time) (h, rate float64, err error) {
	hours := t.Sub(yt.start).Hours()
	for _, c := range s.Constituents {
		ya, ok := yt.args[c.Name]
		if !ok {
			return 0, 0, fmt.Errorf("tide: station %s constituent %q is not in the nodal table", s.ID, c.Name)
		}
		arg := (float64(c.Speed*hours) + ya.vu - c.Phase) * d2r
		sin, cos := math.Sincos(arg)
		amp := ya.f * c.Amplitude
		h = float64(amp*cos) + h
		rate = float64(-amp*(c.Speed*d2r)*sin) + rate
	}
	return h, rate, nil
}

// State is the tide at one instant: its height and rate of change, and the
// extremes on either side. Prev.Time <= Time < Next.Time.
type State struct {
	Time         time.Time // UTC
	Height       float64   // meters above the requested datum
	RateMPerHour float64   // dHeight/dt in meters per hour
	Rising       bool      // RateMPerHour > 0 (exactly at an extreme, the rate is ~0 and Rising follows its tiny sign)
	Prev, Next   Event     // the last extreme at or before Time, the first after
}

// State returns the tide at t, in meters above datum ("" means MLLW). It is
// an error for t to be outside the years -3000 to 6999 (see Height).
func (s *Station) State(t time.Time, datum string) (State, error) {
	off, err := s.DatumOffset(datum)
	if err != nil {
		return State{}, err
	}
	if err := checkInstant(t); err != nil {
		return State{}, err
	}
	t = t.UTC()
	h, rate, err := s.harmonic(yearConstants(t.Year()), t)
	if err != nil {
		return State{}, err
	}
	st := State{Time: t, Height: h - off, RateMPerHour: rate, Rising: rate > 0}

	// Consecutive extremes are about six hours apart; widen the search in the
	// unlikely case that a window holds no pair around t.
	for w := 12 * time.Hour; w <= 96*time.Hour; w *= 2 {
		// Not Extremes: at the ends of the years covered, t's neighbors are
		// still wanted, from a scan that runs a little past them.
		evs, err := s.extremes(t.Add(-w), t.Add(w), off)
		if err != nil {
			return State{}, err
		}
		i := 0
		for i < len(evs) && !evs[i].Time.After(t) {
			i++
		}
		if i > 0 && i < len(evs) {
			st.Prev, st.Next = evs[i-1], evs[i]
			return st, nil
		}
	}
	return State{}, fmt.Errorf("tide: no tidal extremes found within 96 hours of %s", t.Format(time.RFC3339))
}
