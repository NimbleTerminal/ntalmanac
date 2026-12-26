// Copyright (c) 2026 Neomantra Corp.

package astro

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Constellation is one of the 88 constellations of the International Astronomical Union.
type Constellation struct {
	Abbr string // the IAU three-letter abbreviation: "Ori", "UMa", "Oph"
	Name string // the Latin name: "Orion", "Ursa Major", "Ophiuchus"
}

// constellationNames gives the Latin name of each of the 88 IAU constellations by its abbreviation.
var constellationNames = map[string]string{
	"And": "Andromeda", "Ant": "Antlia", "Aps": "Apus", "Aqr": "Aquarius", "Aql": "Aquila",
	"Ara": "Ara", "Ari": "Aries", "Aur": "Auriga", "Boo": "Boötes", "Cae": "Caelum",
	"Cam": "Camelopardalis", "Cnc": "Cancer", "CVn": "Canes Venatici", "CMa": "Canis Major",
	"CMi": "Canis Minor", "Cap": "Capricornus", "Car": "Carina", "Cas": "Cassiopeia",
	"Cen": "Centaurus", "Cep": "Cepheus", "Cet": "Cetus", "Cha": "Chamaeleon", "Cir": "Circinus",
	"Col": "Columba", "Com": "Coma Berenices", "CrA": "Corona Australis", "CrB": "Corona Borealis",
	"Crv": "Corvus", "Crt": "Crater", "Cru": "Crux", "Cyg": "Cygnus", "Del": "Delphinus",
	"Dor": "Dorado", "Dra": "Draco", "Equ": "Equuleus", "Eri": "Eridanus", "For": "Fornax",
	"Gem": "Gemini", "Gru": "Grus", "Her": "Hercules", "Hor": "Horologium", "Hya": "Hydra",
	"Hyi": "Hydrus", "Ind": "Indus", "Lac": "Lacerta", "Leo": "Leo", "LMi": "Leo Minor",
	"Lep": "Lepus", "Lib": "Libra", "Lup": "Lupus", "Lyn": "Lynx", "Lyr": "Lyra", "Men": "Mensa",
	"Mic": "Microscopium", "Mon": "Monoceros", "Mus": "Musca", "Nor": "Norma", "Oct": "Octans",
	"Oph": "Ophiuchus", "Ori": "Orion", "Pav": "Pavo", "Peg": "Pegasus", "Per": "Perseus",
	"Phe": "Phoenix", "Pic": "Pictor", "Psc": "Pisces", "PsA": "Piscis Austrinus", "Pup": "Puppis",
	"Pyx": "Pyxis", "Ret": "Reticulum", "Sge": "Sagitta", "Sgr": "Sagittarius", "Sco": "Scorpius",
	"Scl": "Sculptor", "Sct": "Scutum", "Ser": "Serpens", "Sex": "Sextans", "Tau": "Taurus",
	"Tel": "Telescopium", "Tri": "Triangulum", "TrA": "Triangulum Australe", "Tuc": "Tucana",
	"UMa": "Ursa Major", "UMi": "Ursa Minor", "Vel": "Vela", "Vir": "Virgo", "Vol": "Volans",
	"Vul": "Vulpecula",
}

// boundaryRow is one row of Roman's table: a strip of sky at epoch B1875.0, right ascension in
// [raLow, raHigh) hours and declination at or above decLow degrees.
type boundaryRow struct {
	raLow, raHigh, decLow float64
	con                   Constellation
}

// ConstellationTable holds caller-supplied B1875 boundaries. A parsed table
// may be shared among goroutines. Its zero value, and a nil *ConstellationTable,
// have no boundaries: every lookup yields an empty Constellation.
type ConstellationTable struct {
	rows []boundaryRow
}

// ParseConstellationTable reads the four whitespace-separated columns of CDS
// VI/42 data.dat (RA bounds in hours, minimum declination in degrees, IAU
// abbreviation). Blank lines and # comments are ignored. Rows are searched in
// order of descending declination and must end in a full-width south polar cap.
func ParseConstellationTable(data []byte) (*ConstellationTable, error) {
	var rows []boundaryRow
	for i, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) != 4 {
			return nil, fmt.Errorf("astro: constellation boundary line %d: want four columns", i+1)
		}
		var v [3]float64
		for j := range v {
			n, err := strconv.ParseFloat(f[j], 64)
			if err != nil {
				return nil, fmt.Errorf("astro: constellation boundary line %d: %w", i+1, err)
			}
			v[j] = n
		}
		name, ok := constellationNames[f[3]]
		if !ok {
			return nil, fmt.Errorf("astro: constellation boundary line %d: unknown abbreviation %q", i+1, f[3])
		}
		if !(0 <= v[0] && v[0] < v[1] && v[1] <= 24 && -90 <= v[2] && v[2] <= 90) ||
			(len(rows) > 0 && v[2] > rows[len(rows)-1].decLow) {
			return nil, fmt.Errorf("astro: invalid constellation boundary coordinates or row order at line %d", i+1)
		}
		rows = append(rows, boundaryRow{v[0], v[1], v[2], Constellation{f[3], name}})
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("astro: empty constellation table")
	}
	last := rows[len(rows)-1]
	if last.raLow != 0 || last.raHigh != 24 || last.decLow != -90 {
		return nil, fmt.Errorf("astro: constellation table needs a full-width south polar cap")
	}
	return &ConstellationTable{rows: rows}, nil
}

// b1875 is the epoch of the IAU constellation boundaries, Besselian year 1875.0, as a Julian Day.
const b1875 = 2405889.25855

// precessionMatrix returns the row-major rotation from J2000.0 mean equatorial coordinates to
// the mean equator and equinox of jde (IAU 1976, Meeus eq. 21.2 and 21.4).
func precessionMatrix(jde float64) [9]float64 {
	T := (jde - 2451545) / 36525
	T2, T3 := T*T, T*T*T
	zeta := (2306.2181*T + 0.30188*T2 + 0.017998*T3) / 3600
	z := (2306.2181*T + 1.09468*T2 + 0.018203*T3) / 3600
	theta := (2004.3109*T - 0.42665*T2 - 0.041833*T3) / 3600
	cz, sz := cosd(zeta), sind(zeta)
	ct, st := cosd(theta), sind(theta)
	cZ, sZ := cosd(z), sind(z)
	return [9]float64{
		float64(cZ*ct*cz) - float64(sZ*sz), float64(-cZ*ct*sz) - float64(sZ*cz), -cZ * st,
		float64(sZ*ct*cz) + float64(cZ*sz), float64(-sZ*ct*sz) + float64(cZ*cz), -sZ * st,
		st * cz, -st * sz, ct,
	}
}

// constellationB1875 looks a B1875.0 unit vector up in Roman's table.
func (table *ConstellationTable) constellationB1875(x, y, z float64) Constellation {
	if table == nil {
		return Constellation{}
	}
	ra := norm360(math.Atan2(y, x)*rad2deg) / 15 // hours
	dec := math.Asin(math.Max(-1, math.Min(1, z))) * rad2deg
	for _, r := range table.rows {
		if dec >= r.decLow && ra >= r.raLow && ra < r.raHigh {
			return r.con
		}
	}
	return Constellation{}
}

func unitVector(ra, dec float64) (x, y, z float64) {
	return cosd(dec) * cosd(ra), cosd(dec) * sind(ra), sind(dec)
}

// transposeMulVec multiplies the transpose of row-major m (its inverse, for a rotation) by a vector.
func transposeMulVec(m [9]float64, x, y, z float64) (float64, float64, float64) {
	return float64(m[0]*x) + float64(m[3]*y) + float64(m[6]*z),
		float64(m[1]*x) + float64(m[4]*y) + float64(m[7]*z),
		float64(m[2]*x) + float64(m[5]*y) + float64(m[8]*z)
}

// ConstellationJ2000 returns the constellation that holds the J2000.0 position (ra, dec), in
// degrees. The boundaries are the IAU's (Delporte, 1930), which run along lines of right
// ascension and declination of epoch B1875.0; the position is precessed to that epoch and looked
// up in Roman's table (N. G. Roman, 1987, PASP 99, 695; CDS catalog VI/42).
func (table *ConstellationTable) ConstellationJ2000(ra, dec float64) Constellation {
	x, y, z := unitVector(ra, dec)
	return table.constellationB1875(mulMatVec(precessionMatrix(b1875), x, y, z))
}

// ConstellationOfDate is ConstellationJ2000 for a position (ra, dec) referred to the true equator
// and equinox of date at t, in degrees, which is what PlanetState.RA and Dec and StarEquatorial
// return.
func (table *ConstellationTable) ConstellationOfDate(ra, dec float64, t time.Time) Constellation {
	x, y, z := unitVector(ra, dec)
	x, y, z = transposeMulVec(j2000ToTrueMatrix(jde(julianDay(t))), x, y, z)
	return table.constellationB1875(mulMatVec(precessionMatrix(b1875), x, y, z))
}

// Constellation returns the constellation actually behind the ecliptic place e at t: the
// astronomical answer to "what sign is it in". The Sun passes through thirteen constellations in
// a year, the twelve of the zodiac and Ophiuchus, and spends from a week (Scorpius) to six weeks
// (Virgo) in each; the Moon and planets also cross corners of others, such as Cetus, Orion and
// Sextans. t must be the instant e was computed for.
func (table *ConstellationTable) Constellation(e Ecliptic, t time.Time) Constellation {
	_, eps := nutation(jde(julianDay(t)))
	ra, dec := toEquatorial(e.Longitude, e.Latitude, eps)
	return table.ConstellationOfDate(ra, dec, t)
}

// StarConstellation returns the constellation that holds star s, from its J2000.0 catalog
// position.
func (table *ConstellationTable) StarConstellation(s Star) Constellation {
	return table.ConstellationJ2000(s.RA, s.Dec)
}
