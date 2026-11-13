// Copyright (c) 2026 Neomantra Corp.

package nttide

import (
	"fmt"
	"math"
	"time"
)

// EventKind says whether an extreme is a high or a low water. The zero
// value is Unknown, so a zero Event is never mistaken for a high water.
type EventKind int

const (
	Unknown EventKind = iota // not a reported extreme (the zero value)
	High                     // high water: a local maximum of the height
	Low                      // low water: a local minimum of the height
)

// String returns "unknown", "high" or "low", or "EventKind(n)" for any
// other value.
func (k EventKind) String() string {
	switch k {
	case Unknown:
		return "unknown"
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
	// scanStep is the coarse derivative sampling interval. Sample points are
	// multiples of scanStep since the Unix epoch, which keeps roots
	// independent of the requested range and puts 00:00 UTC on January 1 on a
	// sample point.
	scanStep = 10 * time.Minute
	// fineStep is the sampling interval inside any coarse interval that might
	// hold a root (see Extremes).
	fineStep = time.Minute
	// refineTo is the bisection tolerance on an extreme's time.
	refineTo = time.Millisecond
)

// Extremes returns the high and low waters in the half-open range [from, to),
// in time order, with heights in meters above datum ("" means MLLW). A range shorter than a
// tidal cycle may return none. It is an error for from to be after to.
//
// Extremes are zeros of the analytic derivative of the harmonic sum. The
// derivative is sampled every ten minutes. A root can hide between two
// samples of the same sign only if the rate dips to zero and back, which
// needs the nearer endpoint's |rate| to be within K·step of zero, where K =
// Σ f·H·ω² bounds the rate's slope. Every interval that passes that test, and
// every interval with a sign change, is resampled every minute; each sign
// change found is bisected to a millisecond. So two extremes are separated
// whenever they are at least about a minute apart (closer pairs, a
// sub-millimeter ripple on a stand, may be reported as one or missed).
//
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
	// slopeBound is K for one year's constants, in m/h per hour.
	slopeBound := func(yt *yearTable) float64 {
		var k float64
		for _, c := range s.Constituents {
			w := c.Speed * d2r
			k += yt.args[c.Name].f * math.Abs(c.Amplitude) * w * w
		}
		return k
	}

	var out []Event
	crosses := func(ra, rb float64) bool { return (ra > 0 && rb <= 0) || (ra < 0 && rb >= 0) }
	// emit refines the sign change of the rate in [a, b] and records it.
	emit := func(yt *yearTable, a, b time.Time, ra float64) {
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
		if t.Before(from) || !t.Before(to) {
			return
		}
		h, _, _ := s.harmonic(yt, t)
		kind := Low
		if ra > 0 {
			kind = High
		}
		out = append(out, Event{Time: t, Height: h - off, Kind: kind})
	}

	// One interval of margin on the left catches a root that lies exactly on
	// a sample point at from.
	a := from.Truncate(scanStep).Add(-scanStep)
	yt := yearConstants(a.Year())
	k := slopeBound(yt)
	ra := rate(yt, a)
	for a.Before(to) {
		b := a.Add(scanStep)
		if y := a.Year(); y != yt.start.Year() {
			yt = yearConstants(y)
			k = slopeBound(yt)
			ra = rate(yt, a)
		}
		rb := rate(yt, b) // within a's year, even when b is January 1 00:00
		if math.Min(math.Abs(ra), math.Abs(rb)) <= k*scanStep.Hours() {
			p, rp := a, ra
			for p.Before(b) {
				q := p.Add(fineStep)
				rq := rb
				if q.Before(b) {
					rq = rate(yt, q)
				}
				if crosses(rp, rq) {
					emit(yt, p, q, rp)
				}
				p, rp = q, rq
			}
		}
		a, ra = b, rb
	}
	return out, nil
}
