# World images for the Celestial Nav globe

Four pictures of the whole Earth in the plate carrée (equirectangular) projection: longitude
across with 180° W at the left edge, latitude down with 90° N at the top.
`examples/celnav/earth.go` embeds them and wraps the globe in the photograph or in a drawing
composed from the other three (`e` switches). They are part of the `examples` module only; the
`ntalmanac` library embeds none of them.

All four were made with `ntmaps-pyramid` from [`ntmaps`](https://nimbleterminal.dev/ntmaps), as
the `overview` output of tile pyramid jobs in `recipes/earth` of the `ntmaps` repository. That
recipe's `fetch.sh` downloads and checksums the inputs, which were retrieved on 2026-11-30 (UTC),
and its README describes the styles.

## `bluemarble.jpg`

- **Source**: NASA Earth Observatory, *Blue Marble Next Generation with Topography and
  Bathymetry*, December 2004, `world.topo.bathy.200412.3x21600x10800.jpg` (21,600 × 10,800 pixels,
  29,868,040 bytes), from
  <https://assets.science.nasa.gov/content/dam/science/esd/eo/images/bmng/bmng-topography-bathymetry/december/world.topo.bathy.200412.3x21600x10800.jpg>.
- **License / status**: NASA imagery, a U.S. Government work (`17 U.S.C. § 105`, public domain).
  Credit: NASA Earth Observatory.
- **What it shows**: a cloud-free composite for December, so the northern continents are under
  snow whatever date the demo is showing.
- **Processing**: the `bluemarble.json` job's `bluemarble.overview.jpg`: resampled to
  2,048 × 1,024 and encoded as JPEG at quality 85. At `ntmaps` commit `444d26a` the recipe
  reproduces it byte for byte.
- **File**: 343,820 bytes, `sha256: b2e9e968459ba7c4580861771d79dd541e12fb5d66ea9c64251df3348c362142`.

## `toon-day.png`, `toon-dusk.png`, `toon-lights.png`

The drawn ("toon") Earth, each 1,024 × 512 pixels: its surface in a day palette and in a dusk
palette, and city lights on a transparent background. The demo lays the day palette where the
Sun is up at the moment shown, the dusk palette, darkened, where it is down, and the lights on
the night side only.

- **Source**: [Natural Earth](https://www.naturalearthdata.com) vectors at 1:110m, 1:50m and
  1:10m.
- **License / status**: public domain. Made with Natural Earth.
- **Processing**: the `overview` output of the `toon-day`, `toon-dusk` and `toon-lights` jobs,
  with `overview` set to 1,024 by 512 and nothing else changed, baked by `ntmaps-pyramid` at
  `ntmaps` commit `75ad2e0`. They are copies of the three pictures in `examples/globeview/earth`
  of the `ntmaps` repository, whose `SOURCE.md` records the same.

| File | Bytes | SHA-256 |
| --- | --- | --- |
| `toon-day.png` | 260,549 | `0ec8ee2bd0cee6fc1f9fecefa6b01d6ce3a9451a270172e5866fc87df0cd0853` |
| `toon-dusk.png` | 216,937 | `843bbc3094128da19441b478bf6c01235d6a967e28cd886ba67a6964957428a5` |
| `toon-lights.png` | 40,248 | `f72a03542a9d205681d5286e9e90b9632506f3d94f25e4ae27a1a207e1962ef4` |
