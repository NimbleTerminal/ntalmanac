// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"embed"
	"encoding/binary"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// MaxCatalogMagnitude is the faintest visual magnitude in the embedded SKY2000 naked-eye catalog.
const MaxCatalogMagnitude = 6.5

// Star is one entry in the embedded NASA GSFC SKY2000 Master Catalog (Version 5).
// Coordinates and proper motions are referred to J2000.0.
type Star struct {
	SKY2000   int     // NASA SKY2000 Master Catalog ID
	HR        int     // Harvard Revised / Bright Star number (1..9110), or 0
	NavNumber int     // USNO Nautical Almanac star number (1..57), or 0 (Polaris has Name "Polaris" and NavNumber 0)
	Name      string  // Common proper name (e.g. "Sirius", "Polaris", "Vega"), or ""
	RA        float64 // J2000.0 right ascension in degrees, [0, 360)
	Dec       float64 // J2000.0 declination in degrees, [-90, 90]
	PMRA      float64 // Proper motion in right ascension μ_α* = dα/dt·cos(δ) in milliarcseconds/year
	PMDec     float64 // Proper motion in declination μ_δ in milliarcseconds/year
	Vmag      float64 // Visual magnitude V (smaller is brighter; Sirius is -1.44)
	BV        float64 // Johnson B-V color index (negative is blue-white, ~0.65 solar yellow, >1.4 orange-red)
}

//go:embed stars/sky2000.bin
var starCatalogFS embed.FS

// catalogStar pairs a decoded Star with its precomputed J2000 unit vector and tangent proper-motion
// velocity (radians per Julian year) so projecting thousands of stars uses linear algebra only.
type catalogStar struct {
	star       Star
	ux, uy, uz float64 // J2000 unit direction
	vx, vy, vz float64 // d(u)/dt in radians per Julian year
}

type hrMeta struct {
	nav  int
	name string
}

// The 57 numbered USNO Nautical Almanac navigational stars, Polaris, and prominent constellation
// stars keyed by Harvard Revised (HR) number.
var namedHR = map[int]hrMeta{
	15:   {1, "Alpheratz"},
	99:   {2, "Ankaa"},
	168:  {3, "Schedar"},
	188:  {4, "Diphda"},
	472:  {5, "Achernar"},
	617:  {6, "Hamal"},
	897:  {7, "Acamar"},
	911:  {8, "Menkar"},
	1017: {9, "Mirfak"},
	1457: {10, "Aldebaran"},
	1713: {11, "Rigel"},
	1708: {12, "Capella"},
	1790: {13, "Bellatrix"},
	1791: {14, "Elnath"},
	1903: {15, "Alnilam"},
	2061: {16, "Betelgeuse"},
	2326: {17, "Canopus"},
	2491: {18, "Sirius"},
	2618: {19, "Adhara"},
	2943: {20, "Procyon"},
	2990: {21, "Pollux"},
	3307: {22, "Avior"},
	3634: {23, "Suhail"},
	3685: {24, "Miaplacidus"},
	3748: {25, "Alphard"},
	3982: {26, "Regulus"},
	4301: {27, "Dubhe"},
	4534: {28, "Denebola"},
	4662: {29, "Gienah"},
	4730: {30, "Acrux"},
	4763: {31, "Gacrux"},
	4905: {32, "Alioth"},
	5056: {33, "Spica"},
	5191: {34, "Alkaid"},
	5267: {35, "Hadar"},
	5288: {36, "Menkent"},
	5340: {37, "Arcturus"},
	5459: {38, "Rigil Kentaurus"},
	5531: {39, "Zubenelgenubi"},
	5563: {40, "Kochab"},
	5793: {41, "Alphecca"},
	6134: {42, "Antares"},
	6217: {43, "Atria"},
	6378: {44, "Sabik"},
	6527: {45, "Shaula"},
	6556: {46, "Rasalhague"},
	6705: {47, "Eltanin"},
	6879: {48, "Kaus Australis"},
	7001: {49, "Vega"},
	7121: {50, "Nunki"},
	7557: {51, "Altair"},
	7790: {52, "Peacock"},
	7924: {53, "Deneb"},
	8308: {54, "Enif"},
	8425: {55, "Alnair"},
	8728: {56, "Fomalhaut"},
	8781: {57, "Markab"},
	424:  {0, "Polaris"},

	// Additional prominent IAU-named constellation stars (non-navigational, NavNumber 0).
	21:   {0, "Caph"},
	39:   {0, "Algenib"},
	337:  {0, "Mirach"},
	403:  {0, "Ruchbah"},
	603:  {0, "Almach"},
	681:  {0, "Mira"},
	936:  {0, "Algol"},
	1852: {0, "Mintaka"},
	1948: {0, "Alnitak"},
	2004: {0, "Saiph"},
	2693: {0, "Wezen"},
	2827: {0, "Aludra"},
	2891: {0, "Castor"},
	4057: {0, "Algieba"},
	4295: {0, "Merak"},
	4554: {0, "Phecda"},
	4660: {0, "Megrez"},
	4853: {0, "Mimosa"},
	5054: {0, "Mizar"},
	5291: {0, "Thuban"},
	5685: {0, "Zubeneschamali"},
	7417: {0, "Albireo"},
	7796: {0, "Sadr"},
	8775: {0, "Scheat"},
}

var nameAliases = map[string]string{
	"alpha centauri": "rigil kentaurus",
	"al na'ir":       "alnair",
	"al nair":        "alnair",
	"kaus":           "kaus australis",
	"becrux":         "mimosa",
}

const masToRad = deg2rad / (3600 * 1000)

var (
	catalogOnce sync.Once
	catalogAll  []catalogStar
	navStars    []Star
	byName      map[string]Star
)

func loadCatalog() {
	catalogOnce.Do(func() {
		raw, err := starCatalogFS.ReadFile("stars/sky2000.bin")
		if err != nil {
			panic("astro: read embedded sky2000.bin: " + err.Error())
		}
		const headerLen = 12
		const recLen = 22
		if len(raw) < headerLen || string(raw[:8]) != "SKY2KV5\x00" {
			panic("astro: corrupt sky2000.bin header")
		}
		n := int(binary.LittleEndian.Uint32(raw[8:12]))
		if len(raw) != headerLen+n*recLen {
			panic("astro: corrupt sky2000.bin length")
		}

		catalogAll = make([]catalogStar, n)
		byName = make(map[string]Star, len(namedHR)+len(nameAliases))
		seenHR := make(map[int]bool, len(namedHR))
		var navByNum [58]Star // index 0 is Polaris; 1..57 are numbered navigational stars

		off := headerLen
		for i := 0; i < n; i++ {
			id := int(binary.LittleEndian.Uint32(raw[off : off+4]))
			raU32 := binary.LittleEndian.Uint32(raw[off+4 : off+8])
			decI32 := int32(binary.LittleEndian.Uint32(raw[off+8 : off+12]))
			pmraI16 := int16(binary.LittleEndian.Uint16(raw[off+12 : off+14]))
			pmdeI16 := int16(binary.LittleEndian.Uint16(raw[off+14 : off+16]))
			vmagI16 := int16(binary.LittleEndian.Uint16(raw[off+16 : off+18]))
			bvI16 := int16(binary.LittleEndian.Uint16(raw[off+18 : off+20]))
			hr := int(binary.LittleEndian.Uint16(raw[off+20 : off+22]))
			off += recLen

			ra := float64(raU32) * (360.0 / 4294967296.0)
			dec := float64(decI32) * (90.0 / 2147483647.0)
			pmra := float64(pmraI16)
			pmde := float64(pmdeI16)
			vmag := float64(vmagI16) / 100.0
			bv := float64(bvI16) / 1000.0

			s := Star{
				SKY2000: id,
				HR:      hr,
				RA:      ra,
				Dec:     dec,
				PMRA:    pmra,
				PMDec:   pmde,
				Vmag:    vmag,
				BV:      bv,
			}
			// Catalog is sorted brightest-first, so the primary component claims HR metadata first.
			if hr != 0 && !seenHR[hr] {
				seenHR[hr] = true
				if meta, ok := namedHR[hr]; ok {
					s.NavNumber = meta.nav
					s.Name = meta.name
					byName[strings.ToLower(meta.name)] = s
					if meta.nav >= 1 && meta.nav <= 57 {
						navByNum[meta.nav] = s
					} else if hr == 424 {
						navByNum[0] = s
					}
				}
			}

			ca, sa := cosd(ra), sind(ra)
			cd, sd := cosd(dec), sind(dec)
			dra := pmra * masToRad
			ddec := pmde * masToRad
			catalogAll[i] = catalogStar{
				star: s,
				ux:   cd * ca,
				uy:   cd * sa,
				uz:   sd,
				vx:   float64(-sa*dra) + float64((-sd*ca)*ddec),
				vy:   float64(ca*dra) + float64((-sd*sa)*ddec),
				vz:   cd * ddec,
			}
		}

		for alias, target := range nameAliases {
			if st, ok := byName[target]; ok {
				byName[alias] = st
			}
		}

		navStars = make([]Star, 0, 58)
		for num := 1; num <= 57; num++ {
			if navByNum[num].SKY2000 != 0 {
				navStars = append(navStars, navByNum[num])
			}
		}
		if navByNum[0].SKY2000 != 0 {
			navStars = append(navStars, navByNum[0])
		}
	})
}

// Stars returns a fresh slice of all embedded SKY2000 catalog stars brighter than or equal to
// maxVmag (up to MaxCatalogMagnitude = 6.5), sorted brightest-first by visual magnitude. A maxVmag
// that is not a number selects none.
func Stars(maxVmag float64) []Star {
	loadCatalog()
	// Catalog is sorted ascending by quantized Vmag (0.01 mag). Not "Vmag > maxVmag", which is
	// false of every star when maxVmag is NaN.
	limit := sort.Search(len(catalogAll), func(i int) bool {
		return !(catalogAll[i].star.Vmag <= maxVmag)
	})
	if limit == 0 {
		return nil
	}
	out := make([]Star, limit)
	for i := 0; i < limit; i++ {
		out[i] = catalogAll[i].star
	}
	return out
}

// NavigationalStars returns a fresh slice of the 58 USNO celestial-navigation stars: the 57
// numbered Nautical Almanac stars in order 1..57 followed by Polaris.
func NavigationalStars() []Star {
	loadCatalog()
	out := make([]Star, len(navStars))
	copy(out, navStars)
	return out
}

// StarByName looks up a named star case-insensitively (covering all 58 USNO navigational stars,
// common aliases such as "Alpha Centauri" and "Al Na'ir", and major IAU constellation stars).
func StarByName(name string) (Star, bool) {
	loadCatalog()
	key := strings.ToLower(strings.TrimSpace(name))
	s, ok := byName[key]
	return s, ok
}

// starUnitFromFields computes the J2000 unit direction of s after Julian years dtYears of proper
// motion and annual stellar aberration aberr.
func starUnitFromFields(s Star, dtYears float64, aberr [3]float64) (float64, float64, float64) {
	ca, sa := cosd(s.RA), sind(s.RA)
	cd, sd := cosd(s.Dec), sind(s.Dec)
	dra := s.PMRA * masToRad * dtYears
	ddec := s.PMDec * masToRad * dtYears
	x := cd*ca + float64(-sa*dra) + float64((-sd*ca)*ddec) + aberr[0]
	y := cd*sa + float64(ca*dra) + float64((-sd*sa)*ddec) + aberr[1]
	z := sd + cd*ddec + aberr[2]
	inv := 1 / math.Sqrt(float64(x*x)+float64(y*y)+float64(z*z))
	return x * inv, y * inv, z * inv
}

// StarEquatorial returns the apparent right ascension in [0, 360), declination in [-90, 90], and
// Greenwich Hour Angle in [0, 360) of star s at t (true equator and equinox of date, including
// proper motion and annual aberration).
func StarEquatorial(s Star, t time.Time) (ra, dec, gha float64) {
	jd := julianDay(t)
	je := jde(jd)
	dtYears := (jd - 2451545) / 365.25
	aberr := annualAberrationJ2000(je)
	x0, y0, z0 := starUnitFromFields(s, dtYears, aberr)
	m := j2000ToTrueMatrix(je)
	xt, yt, zt := mulMatVec(m, x0, y0, z0)
	ra = norm360(math.Atan2(yt, xt) * rad2deg)
	dec = math.Asin(math.Max(-1, math.Min(1, zt))) * rad2deg
	gha = norm360(siderealTime(jd) - ra)
	return ra, dec, gha
}

// StarPosition returns the apparent topocentric altitude and azimuth of star s at t seen from
// (lat, lon) in degrees.
func StarPosition(s Star, t time.Time, lat, lon float64) Position {
	return NewStarFrame(t, lat, lon).Position(s)
}

// StarFrame precomputes precession, nutation, annual stellar aberration, sidereal rotation, and
// observer latitude at one instant and place so thousands of catalog stars can be projected into
// the local sky with zero heap allocations.
type StarFrame struct {
	enu     [9]float64 // J2000 equatorial unit vector -> geometric local (East, North, Up)
	aberr   [3]float64 // J2000 annual aberration vector (radians)
	dtYears float64    // Julian years since J2000.0
}

// NewStarFrame builds a StarFrame for observer (lat, lon) in degrees at instant t.
func NewStarFrame(t time.Time, lat, lon float64) StarFrame {
	jd := julianDay(t)
	je := jde(jd)
	mTrue := j2000ToTrueMatrix(je)
	lst := norm360(siderealTime(jd) + lon)

	col := func(x, y, z float64) (float64, float64, float64) {
		xt, yt, zt := mulMatVec(mTrue, x, y, z)
		return trueEquatorialToENU(xt, yt, zt, lst, lat)
	}
	e0, n0, u0 := col(1, 0, 0)
	e1, n1, u1 := col(0, 1, 0)
	e2, n2, u2 := col(0, 0, 1)
	return StarFrame{
		enu: [9]float64{
			e0, e1, e2,
			n0, n1, n2,
			u0, u1, u2,
		},
		aberr:   annualAberrationJ2000(je),
		dtYears: (jd - 2451545) / 365.25,
	}
}

func refractENU(east, north, up float64) (float64, float64, float64) {
	// Below -2° geometric altitude (sin(-2°) ≈ -0.03490), refraction is identically zero.
	if up <= -0.035 {
		return east, north, up
	}
	alt := math.Asin(math.Max(-1, math.Min(1, up))) * rad2deg
	r := refraction(alt)
	if r <= 0 {
		return east, north, up
	}
	appRad := math.Min(90, alt+r) * deg2rad
	horiz := math.Hypot(east, north)
	if horiz < 1e-12 {
		return 0, 0, 1
	}
	scale := math.Cos(appRad) / horiz
	return east * scale, north * scale, math.Sin(appRad)
}

// Direction returns the apparent unit vector (east, north, up) toward s in the observer's local
// horizon frame (x = cos(alt)·sin(az), y = cos(alt)·cos(az), z = sin(alt), including standard
// atmospheric refraction).
func (f StarFrame) Direction(s Star) (east, north, up float64) {
	x0, y0, z0 := starUnitFromFields(s, f.dtYears, f.aberr)
	e, n, u := mulMatVec(f.enu, x0, y0, z0)
	return refractENU(e, n, u)
}

// Position returns the apparent Altitude and Azimuth of s in the observer's sky.
func (f StarFrame) Position(s Star) Position {
	x0, y0, z0 := starUnitFromFields(s, f.dtYears, f.aberr)
	e, n, u := mulMatVec(f.enu, x0, y0, z0)
	alt := math.Asin(math.Max(-1, math.Min(1, u))) * rad2deg
	az := norm360(math.Atan2(e, n) * rad2deg)
	return apparent(alt, az)
}

// ForEachCatalogStar calls fn for every embedded SKY2000 star with Vmag <= maxVmag (in
// brightest-first order), passing its apparent local horizon unit vector (east, north, up). It
// allocates no memory after the one-time catalog initialization. A maxVmag that is not a number
// selects none.
func (f StarFrame) ForEachCatalogStar(maxVmag float64, fn func(s Star, east, north, up float64)) {
	loadCatalog()
	dt := f.dtYears
	ax, ay, az := f.aberr[0], f.aberr[1], f.aberr[2]
	m := f.enu
	for i := 0; i < len(catalogAll); i++ {
		cs := &catalogAll[i]
		if !(cs.star.Vmag <= maxVmag) { // also when maxVmag is NaN
			break
		}
		x := float64(cs.vx*dt) + cs.ux + ax
		y := float64(cs.vy*dt) + cs.uy + ay
		z := float64(cs.vz*dt) + cs.uz + az
		inv := 1 / math.Sqrt(float64(x*x)+float64(y*y)+float64(z*z))
		x, y, z = x*inv, y*inv, z*inv
		e := float64(m[0]*x) + float64(m[1]*y) + float64(m[2]*z)
		n := float64(m[3]*x) + float64(m[4]*y) + float64(m[5]*z)
		u := float64(m[6]*x) + float64(m[7]*y) + float64(m[8]*z)
		e, n, u = refractENU(e, n, u)
		fn(cs.star, e, n, u)
	}
}

// StarRGB converts a Johnson B-V color index to normalized linear sRGB (r, g, b in [0, 1] with
// max(r, g, b) == 1), using Ballesteros's (2012) effective-temperature relation and the CIE 1931
// Planckian locus (Kang et al. 2002).
func StarRGB(bv float64) (r, g, b float64) {
	if math.IsNaN(bv) {
		bv = 0.65
	}
	bv = math.Max(-0.4, math.Min(2.2, bv))
	// Ballesteros (2012): T_eff in Kelvin, clamped to Kang's [1667, 25000] K domain.
	t := 4600 * (1/(0.92*bv+1.7) + 1/(0.92*bv+0.62))
	t = math.Max(1667, math.Min(25000, t))

	invT := 1000 / t
	invT2 := invT * invT
	invT3 := invT2 * invT
	var xc, yc float64
	if t <= 4000 {
		xc = -0.2661239*invT3 - 0.2343589*invT2 + 0.8776956*invT + 0.179910
		if t <= 2222 {
			yc = -1.1063814*xc*xc*xc - 1.34811020*xc*xc + 2.18555832*xc - 0.20219683
		} else {
			yc = -0.9549476*xc*xc*xc - 1.37418593*xc*xc + 2.09137015*xc - 0.16748867
		}
	} else {
		xc = -3.0258469*invT3 + 2.1070379*invT2 + 0.2226347*invT + 0.240390
		yc = 3.0817580*xc*xc*xc - 5.8733867*xc*xc + 3.75112997*xc - 0.37001483
	}
	if yc <= 0 {
		return 1, 1, 1
	}
	bigX := xc / yc
	bigZ := (1 - xc - yc) / yc

	// IEC 61966-2-1 XYZ (D65) -> linear sRGB.
	r = math.Max(0, 3.2406*bigX-1.5372-0.4986*bigZ)
	g = math.Max(0, -0.9689*bigX+1.8758+0.0415*bigZ)
	b = math.Max(0, 0.0557*bigX-0.2040+1.0570*bigZ)
	m := math.Max(r, math.Max(g, b))
	if m <= 0 {
		return 1, 1, 1
	}
	return r / m, g / m, b / m
}
