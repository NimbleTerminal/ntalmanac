# Star catalog source and attribution (`sky2000.bin`)

`sky2000.bin` is a compact binary extract of all naked-eye stars (`V <= 6.50`, 8,884 entries) from
NASA Goddard Space Flight Center's **SKY2000 Master Star Catalog, Version 5**:

- **Catalog**: Myers, J. R., Sande, C. B., Miller, A. C., Warren, W. H. Jr., & Tracewell, D. A.,
  *SKY2000 Master Catalog, Version 5* (NASA Goddard Space Flight Center, Flight Dynamics Division;
  CDS/VizieR designation `V/145`, table `V/145/sky2kv5`).
- **License / status**: U.S. Federal Government work (`17 U.S.C. § 105`, public domain).
- **Navigational star numbers (`1..57`) and Polaris**: U.S. Naval Observatory, *The Nautical Almanac*
  (U.S. Government work, public domain), cross-checked against `astro/testdata/celnav-2026-06-12T1927Z.json`.
- **Retrieved**: 2026-11-22 via the Harvard-Smithsonian Center for Astrophysics VizieR mirror
  (`https://vizier.cfa.harvard.edu/viz-bin/asu-tsv`):
  - `?-source=V/145/sky2kv5&-out.max=unlimited&-out=SKY2000,ID,HD,HR,Name,RAJ2000,DEJ2000,pmRA,pmDE,Vmag,Vder,B-V,Sp&Vmag=..6.5`
    (`sha256: c359e3565d4e56b53354e9e2f6858053ed42b618f7b4fb963f6d7b011ce19d8d`)
  - `?-source=V/145/sky2kv5&-out.max=unlimited&-out=SKY2000,ID,HD,HR,Name,RAJ2000,DEJ2000,pmRA,pmDE,Vmag,Vder,B-V,Sp&Vmag=-5..0.1`
    (`sha256: 88c94091b9ae95b79ad975f77202856a77f4cd12d334420b77828dda09fc89f0`)
  - `?-source=V/145/sky2kv5&-out.max=unlimited&-out=SKY2000,ID,HD,HR,Name,RAJ2000,DEJ2000,pmRA,pmDE,Vmag,Vder,B-V,Sp&Vder=-5..6.5`
    (`sha256: ed750e8ca4846372fe89232819c7d906ab8b7b4eda3b4ba9167f3beb380e362b`)
- **Compiled binary (`sky2000.bin`)**:
  - 195,460 bytes, 8,884 stars sorted by `(round(Vmag*100), ID)`
  - `sha256: ea1b3a04f08f7a0f82605ef818033b2f416efb651f13205f6f52ae8bc2069cc0`
  - Header: `"SKY2KV5\x00"` (8 bytes) + `uint32` little-endian count (`8884`).
  - Record (22 bytes, little-endian): `ID uint32`, `RA uint32` (`[0, 360)` scaled by `2^32`),
    `Dec int32` (`[-90, 90]` scaled by `2^31 - 1`), `PMRA int16` (`μ_α* = pmRA·15000·cos(Dec)` in mas/yr),
    `PMDec int16` (`μ_δ` in mas/yr), `Vmag int16` (`0.01 mag`), `BV int16` (`0.001 mag`; missing
    observed `B-V` for 22 faint stars filled from the `SKY2000` `Sp` spectral class), `HR uint16`
    (Harvard Revised number, or `0`).
