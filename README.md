# nttide — Offline NOAA Harmonic Tide Prediction for Go

`nttide` (`nimbleterminal.dev/nttide`) predicts tides offline from a NOAA station's published harmonic constituents. It has zero dependencies (standard library only), no CGO, and builds for `js/wasm`.

The Stamford Harbor, CT station (8469198) ships embedded.

```sh
go get nimbleterminal.dev/nttide@latest
```

```go
st := nttide.Stamford()
off, err := st.DatumOffset("MLLW") // height of MLLW above MSL, meters
```

Status: work in progress. Station data and datums are in place; prediction, extremes, the `astro` subpackage and the CLI are coming.

NOAA data is public domain (NOAA CO-OPS); see `stations/*/SOURCE.md` for sources and retrieval dates.

## License

MIT. Copyright (c) 2026 Neomantra Corp.
