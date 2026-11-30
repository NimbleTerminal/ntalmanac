---
title: "ntalmanac"
type: docs
bookToC: false
---

# ntalmanac

An offline tide and celestial almanac for Go. Predict the tide at any of 1,369 NOAA stations, and find the Sun, Moon, five planets and 8,884 stars in the sky at the same instant, with no network and nothing but the standard library.

<img class="poster" src="images/tidechart.png" alt="A day of tide at Stamford Harbor with twilight bands">

[**Try the demos in your browser →**](https://nimbleterminal.github.io/ntalmanac/) Each one is a Go terminal program compiled to WebAssembly.

## A first look

```go
info, km, _ := noaa.Nearest(41.04, -73.54) // nearest NOAA station to a position
st, _ := noaa.Station(info.ID)

state, _ := st.State(time.Now().UTC(), st.DefaultDatum())
sun := astro.Sun(state.Time, st.Lat, st.Lon)
```

[Getting started](guide/getting-started/) turns that into a complete program.

## What it does

- **Tides** from NOAA's harmonic constants: the height at any instant, whether it is rising, and the high and low waters in a range, about any datum the station publishes.
- **Stations** in one embedded pack, 345,013 bytes: look one up by NOAA id or find the nearest to a latitude and longitude. Or build a pack of your own.
- **Sun and Moon**: position, sunrise, sunset, the three twilights, moonrise, moonset and phase.
- **Planets and stars**: Mercury to Saturn, the 58 navigational stars, and the SKY2000 catalog to magnitude 6.5, with a fast path for drawing the whole sky.
- **Events and the zodiac**: equinoxes and solstices, the instants of the Moon's phases, its perigees and apogees, and a body's sign in the tropical zodiac, a sidereal zodiac, or the constellation really behind it.
- **A command-line almanac**, `ntalmanac`, that prints a day's tides, sun and moon for any station.

## Where to look

- **[Guide](guide/)**: from a first program through stations, datums, time zones and the sky.
- **[Demos](guide/demos/)**: the four gallery demos, what each shows, and how to run it.
- **API reference**: [`tide`](https://pkg.go.dev/nimbleterminal.dev/ntalmanac/tide), [`tide/noaa`](https://pkg.go.dev/nimbleterminal.dev/ntalmanac/tide/noaa) and [`astro`](https://pkg.go.dev/nimbleterminal.dev/ntalmanac/astro) on pkg.go.dev.

> **Not for navigation.** These are predictions from published models. They ignore weather, surge and river flow. Use official NOAA tide tables and USNO almanacs for any decision that matters.

## Source

ntalmanac is MIT-licensed, copyright Neomantra Corp. The source and issues are on [GitHub](https://github.com/NimbleTerminal/ntalmanac).
