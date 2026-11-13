// Copyright (c) 2026 Neomantra Corp.

package nttide

import (
	"fmt"
	"time"
)

// EventKind says whether an extreme is a high or a low water.
type EventKind int

const (
	High EventKind = iota
	Low
)

func (k EventKind) String() string {
	switch k {
	case High:
		return "high"
	case Low:
		return "low"
	}
	return fmt.Sprintf("EventKind(%d)", int(k))
}

// Event is one high or low water.
type Event struct {
	Time   time.Time // UTC
	Height float64   // meters above the requested datum
	Kind   EventKind
}

const (
	// scanStep is the derivative sampling interval. It is well under the
	// shortest gap between real extremes (hours), so each sign change of the
	// derivative brackets exactly one extreme. Sample points are multiples of
	// scanStep since the Unix epoch, which keeps roots independent of the
	// requested range and puts 00:00 UTC on January 1 on a sample point.
	scanStep = 10 * time.Minute
	// refineTo is the bisection tolerance on an extreme's time.
	refineTo = time.Millisecond
)

// Extremes returns the high and low waters in the half-open range [from, to),
// in time order, with heights in meters above datum. A range shorter than a
// tidal cycle may return none. It is an error for from to be after to.
//
// Extremes are zeros of the analytic derivative of the harmonic sum, found by
// bracketing sign changes every ten minutes and bisecting to a millisecond.
// Height steps at 00:00 UTC on January 1 (see Height), so each sample
// interval is evaluated with one year's constants; the step itself is never
// reported as an extreme.
func (s *Station) Extremes(from, to time.Time, datum string) ([]Event, error) {
	if from.After(to) {
		return nil, fmt.Errorf("nttide: Extremes range is reversed: from %s is after to %s", from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	}
	off, err := s.DatumOffset(datum)
	if err != nil {
		return nil, err
	}
	from, to = from.UTC(), to.UTC()
	// Check every constituent once, so the scan below can ignore errors.
	if _, _, err := s.harmonic(yearConstants(from.Year()), from); err != nil {
		return nil, err
	}
	rate := func(yt *yearTable, t time.Time) float64 {
		_, r, _ := s.harmonic(yt, t)
		return r
	}

	var out []Event
	// One interval of margin on the left catches a root that lies exactly on
	// a sample point at from.
	a := from.Truncate(scanStep).Add(-scanStep)
	yt := yearConstants(a.Year())
	ra := rate(yt, a)
	for a.Before(to) {
		b := a.Add(scanStep)
		if y := a.Year(); y != yt.start.Year() {
			yt = yearConstants(y)
			ra = rate(yt, a)
		}
		rb := rate(yt, b) // within a's year, even when b is January 1 00:00
		if (ra > 0 && rb <= 0) || (ra < 0 && rb >= 0) {
			lo, hi := a, b
			for hi.Sub(lo) > refineTo {
				mid := lo.Add(hi.Sub(lo) / 2)
				if (rate(yt, mid) > 0) == (ra > 0) {
					lo = mid
				} else {
					hi = mid
				}
			}
			t := lo.Add(hi.Sub(lo) / 2)
			if !t.Before(from) && t.Before(to) {
				h, _, _ := s.harmonic(yt, t)
				kind := Low
				if ra > 0 {
					kind = High
				}
				out = append(out, Event{Time: t, Height: h - off, Kind: kind})
			}
		}
		a, ra = b, rb
	}
	return out, nil
}
