---
title: "Time zones and days"
weight: 50
---

# Time zones and days

The library returns UTC and takes any `time.Time`. Display is your code's job, and there are three reasonable zones to show:

```go
next := s.Next.Time                                     // UTC
ny, _ := time.LoadLocation("America/New_York")
fmt.Println(next.Format("15:04 MST"))                   // 19:27 UTC
fmt.Println(next.In(ny).Format("15:04 MST"))            // 15:27 EDT
fmt.Println(next.In(st.StandardZone()).Format("15:04 MST")) // 14:27 UTC-05:00
```

- **The user's zone**, `time.Local`, is right for someone looking at the tide where they are.
- **An IANA zone**, from `time.LoadLocation`, is right for a fixed place. A binary that calls `LoadLocation` should `import _ "time/tzdata"`; in WebAssembly there is no host zone database at all.
- **The station's standard time**, `st.StandardZone()`, is a fixed offset with no daylight saving. It is how NOAA labels "LST" tables, and it is an hour off the local clock for half the year wherever daylight saving applies.

The pack stores NOAA's fixed offset (`st.UTCOffset`, `-5h` for Stamford) and a flag for whether the place observes daylight saving (`st.ObservesDST`). It does not store an IANA zone name, so it cannot tell you the civil time at a station by itself.

## "Today" is a local day

A day of tides runs from local midnight to local midnight. Build the day in the display zone and let `AddDate` find the next midnight, which keeps 23-hour and 25-hour daylight-saving days right:

```go
day := time.Date(2026, 6, 12, 0, 0, 0, 0, loc)
events, err := st.Extremes(day, day.AddDate(0, 0, 1), datum)
```

`time.Time.Format` truncates to the minute. `t.Round(time.Minute)` first, as in [Getting started]({{< relref "getting-started" >}}), matches how NOAA and the CLI print times.
