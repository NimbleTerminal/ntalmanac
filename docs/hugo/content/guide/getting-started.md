---
title: "Getting started"
weight: 10
---

# Getting started

`ntalmanac` answers two questions offline: what the tide is doing at a NOAA station, and where the Sun, Moon, planets and stars are in an observer's sky. Three rules hold everywhere and explain most of the API:

- **Times are UTC.** Every `time.Time` the library returns is UTC, and it never reads the clock. You pass the instant; you choose the display zone.
- **Positions are degrees north and degrees east.** West longitudes are negative.
- **Errors, not silent zeros.** An unknown station, datum or planet is an error that names what was asked for and lists what is available.

The output shown under each example in this guide is what the code prints; the project's tests run the examples and compare.

> **Not for navigation.** These are predictions from published harmonic and low-precision astronomical models. They ignore weather, surge and river flow. Use official NOAA tide tables and USNO almanacs for any decision that matters.

## Install

`ntalmanac` is a Go module and needs Go 1.22 or later. It has no dependencies outside the standard library and builds with `CGO_ENABLED=0`, including for `js/wasm`.

```sh
go get nimbleterminal.dev/ntalmanac@latest
```

## A complete program

Find the station nearest a position, then print one local day of high and low waters with sunrise, sunset and the Moon's phase.

```go
package main

import (
	"fmt"
	"log"
	"time"
	_ "time/tzdata" // so LoadLocation works without the host's zone database

	"nimbleterminal.dev/ntalmanac/astro"
	"nimbleterminal.dev/ntalmanac/tide/noaa"
)

func main() {
	lat, lon := 41.04, -73.54 // degrees north, degrees east (west is negative)

	info, km, err := noaa.Nearest(lat, lon)
	if err != nil {
		log.Fatal(err)
	}
	if km > 50 {
		log.Fatalf("nearest station %s is %.0f km away", info.Name, km)
	}
	st, err := noaa.Station(info.ID)
	if err != nil {
		log.Fatal(err)
	}

	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		log.Fatal(err)
	}
	day, next := astro.LocalDay(2026, 6, 12, loc) // the local day's two ends, in UTC
	clock := func(t time.Time) string { return t.Round(time.Minute).In(loc).Format("15:04") }

	datum := st.DefaultDatum()
	fmt.Printf("%s (%s), %.1f km away · heights m above %s\n", st.Name, st.ID, km, datum)

	events, err := st.Extremes(day, next, datum)
	if err != nil {
		log.Fatal(err)
	}
	for _, e := range events {
		fmt.Printf("  %s  %-4s %5.2f\n", clock(e.Time), e.Kind, e.Height)
	}

	sun := astro.SunEvents(day, loc, st.Lat, st.Lon)
	if sun.HasRise && sun.HasSet {
		fmt.Printf("  sunrise %s  sunset %s\n", clock(sun.Rise), clock(sun.Set))
	}
	phase := astro.MoonPhase(day.Add(12 * time.Hour))
	fmt.Printf("  moon: %s, %.0f%% lit\n", phase.Name, phase.Illumination*100)
}
```

```
Stamford Harbor (8469198), 0.6 km away · heights m above MLLW
  03:24  low  -0.06
  09:21  high  2.20
  15:28  low   0.09
  21:39  high  2.68
  sunrise 05:21  sunset 20:27
  moon: waning crescent, 9% lit
```

The pages that follow take each step in turn: [finding a station]({{< relref "stations" >}}), [predicting]({{< relref "tides" >}}), [datums]({{< relref "datums" >}}), [time zones]({{< relref "time" >}}) and [the sky]({{< relref "sun-moon" >}}). To see the library running first, try the [demos]({{< relref "demos" >}}).

## What each import costs

| Package | Embeds | Use it for |
| --- | --- | --- |
| `tide` | nothing | Prediction, datums, and reading or writing station packs |
| `tide/noaa` | one pack of 1,369 NOAA harmonic stations, 345,013 bytes | Looking a station up by id or by position |
| `astro` | the SKY2000 star catalog (8,884 stars) | Sun, Moon, planets, stars, sidereal time, seasons, moon phases, zodiac signs |

All three use only the standard library and build for `js/wasm`. A program that brings its own stations ([your own stations and packs]({{< relref "packs" >}})) can leave `tide/noaa` out and carry no station data.
