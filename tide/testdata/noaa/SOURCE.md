# NOAA predictions for station 8469198 (Stamford Harbor, CT)

Test oracles for `Height` and `Extremes`. Public domain, NOAA CO-OPS. Retrieved 2026-11-13 from the
CO-OPS Data API, stored byte-for-byte as downloaded. Heights are meters above MLLW;
`time_zone=gmt`, so every `t` is UTC.

- `6min-2026-01.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8469198&datum=MLLW&time_zone=gmt&units=metric&format=json&application=nttide&product=predictions&interval=6&begin_date=20260101&end_date=20260131
- `6min-2026-06.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8469198&datum=MLLW&time_zone=gmt&units=metric&format=json&application=nttide&product=predictions&interval=6&begin_date=20260601&end_date=20260630
- `hilo-2026.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8469198&datum=MLLW&time_zone=gmt&units=metric&format=json&application=nttide&product=predictions&interval=hilo&begin_date=20260101&end_date=20261231
- `hilo-2031.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8469198&datum=MLLW&time_zone=gmt&units=metric&format=json&application=nttide&product=predictions&interval=hilo&begin_date=20310101&end_date=20311231
- `hilo-2027-01.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8469198&datum=MLLW&time_zone=gmt&units=metric&format=json&application=nttide&product=predictions&interval=hilo&begin_date=20270101&end_date=20270131
  (retrieved 2026-11-13; with the tail of `hilo-2026.json` it is the oracle for `Extremes` across the 2026/2027 year boundary)
- `hilo-2037-12-to-2038-01.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8469198&datum=MLLW&time_zone=gmt&units=metric&format=json&application=nttide&product=predictions&interval=hilo&begin_date=20371229&end_date=20380103
  (retrieved 2026-11-13; chosen because the 2037/2038 January 1 step is -13.8 mm and a high water falls three minutes before 00:00 UTC, so an extremes finder that mishandled the step could misplace or duplicate it)
