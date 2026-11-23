# ntalmanac Interactive Examples

Interactive terminal and browser (`js/wasm` via [`booba`](https://nimbleterminal.dev/booba)) demos for `nimbleterminal.dev/ntalmanac`.

These demos live in their own `examples/` Go module so Bubble Tea, Lipgloss, `ntpicture`, and `booba` are never dependencies of the stdlib-only root `ntalmanac` module.

## Demos

- **[`tidechart`](./tidechart)** — **Coastal Tide & Twilight Almanac**: high-resolution 24h/72h NOAA harmonic tide curve for Stamford Harbor (`8469198`), civil/nautical/astronomical twilight backdrop bands, shaded Moon phase disc, datum cycling (`MLLW`, `MSL`, `MHW`, `NAVD88`), and `g` toggle between pixel (`ntpicture`) and terminal-cell renditions.
- **[`skydome`](./skydome)** — **Planisphere & `SKY2000` Star Dome**: stereographic overhead star chart projecting up to all 8,884 naked-eye `SKY2000` v5 stars in Planckian `B-V` color (`astro.StarRGB`), labeled USNO navigational stars, `Mercury`–`Saturn`, Sun/Moon, and 5 world observatory presets (`Stamford`, `Greenwich`, `Quito`, `Sydney`, `Tromsø`).
- **[`celnav`](./celnav)** — **Sextant Sight & Nautical Almanac Workbench**: coastal navigator's dashboard combining tide state & datum clearance, Aries GHA / LST, Solar System almanac coordinates (`GHA`, `Dec`, `Hc`, `Zn`), automatic 3-star fix triangle selection (`15°–65°` altitude band with `~120°` azimuth spread), and the full 58-star USNO navigational catalog.

## Running Natively

```sh
# From the repository root:
task run-tidechart
task run-skydome
task run-celnav
```

## Running in the Browser (WebAssembly)

```sh
# Builds web/demos/*.wasm, stages booba assets, and serves http://127.0.0.1:8018/
task web:serve
```
