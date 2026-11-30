---
title: "Finding a station"
weight: 20
---

# Finding a station

## By position

`noaa.Nearest(lat, lon)` returns the nearest station's summary and its great-circle distance in kilometers. It reads only the pack's index, so it is cheap to call.

```go
info, km, err := noaa.Nearest(39.74, -104.99) // Denver
fmt.Printf("%s %s (%s), %.0f km\n", info.ID, info.Name, info.Region, km)
```

```
9410580 NEWPORT BEACH, NEWPORT BAY ENTRANCE (CA), 1335 km
```

**It always returns a station, however far away.** Denver has no tide, and the answer above is meaningless for it. Check `km` and choose your own cut-off; a prediction describes the water at the station, not at the point you asked about. Even a nearby station can sit in a different bay or river with a different tide.

The distance is the haversine great-circle distance on a sphere of radius 6371.0088 km, Earth's mean radius: the straight path over the surface, ignoring land. Against the true ellipsoidal distance it is off by up to about 0.5%, so two stations at nearly the same distance could be ranked the other way round. `Nearest` compares the point with every station in turn, and ties go to the lower id.

Longitudes wrap correctly at the antimeridian: `noaa.Nearest(-17.0, -179.9)` finds Suva, Fiji, at 178.4°E, 218 km away. A latitude outside ±90, a longitude outside ±180 or a NaN is an error.

## By id

`noaa.Station(id)` takes NOAA's seven-digit station id, the one in the station's page address at tidesandcurrents.noaa.gov.

```go
st, err := noaa.Station("9455920") // Anchorage, AK
```

Each call returns a fresh `*tide.Station` that you may modify. A `Station` is safe for concurrent use as long as nothing changes it. An id that is not in the pack is an error: `tide: pack has no station "0000000"`.

## By listing

`noaa.Pack().Stations()` returns every station's `tide.StationInfo` (`ID`, `Name`, `Region`, `Lat`, `Lon`, `UTCOffset`, `ObservesDST`), sorted by id, without decoding any tide data. Filter it for a picker or a search box:

```go
for _, i := range noaa.Pack().Stations() {
	if i.Region == "CT" {
		fmt.Println(i.ID, i.Name)
	}
}
```

Names and regions are exactly as NOAA spells them, and NOAA is not consistent: `Stamford Harbor` beside `NORTH POINT, PIER 41, S.F.BAY`, and regions such as `CT`, `Fiji` or the empty string. Compare names case-insensitively.

## What the pack holds

The pack has 1,369 of the 1,374 harmonic stations NOAA listed on 2026-11-24: the United States and its territories, plus 23 stations NOAA serves elsewhere. It does not hold NOAA's subordinate stations (the ones defined as offsets from a reference station), stations from any other agency, or observed water levels. [`tide/noaa/SOURCE.md`](https://github.com/NimbleTerminal/ntalmanac/blob/main/tide/noaa/SOURCE.md) lists the five stations left out and the provenance of the rest.
