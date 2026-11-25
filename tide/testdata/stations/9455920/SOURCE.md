# Station 9455920 (Anchorage, AK)

Public domain, NOAA CO-OPS. Retrieved 2026-11-24, stored byte-for-byte as downloaded.

- `harcon.json`: https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/9455920/harcon.json?units=metric
- `datums.json`: https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/9455920/datums.json?units=metric

Datum values are meters relative to station datum (STND). Datum epoch 1983-2001. NOAA lists 120 harmonic constituents for this station: its standard 37 and 83 more, mostly shallow-water compounds. It is the test station for the extended rows of the nodal table (`tide/nodal.go`); NOAA's predictions for it are in `../../noaa` (see `SOURCE.md` there).
