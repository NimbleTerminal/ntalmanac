---
title: "Demos"
weight: 95
---

# Demos

Four terminal programs show the library at work. Each runs in a terminal and, compiled to WebAssembly, in the [browser gallery](https://nimbleterminal.github.io/ntalmanac/). They live in `examples/`, a separate Go module, so the library itself keeps no dependencies; the terminal toolkit, the picture output and the 3D charts are dependencies of the demos only.

| Demo | In the browser | In a terminal | Shows |
| --- | --- | --- | --- |
| Tide Chart | [open](https://nimbleterminal.github.io/ntalmanac/?demo=tidechart) | `task run-tidechart` | A day or three of tide at Stamford Harbor with twilight bands and the Moon's phase |
| Sky Dome | [open](https://nimbleterminal.github.io/ntalmanac/?demo=skydome) | `task run-skydome` | All 8,884 catalog stars, the Sun, Moon and planets overhead, from five observatories |
| Celestial Nav | [open](https://nimbleterminal.github.io/ntalmanac/?demo=celnav) | `task run-celnav` | A navigator's workbench: tide state, Aries, planets and the 58 navigational stars, beside the fix drawn in 3D on a globe or on the sky |
| Zodiac | [open](https://nimbleterminal.github.io/ntalmanac/?demo=zodiac) | `task run-zodiac` | A chart wheel of the Sun, Moon and planets in tropical and sidereal signs, the aspects between them, the seasons and the Moon's coming phases |

Without [Task](https://taskfile.dev), run one from the repository root with `go -C examples run ./tidechart`. `task web:serve` builds the gallery and serves it at `http://127.0.0.1:8018`.

## Keys

Every demo can be driven from the keyboard alone; the mouse is a second way to do the same things. The keys also appear as buttons in the browser gallery's action bar.

| Key | Tide Chart | Sky Dome | Celestial Nav | Zodiac |
| --- | --- | --- | --- | --- |
| `space` | play or pause | play or pause | play or pause | play or pause |
| `,` `.` | ∓30 minutes | ∓15 minutes | ∓10 minutes | ∓1 day |
| `←` `→` | the same | the same | turn the chart | the same |
| `[` `]` | ∓1 day | ∓1 hour | ∓1 hour | ∓1 month |
| `tab` `shift+tab` | | select the next or previous object that is up | select the next or previous star | select the next or previous body |
| `esc` | | clear the selection | clear the selection | clear the selection |
| `n` | jump to the next high or low water | | jump to now | jump to the next equinox or solstice |
| `m` | | cycle the faintest magnitude shown | | jump to the next moon phase |
| `d` | cycle the datum | | | |
| `w` | 24 or 72 hour window | | | |
| `p` | | cycle the observatory | | |
| `l` | | cycle the labels | | |
| `t` | | | jump to civil dusk | |
| `f` | | | cycle the star filter | |
| `j` `k` | | select the next fainter or brighter star that is up, named or not | scroll the star table | select the next or previous body |
| `v` | | | globe or sky sphere | |
| `e` | | | cycle the globe's surface: photograph, toon, plain | |
| arrows, `+` `-`, `o` | | | turn, zoom, switch the chart's projection | |
| `shift` with an arrow | | | slide the chart | |
| `z` | | | | cycle the zodiac |
| `a` | | | | cycle the sidereal convention |
| `g` | pixels or text cells | pixels or text cells | | wheel or band |
| `s` | choose station | | | sign names or symbols |
| `q` | quit | quit | quit | quit |

## Tide Chart

<img class="poster" src="../../images/tidechart.png" alt="The tide curve at Stamford Harbor over a day, with twilight bands">

The curve is `Station.Height` sampled across the window, the markers are `Station.Extremes`, and the shaded bands are the twilights from `astro.SunEvents`. Drag or scroll to scrub time, and click the Moon card to cycle through the selected station’s datums. Press `s` to search the pack by name, region or NOAA ID. Stamford opens in New York time. Other stations display their labeled NOAA standard-time offset. See [Predicting the tide]({{< relref "tides" >}}) and [Datums]({{< relref "datums" >}}).

## Sky Dome

<img class="poster" src="../../images/skydome.png" alt="A planisphere of the SKY2000 stars with the planets">

One `astro.StarFrame` per frame projects the whole catalog with `ForEachCatalogStar`, colored by `astro.StarRGB`. Click any star or planet to inspect it, or walk to it with `tab` (the Sun, Moon, planets and named stars) or `j` and `k` (every star that is up), and drag or scroll to turn the sky through time. See [Planets and stars]({{< relref "planets-stars" >}}).

## Celestial Nav

The sextant workbench pairs `Station.State` with `astro.SiderealTime`, `astro.Planets` and the navigational stars, picks three stars well spaced in azimuth for a fix, and shows the sight reduction for any star you select. The left half of the screen draws that fix in 3D with [ntcharts3d](https://github.com/NimbleMarkets/ntcharts3d), beside the tables of the Moon, planets and stars; `v` switches the graphic between a globe and the sky, and `e` changes what the globe's surface shows.

<img class="poster" src="../../images/celnav-globe.png" alt="A photograph of the Earth as a globe, with three colored circles crossing at one white point on the east coast of North America">

**Circles of equal altitude.** This is how a sextant fix works. Each star is directly overhead at one point on the Earth, the colored dot. Measure the star's altitude and you are somewhere on the circle around that dot where it stands that high. Three stars give three circles, and they cross where you are: the white point, Stamford. The dot is at latitude equal to the star's declination and longitude equal to its Greenwich hour angle westward, both of which `astro.StarEquatorial` returns. The faint dots are where the other navigational stars above the horizon are overhead, the larger pale one is where the Sun is, and the thin line is the edge of daylight.

<img class="poster" src="../../images/celnav-globe-toon.png" alt="The same globe as a flat-colored drawing: bright sea and land where it is day, dark with dots of city light where it is night">

**The Earth under the circles.** The globe starts as NASA's Blue Marble photograph. Press `e` for a toon Earth drawn from Natural Earth: flat colors in daylight where the Sun is up at the moment shown, dark with city lights where it is down, so the edge of night moves as you step time. Press it again for a plain globe with the grid alone. The pictures are public domain and are embedded in the demo, so it still needs no network; [`examples/celnav/earth/SOURCE.md`](https://github.com/NimbleTerminal/ntalmanac/blob/main/examples/celnav/earth/SOURCE.md) records where they came from. The photograph is a December composite, so the north is under snow whatever date the demo shows.

<img class="poster" src="../../images/celnav-sphere.png" alt="A dome of stars over a horizon disc, with three colored lines from the center">

**The sky from here.** Press `v` for the same moment seen from the deck: the horizon as a ring, the meridian arching overhead, the line toward the celestial pole, and every navigational star that is up, in its own color from `astro.StarRGB`. A line runs to each star of the fix, with its bearing drawn on the ground, so you can see why these three were chosen: they are spread around the compass.

In both graphics the arrow keys or a drag turn the chart, `shift` with an arrow or with a drag slides it, `+` and `-` zoom, `o` switches between a flat and a perspective projection, and `tab` or a click on a star selects it and adds its circle or sight line. Hovering rings what is under the pointer and names it in the two lines under the chart, in the terminal's own type.

**The Moon.** The almanac box gives the Moon's phase, its distance, how much wider or narrower than average it looks, and its nearest perigee or apogee, and the Moon has a row in the table and a dot in both graphics, drawn larger the closer it is. When it is at least 95% lit and within 361,000 km the box says `SUPERMOON`; the word has no official definition, and that is this demo's. Press `n` to jump to the present moment. On the evening of 25 November 2026 it reads:

```
Moon: waning gibbous 97%  ·  359,372 km (7.0% wider than average)  ·  perigee Nov 25 16:09  ·  SUPERMOON
```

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
