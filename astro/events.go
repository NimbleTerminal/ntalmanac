// Copyright (c) 2026 Neomantra Corp.

package astro

import "time"

// SunTimes are the Sun's events on one local calendar day. All times are UTC.
//
// Rise and Set are reported only when HasRise or HasSet is true. A twilight time, or Noon, is the
// zero time.Time when that event does not occur on the day (for example, astronomical dusk in a
// high-latitude summer).
type SunTimes struct {
	Rise, Set                  time.Time // upper limb on the horizon (center at −0.833°)
	Noon                       time.Time // upper transit (local apparent noon)
	CivilDawn, CivilDusk       time.Time // center at −6°
	NauticalDawn, NauticalDusk time.Time // center at −12°
	AstroDawn, AstroDusk       time.Time // center at −18°
	HasRise, HasSet            bool
}

// MoonTimes are the Moon's rise and set on one local calendar day. All times are UTC. When the
// Moon does not rise (or set) on the day, HasRise (HasSet) is false and Rise (Set) is zero.
// On a 25-hour day (daylight saving ends) the Moon can rise or set twice; only the first of each
// is reported.
type MoonTimes struct {
	Rise, Set       time.Time
	HasRise, HasSet bool
}

// Standard altitudes (degrees) of the body's center at each event. Sunrise and sunset include
// 34′ of refraction and the 16′ solar semidiameter.
const (
	sunRiseAlt      = -0.833
	civilAlt        = -6.0
	nauticalAlt     = -12.0
	astronomicalAlt = -18.0
)

// scanStep is the sampling interval for root finding. Two crossings of the same altitude closer
// together than this (a body grazing the horizon) can be missed.
const scanStep = 10 * time.Minute

// dayStart returns the first instant of the civil date, or the transition to
// the following date if the entire date was skipped.
func dayStart(y int, m time.Month, d int, loc *time.Location) time.Time {
	// Approach midnight using the offset before the date change. This selects
	// the first occurrence when a backward transition repeats midnight.
	midnight := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	_, before := time.Date(y, m, d, 0, 0, 0, 0, loc).Add(-48 * time.Hour).Zone()
	candidate := midnight.Add(-time.Duration(before) * time.Second).In(loc)
	_, offset := candidate.Zone()
	if offset == before {
		return candidate
	}

	// A transition intervened. Use midnight in the new offset if it exists,
	// or the transition instant if the clock jumped over midnight.
	transition, _ := candidate.ZoneBounds()
	midnight = candidate.Add(time.Duration(before-offset) * time.Second)
	if midnight.Before(transition) {
		return transition
	}
	return midnight
}

// LocalDay returns the bounds [start, end) of the calendar date year-month-day in loc, as UTC
// times. It is the day SunEvents and MoonEvents report on, and the range to ask anything else
// for that is to be listed with them, such as a day's high and low waters.
//
// A day is not always 24 hours, nor from midnight to midnight. It is 23 or 25 hours where the
// clocks change during it. Where they fall back across midnight, so that 00:00 comes twice, it
// starts at the first. Where they skip midnight it starts when they resume, and a date they skip
// entirely is empty: start equals end. Bounds built from time.Date at 00:00 can be wrong on
// those days, depending on the zone. The end of one date is the start of the next.
//
// The date is taken as numbers, so that no zone's clock can move it to another day; month and day
// are normalised as time.Date normalises them (day 0 is the last of the month before). A nil loc
// means UTC.
func LocalDay(year int, month time.Month, day int, loc *time.Location) (start, end time.Time) {
	if loc == nil {
		loc = time.UTC
	}
	return dayStart(year, month, day, loc).UTC(), dayStart(year, month, day+1, loc).UTC()
}

// localDay returns the bounds [start, end) of the calendar day of day in loc.
func localDay(day time.Time, loc *time.Location) (start, end time.Time) {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := day.In(loc).Date()
	return LocalDay(y, m, d, loc)
}

// sample is f evaluated on [start, end] every scanStep (the last sample is exactly end).
type sample struct {
	t time.Time
	v float64
}

func sampleDay(start, end time.Time, f func(time.Time) float64) []sample {
	var s []sample
	for t := start; t.Before(end); t = t.Add(scanStep) {
		s = append(s, sample{t, f(t)})
	}
	return append(s, sample{end, f(end)})
}

// crossing finds the first time in [start, end) where f − level changes sign upward (up=true) or
// downward. f must be continuous between samples.
func crossing(s []sample, f func(time.Time) float64, level float64, up bool) (time.Time, bool) {
	for i := 1; i < len(s); i++ {
		a, b := s[i-1].v-level, s[i].v-level
		if up && !(a < 0 && b >= 0) || !up && !(a >= 0 && b < 0) {
			continue
		}
		t := bisect(s[i-1].t, s[i].t, func(t time.Time) bool { return (f(t)-level >= 0) == up })
		if t.Before(s[len(s)-1].t) {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// bisect returns the earliest time in (lo, hi] at which after becomes true, to within a millisecond,
// given after(lo) is false and after(hi) is true.
func bisect(lo, hi time.Time, after func(time.Time) bool) time.Time {
	for hi.Sub(lo) > time.Millisecond {
		mid := lo.Add(hi.Sub(lo) / 2)
		if after(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi.Round(time.Millisecond)
}

// SunEvents returns the Sun's events at (lat, lon) on the calendar day of day in loc: the day
// LocalDay bounds, from local midnight to the next local midnight wherever the clocks keep both.
// A nil loc means UTC.
func SunEvents(day time.Time, loc *time.Location, lat, lon float64) SunTimes {
	start, end := localDay(day, loc)
	alt := func(t time.Time) float64 { a, _, _ := sunGeometric(t, lat, lon); return a }
	s := sampleDay(start, end, alt)

	var st SunTimes
	st.Rise, st.HasRise = crossing(s, alt, sunRiseAlt, true)
	st.Set, st.HasSet = crossing(s, alt, sunRiseAlt, false)
	st.CivilDawn, _ = crossing(s, alt, civilAlt, true)
	st.CivilDusk, _ = crossing(s, alt, civilAlt, false)
	st.NauticalDawn, _ = crossing(s, alt, nauticalAlt, true)
	st.NauticalDusk, _ = crossing(s, alt, nauticalAlt, false)
	st.AstroDawn, _ = crossing(s, alt, astronomicalAlt, true)
	st.AstroDusk, _ = crossing(s, alt, astronomicalAlt, false)

	// Upper transit: the hour angle passes from negative to positive. It jumps from +180 to −180 at
	// lower transit, which is a downward step and so is never mistaken for noon.
	ha := func(t time.Time) float64 { _, _, h := sunGeometric(t, lat, lon); return h }
	st.Noon, _ = crossing(sampleDay(start, end, ha), ha, 0, true)
	return st
}

// MoonEvents returns the Moon's rise and set at (lat, lon) on the calendar day of day in loc: the
// day LocalDay bounds, from local midnight to the next local midnight wherever the clocks keep
// both. A nil loc means UTC.
func MoonEvents(day time.Time, loc *time.Location, lat, lon float64) MoonTimes {
	start, end := localDay(day, loc)
	// Rise and set are when the geocentric altitude of the center reaches 0.7275π − 34′ (Meeus
	// ch. 15), which is +0.125° at the mean parallax π and accounts for parallax, refraction and
	// semidiameter.
	f := func(t time.Time) float64 {
		alt, _, dist := moonGeocentric(t, lat, lon)
		return alt - (0.7275*horizontalParallax(dist) - 34.0/60)
	}
	s := sampleDay(start, end, f)
	var mt MoonTimes
	mt.Rise, mt.HasRise = crossing(s, f, 0, true)
	mt.Set, mt.HasSet = crossing(s, f, 0, false)
	return mt
}
