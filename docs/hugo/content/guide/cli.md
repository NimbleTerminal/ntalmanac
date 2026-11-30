---
title: "The CLI"
weight: 90
---

# The CLI

```sh
go install nimbleterminal.dev/ntalmanac/cmd/ntalmanac@latest

ntalmanac                              # today at Stamford Harbor, system time zone
ntalmanac -station 9455920             # any station id in the pack
ntalmanac -date 2026-06-12 -days 3     # a start date and a number of days
ntalmanac -tz America/Anchorage        # show another zone's clock and days
ntalmanac -datum MSL                   # a datum other than the station's default
ntalmanac -date 2026-06-12 -at 22:30   # add a sight table for that clock time
```

```
Stamford Harbor (8469198) · 2026-06-12 (Fri) · heights m above MLLW
  03:24  low  -0.06
  09:21  high  2.20
  15:28  low   0.09
  21:39  high  2.68
  sunrise 05:21  sunset 20:27  civil 04:48–21:01
  moon: waning crescent 9%  rise 02:49  set 18:00
```

The CLI takes a station id, not a position; use `noaa.Nearest` from Go to find one. `-harcon` and `-datums` load a station from saved NOAA payloads, with `-lat` and `-lon` for its sun and moon. The README's [CLI](https://github.com/NimbleTerminal/ntalmanac/blob/main/README.md#cli-cmdntalmanac) section describes the zone label in the header and the sight table.
