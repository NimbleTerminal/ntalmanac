# ntalmanac Interactive Examples

Interactive terminal and browser (`js/wasm` via [`booba`](https://nimbleterminal.dev/booba)) demos for `nimbleterminal.dev/ntalmanac`.

These demos live in their own `examples/` Go module so Bubble Tea, Lipgloss, `ntpicture`, and `booba` are never dependencies of the stdlib-only root `ntalmanac` module.

## Demos

- **[`tidechart`](./tidechart)** — **Coastal Tide & Twilight Almanac**: high-resolution 24h/72h NOAA harmonic tide curve for any packed station (`s` searches by name, region or ID; initially Stamford Harbor), civil/nautical/astronomical twilight backdrop bands, shaded Moon phase disc, station-specific datum cycling, mouse/touch click-and-drag time scrubbing (with automatic snap to high/low water markers), and `g` toggle between pixel (`ntpicture`) and terminal-cell renditions.
- **[`skydome`](./skydome)** — **Planisphere & `SKY2000` Star Dome**: stereographic overhead star chart projecting up to all 8,884 naked-eye `SKY2000` v5 stars in Planckian `B-V` color (`astro.StarRGB`), labeled USNO navigational stars, `Mercury`–`Saturn`, Sun/Moon, click-to-inspect reticle & ephemeris readout for any visible star or planet, drag/scroll sky rotation, and 5 world observatory presets (`Stamford`, `Greenwich`, `Quito`, `Sydney`, `Tromsø`).
- **[`celnav`](./celnav)** — **Sextant Sight & Nautical Almanac Workbench**: coastal navigator's dashboard combining tide state & datum clearance, Aries GHA / LST, Solar System almanac coordinates (`GHA`, `Dec`, `Hc`, `Zn`), automatic 3-star fix triangle selection (`15°–65°` altitude band with `~120°` azimuth spread), mouse wheel scrolling, and click-to-inspect `SHA`/`GHA`/`LHA` sight reductions across all 58 USNO navigational stars.
- **[`zodiac`](./zodiac)** — **Zodiac, Seasons & Moon Almanac**: the Sun, Moon and `Mercury`–`Saturn` (`☉ ☽ ☿ ♀ ♂ ♃ ♄`) on a chart wheel, with the aspects between them (`☌ ⚹ □ △ ☍`), or on a flat band (`g`), under the tropical zodiac, a sidereal zodiac (`Lahiri`, `Fagan-Bradley`, `Raman`, `Krishnamurti`) or the IAU constellations when launched with `go -C examples run ./zodiac -boundaries /path/to/data.dat`, with the year's equinoxes and solstices (`astro.Seasons`), the Moon's coming phases (`astro.MoonPhases`), and its next perigee and apogee (`astro.MoonApsides`).

## Running Natively

```sh
# From the repository root:
task run-tidechart
task run-skydome
task run-celnav
task run-zodiac
```

## Running in the Browser (WebAssembly)

```sh
# Builds web/demos/*.wasm, stages booba assets, and serves http://127.0.0.1:8018/
task web:serve
```
