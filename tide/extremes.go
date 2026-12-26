// Copyright (c) 2026 Neomantra Corp.

package tide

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
	// maxExtremesSpan is the longest range Extremes scans: 100 years.
	maxExtremesSpan = 100 * 366 * 24 * time.Hour
)

// Extremes returns the high and low waters in the half-open range [from, to),
// in time order, with heights in meters above datum ("" means MLLW). A range shorter than a
// tidal cycle may return none. It is an error for from to be after to, for
// either to be outside the years -3000 to 6999 (see Height; to may be the end
// of 6999), or for the range to be longer than 100 years: the scan below
// takes seconds for a century, and a longer range is more often a mistake
// than a request.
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
// Height steps at 00:00 UTC on January 1 (see Height), and each sample
// interval is evaluated with one year's constants. Across that step:
//   - The events are the same whatever the range, which only selects them,
//     and they alternate in kind.
//   - The step is reported only where the rate reverses across it, as a
//     turning point at exactly 00:00:00. Its height is the higher of the two
//     years' heights there for a high and the lower for a low, so a high
//     there is never lower than the lows beside it, nor a low higher than the
//     highs.
//   - Where each year's curve also turns the other way within ten minutes of
//     the boundary, the two years place one turning point either side of it;
//     it is reported once, as the old year's extreme.
//
// Where the step (millimeters to a few centimeters) is comparable to the rise
// or fall between extremes, at a stand or a station with a weak tide, two
// things are not guaranteed:
//   - That a turning point is reported once. One at 00:00:00 can have an
//     extreme of the other kind beside it, more than ten minutes away and
//     within the step of its height: one high or low water shown as two or
//     three events.
//   - That a high and a low either side of the boundary, one in each year's
//     curve, are in order. The high is lower than the low when the step is
//     larger than the fall between them (and the reverse for a rise).
func (s *Station) Extremes(from, to time.Time, datum string) ([]Event, error) {
	if from.After(to) {
		return nil, fmt.Errorf("tide: Extremes range is reversed: from %s is after to %s", from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	}
	off, err := s.DatumOffset(datum)
	if err != nil {
		return nil, err
	}
	if err := checkInstant(from); err != nil {
		return nil, err
	}
	if to.After(rangeEnd) {
		return nil, outOfRange(to)
	}
	if to.Sub(from) > maxExtremesSpan {
		return nil, fmt.Errorf("tide: Extremes range is longer than 100 years: %s to %s", from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	}
	return s.extremes(from, to, off)
}

// extremes is Extremes for a range already checked (from is not after to),
// with heights less off, the datum's height above MSL.
func (s *Station) extremes(from, to time.Time, off float64) ([]Event, error) {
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

	// found holds every turning point of the scan, which is wider than
	// [from, to) so that the year-boundary rule below sees both neighbors of
	// a boundary and gives the same events for every requested range.
	type root struct {
		Event
		step bool // the rate reverses across January 1 00:00, not at a zero
	}
	var found []root
	crosses := func(ra, rb float64) bool { return (ra > 0 && rb <= 0) || (ra < 0 && rb >= 0) }
	kindOf := func(before float64) EventKind {
		if before > 0 {
			return High
		}
		return Low
	}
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
		h, _, _ := s.harmonic(yt, t)
		found = append(found, root{Event: Event{Time: t, Height: h - off, Kind: kindOf(ra)}})
	}

	// Two intervals of margin on the left and one on the right: enough to
	// catch a root exactly on a sample point at from, and both neighbors
	// within scanStep of a year boundary that is itself within scanStep of
	// the range.
	a := from.Truncate(scanStep).Add(-2 * scanStep)
	end := to.Add(scanStep)
	yt := yearConstants(a.Year())
	k := slopeBound(yt)
	ra := rate(yt, a)
	for a.Before(end) {
		b := a.Add(scanStep)
		if y := a.Year(); y != yt.start.Year() {
			// a is January 1 00:00 and ra is still the old year's rate there.
			old := yt
			yt = yearConstants(y)
			k = slopeBound(yt)
			rOld := ra
			ra = rate(yt, a)
			if crosses(rOld, ra) {
				// The stepped curve turns at a. Its height there is the side
				// that makes it an extreme: the higher for a high.
				hOld, _, _ := s.harmonic(old, a)
				hNew, _, _ := s.harmonic(yt, a)
				kind, h := kindOf(rOld), math.Max(hOld, hNew)
				if kind == Low {
					h = math.Min(hOld, hNew)
				}
				found = append(found, root{Event: Event{Time: a, Height: h - off, Kind: kind}, step: true})
			}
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

	// A rate that reverses across the boundary is a turning point of the
	// stepped curve. When each year's curve also turns the other way within
	// scanStep of it, the three are one turning point that the two years
	// place either side of the boundary: keep the old year's. Otherwise the
	// two years place it past each other and the boundary is all there is.
	var out []Event
	for i := 0; i < len(found); i++ {
		r := found[i]
		if r.step && i > 0 && i+1 < len(found) && !found[i-1].step && !found[i+1].step &&
			r.Time.Sub(found[i-1].Time) < scanStep && found[i+1].Time.Sub(r.Time) < scanStep {
			i++ // drop the step and the new year's copy
			continue
		}
		if r.Time.Before(from) || !r.Time.Before(to) {
			continue
		}
		out = append(out, r.Event)
	}
	return out, nil
}
