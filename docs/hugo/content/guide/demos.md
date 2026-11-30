---
title: "Demos"
weight: 95
---

# Demos

## Tide Chart

<img class="poster" src="../../images/tidechart.png" alt="The tide curve at Stamford Harbor over a day, with twilight bands">

The curve is `Station.Height` sampled across the window, the markers are `Station.Extremes`, and the shaded bands are the twilights from `astro.SunEvents`. Drag or scroll to scrub time, and click the Moon card to cycle through the selected station’s datums. Press `s` to search the pack by name, region or NOAA ID. Stamford opens in New York time. Other stations display their labeled NOAA standard-time offset.

## Zodiac

```
ntalmanac · Zodiac, Seasons & Moon Almanac  2026-06-12 15:27 EDT  (19:27 UTC)
Zodiac · tropical: twelve equal signs from the March equinox (Western astrology)  (z: change)
                ·······◆·······                    Body      Longitude   tropical
            ┼····             ····┼                ☉ Sun        81.85°   Gemini 21.8°
         ···     Cap       Sgr     ···             ☽ Moon       48.94°   Taurus 18.9°
      ···                             ···          ☿ Mercury   106.07°   Cancer 16.1°
     ··  Aqr                       Sco  ··         ♀ Venus     119.26°   Cancer 29.3°
   ·┼·                                   ·┼·       ♂ Mars       48.44°   Taurus 18.4°
  ··                                       ··      ♃ Jupiter   116.38°   Cancer 26.4°
  ·                                         ·      ♄ Saturn     13.23°   Aries 13.2°
 ··  Psc                               Lib  ··
 ·                                           ·   Aspects  ☌ 0°  ⚹ 60°  □ 90°  △ 120°  ☍ 180°
 ◆                     ⊕                     ◆     ☽ ☌ ♂  Moon     Mars     conjunction, 0.5° off
 ·         ♄                                 ·     ☿ ⚹ ♂  Mercury  Mars     sextile, 2.4° off
 ··  Ari                               Vir  ··     ☿ □ ♄  Mercury  Saturn   square, 2.8° off
  ·              ♂                          ·      ☽ ⚹ ☿  Moon     Mercury  sextile, 2.9° off
  ··           ☽           ♃               ··      ♀ ☌ ♃  Venus    Jupiter  conjunction, 2.9° off
   ·┼·                       ♀           ·┼·
     ··  Tau         ☉     ☿       Leo  ··       ◆ June solstice Jun 21 04:24 (in 8d 12h)
      ···                             ···        ☽ waning crescent, 8% lit, 361567 km
         ···     Gem       Cnc     ···             next new moon Jun 14 22:55
            ┼····             ····┼                next perigee Jun 14 19:20 at 357204 km
                ·······◆·······
z: zodiac · a: ayanamsa · g: view · s: symbols · tab: select · , . day · [ ] month · n: season · m: phase
```

The wheel is the ecliptic drawn as astrological charts draw it: 0° at the left, longitude increasing counter-clockwise, the Earth (⊕) at the center and each body at its longitude. The ring is marked where each division starts, and a diamond (◆) marks each equinox and solstice. Press `z`, or click the wheel, to switch between the tropical zodiac, a sidereal one (`a` changes the ayanamsa) or, when supplied, the IAU constellations. Enable this third scheme locally with `go -C examples run ./zodiac -boundaries /path/to/data.dat`.

Beside the wheel are each body's longitude and its sign in the zodiac shown, and the **aspects**: the pairs of bodies standing at one of the angles astrology names (☌ together, ⚹ 60°, □ 90°, △ 120°, ☍ opposite), closest to exact first. That afternoon the Moon is passing Mars, half a degree away. `tab` selects a body, which highlights it on the wheel and in its aspects, and shows its sign in every scheme on the last line.

`g` swaps the wheel for a flat band with the full table of the available schemes and the year's four seasons. `s` swaps the signs' three-letter names for their symbols (♈ to ♓); terminals differ in how wide they draw those, so they are off to begin with. Time runs at a day a second; `n` jumps to the next season and `m` to the next moon phase. See [Seasons, phases and the zodiac]({{< relref "almanac" >}}).
