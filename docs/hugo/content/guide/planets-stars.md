---
title: "Planets and stars"
weight: 70
---

# Planets and stars

## Planets

```go
for _, p := range astro.Planets(t, lat, lon) { // Mercury, Venus, Mars, Jupiter, Saturn
	if p.Altitude > 0 {
		fmt.Printf("%-7s alt %4.1f° az %5.1f° V %+.1f\n", p.Name, p.Altitude, p.Azimuth, p.Vmag)
	}
}
```

```
Venus   alt  5.3° az 295.2° V -4.0
Jupiter alt  2.3° az 296.8° V -1.8
```

`PlanetState` embeds a `Position` and adds `RA`, `Dec`, `GHA`, `DistanceAU` and `Vmag` (visual magnitude; smaller is brighter). `astro.Planet(astro.Venus, t, lat, lon)` returns one planet. The orbital elements are valid for 1800 to 2050.

## One star

```go
vega, ok := astro.StarByName("vega") // case-insensitive
pos := astro.StarPosition(vega, t, lat, lon)
ra, dec, gha := astro.StarEquatorial(vega, t)
```

`StarByName` knows the 58 navigational stars, common aliases and the major constellation stars. `astro.NavigationalStars()` returns the 57 numbered Nautical Almanac stars in order, then Polaris. `astro.Stars(maxVmag)` returns the catalog down to a magnitude, brightest first: 22 stars at 1.5, all 8,884 at 6.5.

For celestial navigation, `astro.SiderealTime(t)` is the Greenwich Hour Angle of Aries, `astro.LocalSiderealTime(t, lon)` adds the observer's longitude, and a star's sidereal hour angle is `360 - ra`.

## The whole sky

Calling `StarPosition` for thousands of stars repeats the same setup each time. Build one `StarFrame` per instant and place instead:

```go
frame := astro.NewStarFrame(t, lat, lon)
frame.ForEachCatalogStar(5.5, func(s astro.Star, east, north, up float64) {
	if up <= 0 {
		return // below the horizon
	}
	r, g, b := astro.StarRGB(s.BV) // the star's color from its B-V index
	plot(east, north, up, s.Vmag, r, g, b)
})
```

`east`, `north`, `up` is a unit vector toward the star, so `up` is the sine of its altitude. `ForEachCatalogStar` allocates nothing after the catalog's first use, which makes it suitable for a per-frame render loop. `frame.Position(s)` gives altitude and azimuth for a single star from the same frame.
