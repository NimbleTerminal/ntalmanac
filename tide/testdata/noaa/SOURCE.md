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

# NOAA predictions for station 9455920 (Anchorage, AK)

Test oracles for the extended constituent set (120 constituents; `testdata/stations/9455920`). Public
domain, NOAA CO-OPS. Retrieved 2026-11-24 from the CO-OPS Data API, stored byte-for-byte as
downloaded. Heights are meters above MLLW; `time_zone=gmt`, so every `t` is UTC.

- `hilo-9455920-2026-06.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=9455920&datum=MLLW&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=hilo&begin_date=20260601&end_date=20260630
- `6min-9455920-2026-06-12.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=9455920&datum=MLLW&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=6&begin_date=20260612&end_date=20260614
- `hilo-9455920-2026-12.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=9455920&datum=MLLW&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=hilo&begin_date=20261201&end_date=20261231
- `hilo-9455920-2031-03.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=9455920&datum=MLLW&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=hilo&begin_date=20310301&end_date=20310331
  (the solar diurnals TK1, P1, S1, K1, RP1 and KP1 are nearly collinear within one month, and node factors barely move within one year. December 2026 is half a year from June 2026, where RP1, TK1 and S1 are reversed against K1; March 2031 is five years on, about a quarter of the nodal cycle, where the node factors have moved much of their range)

# NOAA predictions for stations 9414290 (San Francisco, CA) and 8729840 (Pensacola, FL)

Test oracles for packed stations whose tide is not semidiurnal (`tide/noaa`, `TestPackStationsMatchNOAA`).
Stamford is semidiurnal; these add one mixed and one diurnal station, each a long-established NOAA
reference station. 9414290 San Francisco is NOAA tide type `Mixed`, on the Pacific coast, and one of
NOAA's longest-running reference stations; 8729840 Pensacola is NOAA tide type `Diurnal`, on the Gulf
coast. Both tide types are as NOAA's harmonic station list gave them on 2026-11-23. Public domain, NOAA
CO-OPS. Retrieved 2026-11-24 from the CO-OPS Data API, stored byte-for-byte as downloaded. Heights
are meters above MLLW; `time_zone=gmt`, so every `t` is UTC.

- `hilo-9414290-2026-06.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=9414290&datum=MLLW&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=hilo&begin_date=20260601&end_date=20260630
- `hilo-8729840-2026-06.json`: https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8729840&datum=MLLW&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=hilo&begin_date=20260601&end_date=20260630

# Honolulu and Eugene Island, June 2026

NOAA CO-OPS Data API predictions retrieved 2026-11-28, preserved as served. Times are GMT. Honolulu, HI (1612340) uses meters above MLLW. Eugene Island, LA (8764311) has only MSL in the station pack and NOAA supplies its predictions directly in meters above MSL. Both are reference stations in NOAA’s [prediction station list](https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations.json?type=tidepredictions).

- [hilo-1612340-2026-06.json](https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=1612340&datum=MLLW&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=hilo&begin_date=20260601&end_date=20260630)
- [hilo-8764311-2026-06.json](https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8764311&datum=MSL&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=hilo&begin_date=20260601&end_date=20260630)
- [6min-8764311-2026-06.json](https://api.tidesandcurrents.noaa.gov/api/prod/datagetter?station=8764311&datum=MSL&time_zone=gmt&units=metric&format=json&application=ntalmanac&product=predictions&interval=6&begin_date=20260601&end_date=20260630)

Narragansett Pier (8454658) also has harmonic constants and only MSL in the pack. NOAA publishes subordinate predictions derived from Newport with high and low offsets. Those times and heights describe a different calculation. [NOAA prediction offsets](https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/8454658/tidepredoffsets.json)
