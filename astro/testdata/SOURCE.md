# Astronomical reference values for `astro` tests

Test oracles for `Sun`, `Moon`, `MoonPhase`, `SunEvents` and `MoonEvents`. All files come from the
U.S. Naval Observatory Astronomical Applications Department (https://aa.usno.navy.mil/data/api),
retrieved 2026-11-13 and stored byte-for-byte as downloaded. USNO data is a U.S. Government work.
Location: Stamford, CT, 41.0534° N, 73.5387° W (`coords=41.0534,-73.5387`).

## Rise, set, transit and civil twilight (`rstt-*.json`)

`https://aa.usno.navy.mil/api/rstt/oneday?date=DATE&coords=41.0534,-73.5387&tz=-5&dst=true` for

| file | why |
|---|---|
| `rstt-2026-01-10.json` | no moonrise on this local day |
| `rstt-2026-03-08.json` | DST start (23-hour day); also no moonrise |
| `rstt-2026-06-12.json` | photo-moment date |
| `rstt-2026-06-21.json` | June solstice |
| `rstt-2026-11-01.json` | DST end (25-hour day) |
| `rstt-2026-12-17.json` | no moonset on this local day |
| `rstt-2026-12-21.json` | December solstice |

Times are local, rounded to the minute, suffixed `ST` (UTC−5) or `DT` (UTC−4). The missing-moonrise and
missing-moonset dates were found in the USNO one-year moonrise/moonset table
(`https://aa.usno.navy.mil/calculated/rstt/year?ID=AA&year=2026&task=1&lat=41.0534&lon=-73.5387&label=&tz=5&tz_sign=-1`,
not pinned) and confirmed by the oneday responses above. `fracillum` in these files is an integer percent at an
instant the API does not document (it matches local noon to within 0.005 on all seven dates), so the illumination
test uses the fraction table below instead.

## Nautical and astronomical twilight (`nautical-twilight-2026.html`, `astronomical-twilight-2026.html`)

The oneday API does not report nautical or astronomical twilight. USNO's one-year tables do:

- `https://aa.usno.navy.mil/calculated/rstt/year?ID=AA&year=2026&task=3&lat=41.0534&lon=-73.5387&label=&tz=5&tz_sign=-1&submit=Get+Data` (nautical)
- `https://aa.usno.navy.mil/calculated/rstt/year?ID=AA&year=2026&task=4&lat=41.0534&lon=-73.5387&label=&tz=5&tz_sign=-1&submit=Get+Data` (astronomical)

The tables are in a `<pre>` block, in UTC−5 all year (no DST), HHMM rounded to the minute.

## Moon illumination (`moon-fraction-2026.html`)

`https://aa.usno.navy.mil/calculated/moon/fraction?year=2026&task=00&tz=0&tz_sign=-1&submit=Get+Data`:
fraction of the Moon illuminated at 0h UT on every day of 2026, two decimals.

## Moon phases (`moon-phases-2026.json`)

`https://aa.usno.navy.mil/api/moon/phases/year?year=2026`: instants (UT, to the minute) of every new moon,
first quarter, full moon and last quarter of 2026.

## Sun and Moon position at the photo moment (`celnav-2026-06-12T1927Z.json`)

`https://aa.usno.navy.mil/api/celnav?date=2026-06-12&time=19:27:00&coords=41.0534,-73.5387`
(2026-06-12 15:27 EDT). `hc` is the computed geocentric altitude of the body's center and `zn` its true azimuth.
`altitude_corrections` gives the corrections USNO applies to an observed (apparent, topocentric) altitude to reach
`hc`: `refr` (negative) and `pa` (parallax in altitude). The apparent topocentric altitude that `Sun`/`Moon` return is
therefore `hc − refr − pa`:

| body | hc | refr | pa | apparent altitude | azimuth (`zn`) |
|---|---|---|---|---|---|
| Sun | 53.429127 | −0.012412 | 0.001429 | 53.440110 | 252.684673 |
| Moon | 25.881907 | −0.035756 | 0.915194 | 25.002469 | 277.655513 |

Cross-check (not pinned, 0.1° resolution): USNO "Altitude and Azimuth of the Sun or Moon During One Day"
(`https://aa.usno.navy.mil/calculated/altaz?body=10&date=2026-06-12&intv_mag=1&lat=41.0534&lon=-73.5387&label=&tz=0&tz_sign=-1`),
whose altitudes include refraction, lists the Sun at 19:27 UT at 53.4°, 252.7°.

## Seasons and lunar events

`Seasons` is checked against Meeus's worked example 27.a and against the library's own Sun, not
against USNO: on 2026-11-25 `https://aa.usno.navy.mil/api/seasons?year=YEAR` reset every
connection. Pin its responses here and compare when it can be reached. `MoonPhases` uses `moon-phases-2026.json` above.

### Moon apsides, 2026

`moon-apsides-de440s-2026.json` records all 27 extrema of the geometric distance between Earth's center (399) and the Moon's center (301) in calendar 2026 UTC. The source is NASA/JPL's numerical DE440s ephemeris, retrieved 2026-11-28, SHA-256 `c1c7feeab882263fc493a9d5a5b2ddd71b54826cdf65d8d17a76126b260a49f2`. [JPL DE440s kernel](https://ssd.jpl.nasa.gov/ftp/eph/planets/bsp/de440s.bsp)

To reproduce, open the kernel with Skyfield 1.55, use its built-in timescale and form `moon = eph['moon'] - eph['earth']`. Run `skyfield.searchlib.find_minima` and `find_maxima` from `ts.utc(2026)` to `ts.utc(2027)` on `moon.at(t).distance().km` with a one-day search step. Merge the events in time order, format UTC with `utc_iso()` (nearest second), and round distances to 0.001 km. The Go tests use only the resulting fixture.
