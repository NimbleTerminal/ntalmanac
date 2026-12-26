---
title: "Limits"
weight: 100
---

# Limits

- **Accuracy is measured at six stations.** Against NOAA's own predictions at Stamford CT, Anchorage AK, San Francisco CA, Pensacola FL, Honolulu HI and Eugene Island LA, high and low waters agree within a minute and 1.2 cm for the months tested. The model resolves one additional 0.17 mm low/high pair at Eugene Island. The other 1,363 stations are checked for sane output, not against NOAA. The README's [Accuracy](https://github.com/NimbleTerminal/ntalmanac/blob/main/README.md#accuracy) table has the figures.
- **A prediction is not an observation.** Wind, pressure and river flow move real water by more than the model's error, often by tens of centimeters.
- **Heights step at 00:00 UTC on 1 January.** Each year has its own constants, as in NOAA's predictions, so the curve jumps by millimeters to a few centimeters there. At a station with a weak tide, a high or low water near that instant can appear as two or three events.
- **Planets cover 1800 to 2050**, the range of the JPL elements. Sun, Moon and star positions are low-precision models, within 0.01° of USNO at Stamford at the one instant tested.
- **Two extremes less than about a minute apart** may be reported as one.
- **Tide predictions cover the years −3000 to 6999**, the span the astronomical arguments are evaluated for; an instant outside it is an error. A station's constants describe the tide of its own epoch, so a prediction centuries from it is arithmetic, not a forecast. `Extremes` takes a range of at most 100 years.
- **Equinox and solstice times are not yet checked against the Naval Observatory.** They reproduce a published method whose stated error is under a minute for 1951 to 2050. Moon phase times are checked: all 50 of 2026 are within two minutes. All 27 lunar apsides of 2026 agree with JPL DE440s within 8 min 23 s and 25.4 km.
- **Zodiac signs are conventions.** The tropical and sidereal signs are definitions, and the sidereal offsets differ between traditions and, by up to an arcminute, between published tables of one tradition. Only the constellation scheme describes the sky, and it uses the IAU's boundaries.
