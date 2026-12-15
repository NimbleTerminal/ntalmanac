// Copyright (c) 2026 Neomantra Corp.

// Package ntalmanac groups offline tide prediction and celestial almanac
// calculations for Go with zero external dependencies.
//
// Subpackages:
//   - [nimbleterminal.dev/ntalmanac/tide]: NOAA harmonic tide prediction, datums, and a reader for packs of stations. It embeds no station data.
//   - [nimbleterminal.dev/ntalmanac/tide/noaa]: one embedded pack of the NOAA harmonic tide stations published with usable constants, a mean sea level reference and plausible datums (tide/noaa/SOURCE.md lists those left out), looked up by id or by position. Importing it is what adds the data to a binary.
//   - [nimbleterminal.dev/ntalmanac/astro]: Sun, Moon, naked-eye planets, sidereal time, NASA GSFC SKY2000 naked-eye star catalog, rise/set and twilight events, equinoxes and solstices, lunar phase and apsis instants, and tropical, sidereal and IAU constellation zodiac lookups.
//   - [nimbleterminal.dev/ntalmanac/cmd/ntalmanac]: command-line daily tide and celestial almanac table for any station in the pack, in the system time zone.
//   - [nimbleterminal.dev/ntalmanac/cmd/ntstations]: rebuilds the pack from NOAA (task stations:update). The only code in the module that uses the network.
package ntalmanac
