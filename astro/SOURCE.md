# Planetary orbital elements source (`planets.go`)

`earthOrbit` and `planetOrbits` in `planets.go` are the Keplerian elements and centennial rates of
**Table 1** of JPL Solar System Dynamics, *Approximate Positions of the Planets*:

- **URL**: `https://ssd.jpl.nasa.gov/planets/approx_pos.html`
- **Table**: "Keplerian elements and their rates, with respect to the mean ecliptic and equinox of
  J2000, valid for the time-interval 1800 AD - 2050 AD". Rows used: Mercury, Venus, EM Bary
  (Earth/Moon barycenter, used as `earthOrbit`), Mars, Jupiter, Saturn; columns `a` (au), `e`, `I`,
  `L`, `long.peri.`, `long.node.` (degrees), each with its rate per Julian century.
- **Reference**: E. M. Standish and J. G. Williams, *Orbital Ephemerides of the Sun, Moon, and
  Planets* (1992), as cited by the page.
- **Retrieved**: 2026-11-22. All 72 numbers in `planets.go` were compared with the page again on
  2026-11-23 and match it digit for digit.
- **License / status**: public domain by the publisher's own statement. The JPL Solar System
  Dynamics FAQ (`https://ssd.jpl.nasa.gov/faq.html`, read 2026-11-23) answers "Do I need
  permission?" with: "No permissions are needed. The data provided on this site are considered
  public domain. However, use of information from this site does not imply NASA/Caltech/JPL
  endorsement." This is not a `17 U.S.C. § 105` work: JPL staff are Caltech employees, and the page
  itself says its content is from the 1992 Standish & Williams article, "published here with
  permission from the author".
- **Citation requested by JPL**: "NASA/JPL Solar System Dynamics. Data retrieved on 2026-11-22.
  Approximate Positions of the Planets. https://ssd.jpl.nasa.gov". JPL also asks that any
  modification of the data be made clear; the values here are unmodified.

The `bv` color indices in the same table are not from this source.
