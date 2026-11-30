---
title: "Datums"
weight: 40
---

# Datums

A tide height means nothing without its zero. `st.Datums` maps NOAA's level names to meters above the station's own datum, and the package has constants for them: `tide.MLLW`, `tide.MLW`, `tide.MSL`, `tide.MTL`, `tide.DTL`, `tide.MHW`, `tide.MHHW`, `tide.NAVD88`, `tide.LAT`, `tide.HAT`, `tide.STND`.

The same instant at Stamford, about four datums:

```go
for _, d := range []string{tide.MLLW, tide.MSL, tide.MHW, tide.NAVD88} {
	h, err := st.Height(t, d)
	if err != nil {
		return err
	}
	fmt.Printf("%-6s %+.2f\n", d, h)
}
```

```
MLLW   +0.09
MSL    -1.08
MHW    -2.17
NAVD88 -1.14
```

- **MLLW** (mean lower low water) is the zero of US nautical charts and of NOAA's tide tables. Use it for depth.
- **MSL** (mean sea level) is the middle of the tide. Use it to show the tide as a swing about zero.
- **NAVD88** is the land-survey datum. Use it to compare water with ground elevations. 784 of the 1,369 packed stations do not have it.

Not every station has every level. Asking for one it lacks is an error that lists the ones it has:

```
tide: station 8469198 has no datum "CD" (available: DTL, HAT, LAT, MHHW, MHW, MLLW, MLW, MSL, MTL, NAVD88, STND)
```

## Always use `DefaultDatum()`

The empty datum name means MLLW. But NOAA publishes no datums for 51 of the packed stations. Those have a single level, `MSL` at 0, so `""` is an error there:

```go
st, _ := noaa.Station("8454658") // Narragansett Pier, RI
_, err := st.Height(t, "")
// tide: station 8454658 has no datum "MLLW" (available: MSL)
```

`st.DefaultDatum()` returns `MLLW` where the station has it and `MSL` otherwise, so it works at every station. These stations are not rare corners: the station nearest San Francisco's Fisherman's Wharf (`9414305`, Pier 41) is one of them. Print the datum name beside the heights, as the program in [Getting started]({{< relref "getting-started" >}}) does. On the morning of 2026-06-12 the low water there is `-1.19 m` about MSL, while the San Francisco station (`9414290`) a few kilometers away reports the same low as `-0.19 m` about MLLW.

To convert a height yourself, `st.DatumOffset(d)` is the height of `d` above MSL, and height about `d` = height about MSL − `DatumOffset(d)`.
