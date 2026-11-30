---
title: "Seasons, phases and the zodiac"
weight: 75
---

# Seasons, phases and the zodiac

The functions on the earlier pages answer "where is it now". These find *when* something happens, and say where a body is along the zodiac. None of them needs an observer's position: they are the same everywhere on Earth. The [zodiac demo](https://nimbleterminal.github.io/ntalmanac/?demo=zodiac) shows everything on this page moving through the year.

## Equinoxes and solstices

```go
seasons, err := astro.Seasons(2026)
if err != nil {
	return err
}
for _, s := range seasons {
	fmt.Printf("%-17s %s\n", s.Kind, s.Time.Format("2 Jan 15:04 UTC"))
}
```

```
March equinox     20 Mar 14:45 UTC
June solstice     21 Jun 08:24 UTC
September equinox 23 Sep 00:05 UTC
December solstice 21 Dec 20:50 UTC
```

The four are named by month, not by season, because the March equinox starts spring in the north and autumn in the south. `Seasons` covers the years 1000 to 3000 and is an error outside them. It uses a series made for the purpose, whose stated error is under a minute for 1951 to 2050, and is more exact than the library's own Sun position, which is within a quarter of an hour of it.

## The Moon's phases as instants

`astro.MoonPhase(t)` describes the phase at one moment. `astro.MoonPhases` finds the moments themselves:

```go
from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
phases, err := astro.MoonPhases(from, from.AddDate(0, 1, 0))
for _, p := range phases {
	fmt.Printf("%-13s %s\n", p.Name, p.Time.Format("2 Jan 15:04 UTC"))
}
```

```
last quarter  8 Jun 10:01 UTC
new moon      15 Jun 02:55 UTC
first quarter 21 Jun 21:56 UTC
full moon     29 Jun 23:57 UTC
```

The range is half-open, `[from, to)`, as with `Extremes`. Against the U.S. Naval Observatory's table, all 50 phases of 2026 are within two minutes.

## Perigee and apogee

The Moon's distance swings between about 356,400 and 406,700 km each orbit. `astro.MoonApsides` finds the turning points and `astro.MoonDistance(t)` gives the distance at any instant.

```go
apsides, err := astro.MoonApsides(from, from.AddDate(0, 1, 0))
for _, a := range apsides {
	fmt.Printf("%-7s %s  %.0f km\n", a.Kind, a.Time.Format("2 Jan 15:04 UTC"), a.DistanceKm)
}
```

```
apogee  1 Jun 04:40 UTC  406343 km
perigee 14 Jun 23:20 UTC  357204 km
apogee  28 Jun 07:04 UTC  406246 km
```

Two things follow from combining these with the rest of the library:

- **"Supermoon"** has no official definition; a common one is a full moon closer than 360,000 km. Take the full moons from `MoonPhases` and ask `MoonDistance` at each. In 2026 only the full moon of 24 December qualifies, at 356,755 km.
- **Perigean spring tides** ("king tides") come when a new or full moon falls near a perigee. The perigee above is a day before the new moon of 15 June, and Stamford's highest high water of June follows on the 15th, at 2.80 m above MLLW.

The time of an apsis is less exact than the others here, because the distance barely changes for an hour either side of it. Against JPL DE440s, the largest differences across all 27 apsides of 2026 were 8 min 23 s and 25.4 km.

## Where a body is on the ecliptic

The zodiac is a way of naming positions along the ecliptic, the Sun's yearly path. `astro.SunEcliptic`, `astro.MoonEcliptic` and `astro.PlanetEcliptic` return a body's ecliptic longitude and latitude, and that place can be named three ways:

```go
t := time.Date(2026, 6, 12, 19, 27, 0, 0, time.UTC)
sun := astro.SunEcliptic(t)

trop := sun.TropicalSign()
sid, err := sun.SiderealSign(astro.Lahiri, t)

fmt.Printf("longitude %.2f°\n", sun.Longitude)
fmt.Printf("tropical  %s %.1f°\n", trop.Name, trop.Degrees)
fmt.Printf("sidereal  %s %.1f° (Lahiri)\n", sid.Name, sid.Degrees)
```

```
longitude 81.85°
tropical  Gemini 21.8°
sidereal  Taurus 27.6° (Lahiri)
```

The three schemes are:

- **Tropical** (`TropicalSign`): twelve equal 30° signs counted from the March equinox. This is the zodiac of Western astrology and of newspaper horoscopes. It is tied to the seasons, so the Sun enters Aries at the March equinox every year.
- **Sidereal** (`SiderealSign`): twelve equal signs fixed against the stars, used in Vedic astrology and by Western siderealists. It sits about 24° behind the tropical zodiac, and the gap grows by a degree every 72 years as the equinox precesses. Where exactly it starts is a matter of tradition, so you name a convention, an *ayanamsa*.
- **Astronomical** (`Constellation`): the constellation that is really behind the body, by the boundaries the International Astronomical Union drew in 1928. These are unequal, and there are thirteen on the Sun's path, not twelve.

A `Sign` has an `Index` (0 for Aries to 11 for Pisces), a `Name`, and `Degrees` into the sign. The same instant for all seven bodies, as tropical and Lahiri sidereal signs:

```go
row := func(name string, e astro.Ecliptic) {
	s, _ := e.SiderealSign(astro.Lahiri, t)
	fmt.Printf("%-8s %-12s %s\n", name, e.TropicalSign().Name, s.Name)
}
row("Sun", astro.SunEcliptic(t))
row("Moon", astro.MoonEcliptic(t))
for _, n := range []astro.PlanetName{astro.Mercury, astro.Venus, astro.Mars, astro.Jupiter, astro.Saturn} {
	e, _ := astro.PlanetEcliptic(n, t)
	row(string(n), e)
}
```

```
Sun      Gemini       Taurus
Moon     Taurus       Aries
Mercury  Cancer       Gemini
Venus    Cancer       Cancer
Mars     Taurus       Aries
Jupiter  Cancer       Cancer
Saturn   Aries        Pisces
```

### The sidereal conventions

| Constant | Used by | Offset on 12 June 2026 |
| --- | --- | --- |
| `astro.Lahiri` | The Indian national calendar and most Vedic astrology | 24.23° |
| `astro.FaganBradley` | Western sidereal astrology | 25.11° |
| `astro.Raman` | B. V. Raman's school | 22.78° |
| `astro.Krishnamurti` | The Krishnamurti Paddhati system | 24.13° |

`a.Offset(t)` returns the offset in degrees. Each is the convention's defining value carried forward by precession. These are definitions, not measurements: there is nothing to check them against except each other's published tables, which themselves differ by up to an arcminute. If your users follow a particular almanac, compare a few dates with it.

### The thirteen constellations

Through 2026 the Sun spends 44.5 days in Virgo and 6.5 in Scorpius, and 18.3 in Ophiuchus, which the twelve-sign zodiacs leave out. The Moon and planets stray a few degrees off the ecliptic and cross corners of others, such as Cetus, Orion and Sextans, so do not assume a planet's constellation is one of the thirteen.

Supply a local VI/42 table to look up an IAU constellation offline.

```go
data, err := os.ReadFile("data.dat")
if err != nil { return err }
table, err := astro.ParseConstellationTable(data)
if err != nil { return err }
con := table.Constellation(astro.SunEcliptic(t), t)
fmt.Println(con.Name, con.Abbr)
```

The table also provides `StarConstellation(star)`, `ConstellationJ2000(ra, dec)` and `ConstellationOfDate(ra, dec, t)`. [Catalog provenance](https://github.com/NimbleTerminal/ntalmanac/blob/main/astro/constellations/SOURCE.md)
