---
title: "Your own stations and packs"
weight: 80
---

# Your own stations and packs

## A station outside the pack

Save three NOAA responses for the station. The first two must be metric.

```
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/harcon.json?units=metric
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/datums.json?units=metric
https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}.json
```

```go
st, err := tide.ParseNOAA(harconJSON, datumsJSON) // constituents and datums
if err != nil {
	return err
}
infos, err := tide.ParseNOAAStations(stationJSON) // name, region, position, zone
if err != nil {
	return err
}
if err := st.ApplyInfo(infos[0]); err != nil {
	return err
}
```

`ParseNOAA` rejects what it cannot predict correctly: payloads in feet, two payloads for different stations, a null amplitude, a missing mean sea level, or a constituent name it does not know. Without `ApplyInfo` the station has no position, so set `st.Lat` and `st.Lon` yourself before using them with `astro`.

## A smaller or different pack

`tide.EncodePack` writes the binary format and `tide.ParsePack` reads it. To ship only two states:

```go
var mine []*tide.Station
for _, i := range noaa.Pack().Stations() {
	if i.Region == "CT" || i.Region == "NY" {
		st, err := noaa.Station(i.ID)
		if err != nil {
			return err
		}
		mine = append(mine, st)
	}
}
data, err := tide.EncodePack(mine, noaa.Pack().Source())
```

That is 79 stations in 19,347 bytes. Do the encoding in a build step, write `data` to a file, and have the application import only `tide`:

```go
pack, err := tide.ParsePack(data) // from go:embed, a file, or bytes your app fetched
if err != nil {
	return err
}
info, km, err := pack.Nearest(lat, lon)
st, err := pack.Station(info.ID)
```

A `*tide.Pack` has the same `Station`, `Nearest` and `Stations` as the `noaa` functions, plus `Len` and `Source`. It is immutable and safe for concurrent use. `ParsePack` validates the whole pack up front, so corrupt or truncated bytes are an error, never a panic.

The library makes no network requests. A browser app that wants the pack out of its WebAssembly binary can serve the pack as a static file, fetch it with its own code, and hand the bytes to `ParsePack`.

## Rebuilding the embedded pack

`task stations:update` runs `cmd/ntstations`, which downloads every harmonic station from NOAA and rewrites `tide/noaa/stations.ntpack` and its `SOURCE.md`. It takes about 45 minutes, because it sends one request a second; NOAA blocked an earlier, unpaced version. The README's [Open Collaboration](https://github.com/NimbleTerminal/ntalmanac/blob/main/README.md#open-collaboration) section covers its flags.
