---
title: "Sun, Moon and twilight"
weight: 60
---

# Sun, Moon and twilight

Package `astro` needs only an instant and a position. It does not use a tide station, though `st.Lat` and `st.Lon` are a convenient position.

## Where they are

```go
sun := astro.Sun(t, lat, lon)
moon := astro.Moon(t, lat, lon)
fmt.Printf("Sun  alt %.1f° az %.1f°\n", sun.Altitude, sun.Azimuth)
fmt.Printf("Moon alt %.1f° az %.1f°\n", moon.Altitude, moon.Azimuth)
```

```
Sun  alt 53.5° az 252.7°
Moon alt 25.0° az 277.7°
```

`Altitude` is degrees above the horizon, with atmospheric refraction included, and is negative when the body is down. `Azimuth` is degrees clockwise from true north: 90 is east, 180 south, 270 west.

## Rise, set and twilight

`SunEvents` and `MoonEvents` take a day, the zone that defines that day, and a position:

```go
ev := astro.SunEvents(day, loc, lat, lon)
```

The day is the calendar date of `day` in `loc`, whatever time of day it carries. `astro.LocalDay` returns that day's two ends; see [Time zones and days]({{< relref "time" >}}).

| Field | Meaning |
| --- | --- |
| `Rise`, `Set` | Upper limb on the horizon. Valid only when `HasRise`, `HasSet` are true |
| `Noon` | The Sun's highest point of the day |
| `CivilDawn`, `CivilDusk` | Sun 6° below the horizon: enough light to work outdoors |
| `NauticalDawn`, `NauticalDusk` | 12° below: the horizon is still visible at sea |
| `AstroDawn`, `AstroDusk` | 18° below: the sky is fully dark |

**An event that does not happen is the zero `time.Time`.** At Longyearbyen on 21 June the Sun neither rises nor sets, so `HasRise` and `HasSet` are false. Twilight fields have no flag: test them with `IsZero()`. At Stamford on 12 June astronomical dusk exists, at 22:34; at Edinburgh that night neither nautical nor astronomical dusk does. The Moon skips a rise or a set about once a month at any latitude (13 days without a moonrise at Stamford in 2026), so always check `MoonTimes.HasRise` and `HasSet`.

## Phase

```go
p := astro.MoonPhase(t)
fmt.Printf("%s, %.0f%% lit, %.1f days old\n", p.Name, p.Illumination*100, p.AgeDays)
```

```
waning crescent, 8% lit, 26.8 days old
```

`Name` is one of eight names; the four primary ones (`new moon`, `first quarter`, `full moon`, `last quarter`) apply for about twelve hours either side of the exact phase. `Waxing` says which way it is going. The phase changes through a day, so pick the instant deliberately; local noon is a good choice for a daily summary.
