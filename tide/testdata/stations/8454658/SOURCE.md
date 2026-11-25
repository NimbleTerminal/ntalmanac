# Station 8454658 (Narragansett Pier, RI)

Public domain, NOAA CO-OPS. Retrieved 2026-11-24, stored byte-for-byte as downloaded.

- `harcon.json`: https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/8454658/harcon.json?units=metric
- `datums.json`: https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/8454658/datums.json?units=metric

NOAA publishes harmonic constituents for this station but no datums: the datums payload is `"units": "meters"` with `"datums": null`, `"LAT": null` and `"HAT": null`. It is the test station for MSL-only stations, whose heights are relative to mean sea level and whose station datum is unknown (`tide.ParseNOAA` gives them `Datums` `{"MSL": 0}`). Harmonic constituents are NOAA's standard 37 (vector averaged 3 months 8-10/1987; Mm, SSa and Sa from 8452660 Newport).
