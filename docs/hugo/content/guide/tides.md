---
title: "Predicting the tide"
weight: 30
---

# Predicting the tide

A `*tide.Station` has three prediction methods. Each takes a datum name; pass `st.DefaultDatum()` unless you want a particular one (see [Datums]({{< relref "datums" >}})).

## The tide now: `State`

```go
t := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
s, err := st.State(t, st.DefaultDatum())
if err != nil {
	return err
}
fmt.Printf("%.2f m, rising=%v\n", s.Height, s.Rising)
fmt.Printf("last %s %.2f m at %s\n", s.Prev.Kind, s.Prev.Height, s.Prev.Time.Format("15:04Z"))
fmt.Printf("next %s %.2f m in %s\n", s.Next.Kind, s.Next.Height, s.Next.Time.Sub(t).Round(time.Second))
```

```
0.09 m, rising=false
last high 2.20 m at 13:20Z
next low 0.09 m in 33s
```

`State` carries the height, `RateMPerHour`, `Rising`, and the extremes on either side, with `Prev.Time <= Time < Next.Time`. It is the call for a status line or a "next high water" widget.

## Highs and lows in a range: `Extremes`

```go
from := time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)
events, err := st.Extremes(from, from.Add(24*time.Hour), st.DefaultDatum())
for _, e := range events {
	fmt.Printf("%s %-4s %5.2f\n", e.Time.Format("15:04:05Z"), e.Kind, e.Height)
}
```

```
00:42:10Z high  2.57
07:23:55Z low  -0.06
13:20:46Z high  2.20
19:27:32Z low   0.09
```

The range is half-open, `[from, to)`. `e.Kind` is `tide.High` or `tide.Low` and prints as `high` or `low`. A range shorter than a tidal cycle may return nothing, and `from` after `to` is an error. Do not assume four events a day: a diurnal station such as Pensacola has about two, and Stamford has only three on 49 days of 2026.

## One height, or a curve: `Height`

```go
h, err := st.Height(t, st.DefaultDatum()) // meters above the datum
```

For a chart, sample it. `Height` is a sum over the station's constituents (37 at most stations, 120 at Anchorage) with no search, so sampling every few minutes is cheap:

```go
var curve []float64
for x := from; x.Before(to); x = x.Add(10 * time.Minute) {
	h, err := st.Height(x, datum)
	if err != nil {
		return err
	}
	curve = append(curve, h)
}
```

Use `Extremes` for the peaks rather than taking the largest sample; it finds them to the millisecond.
