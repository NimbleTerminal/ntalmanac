# Station 9414290 (San Francisco, CA)

Public domain, NOAA CO-OPS. Retrieved 2026-11-24, stored byte-for-byte as downloaded.

- `harcon.json`: https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/9414290/harcon.json?units=metric
- `datums.json`: https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/9414290/datums.json?units=metric

Datum values are meters relative to station datum (STND). NOAA lists 37 harmonic constituents for this station. Its tide is mixed, so M1 matters more to it than to a semidiurnal station: it is one of the stations the M1 argument is measured against (`tide/m1_test.go`); NOAA's predictions for it are in `../../noaa` (see `SOURCE.md` there).
