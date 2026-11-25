// Copyright (c) 2026 Neomantra Corp.

package tide

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"sort"
	"time"
)

// A pack is a compact binary file of stations, written by EncodePack and read
// by ParsePack. Version 1, all integers little-endian:
//
//	header  "NTTIDEPK" | u16 version | u16 nNames | u32 nStations | u16 len + source
//	names   nNames × (u8 len + name | f64 speed), constituent names shared by all stations
//	index   nStations × u32 record offset from the start of the file, ascending by id
//	record  u8 len + id | u8 len + name | u8 len + region (NOAA's state)
//	        i32 lat, i32 lon (degrees × 1e7)
//	        i16 UTC offset (minutes) | u8 flags (bit 0: ObservesDST)
//	        u16 datum mask (bit i: packDatums[i]) | i32 per set bit (millimeters)
//	        nNames-bit constituent presence bitmap, padded to whole bytes
//	        per present name: u16 amplitude (millimeters) | u16 phase (tenths of a degree)
//
// Each record ends where the next begins, and the last ends at the end of the
// file.
const (
	packMagic   = "NTTIDEPK"
	packVersion = 1

	packObservesDST = 1 << 0 // record flags bit

	packMaxLatE7      = 90 * 1e7
	packMaxLonE7      = 180 * 1e7
	packMaxUTCMinutes = 18 * 60
	packMaxSpeed      = 1000 // degrees per hour, as ParseNOAA allows
)

// packDatums are the levels a pack can hold, in datum-mask bit order.
var packDatums = [...]string{STND, MHHW, MHW, DTL, MTL, MSL, MLW, MLLW, NAVD88, LAT, HAT}

// Pack is a set of stations read from a binary pack by ParsePack. It is
// immutable and safe for concurrent use. It keeps the pack's bytes and decodes
// a station only when asked for it.
type Pack struct {
	data    []byte    // the whole pack, copied and checked by ParsePack
	source  string    // copied to each Station.Source
	names   []string  // constituent names, in presence-bitmap order
	speeds  []float64 // degrees per hour, parallel to names
	offsets []uint32  // record offsets, ascending by station id
}

// EncodePack writes stations as a pack that ParsePack reads, with source as
// the pack's Source. The output is deterministic: records are sorted by id,
// so the same stations in any order give the same bytes.
//
// Values are stored as scaled integers: datum levels and amplitudes in
// millimeters (amplitudes from 0 to 65.535 m), phases in tenths of a degree
// normalised into [0, 360), and speeds once per constituent name. A level or
// amplitude that would not decode to the same float64 is an error naming the
// station and the value, and so is a phase that is not a whole number of
// tenths of a degree. A phase on that grid outside [0, 360) is accepted and
// decodes normalised, as the same angle (365.0 as 5.0, -10.0 as 350.0). NOAA
// publishes these values to the millimeter and the tenth of a degree, within
// [0, 360), so its values survive. Two kinds of value are rounded rather than
// checked: LAT and HAT to the millimeter (NOAA's carry float32 noise, such as
// 0.62600005), and positions to 1e-7 degrees.
//
// A decoded station lists its constituents in the order their names first
// appear across the stations sorted by id. NOAA lists every station's
// constituents in one order, so its stations keep theirs.
//
// It is also an error if source is over 65,535 bytes, if two stations give
// one constituent different speeds, or if a station is nil or has an empty
// or repeated id; an id, name or region over 255 bytes; a latitude outside
// ±90 or a longitude outside ±180; a UTCOffset that is not a whole number of
// minutes within ±18 hours; a datum other than STND, MHHW, MHW, DTL, MTL,
// MSL, MLW, MLLW, NAVD88, LAT and HAT; no MSL; or a constituent that is
// repeated, not in the nodal table, or has a speed outside (0, 1000] degrees
// per hour.
func EncodePack(stations []*Station, source string) ([]byte, error) {
	if len(source) > math.MaxUint16 {
		return nil, fmt.Errorf("tide: pack source is %d bytes, over 65535", len(source))
	}
	if uint64(len(stations)) > math.MaxUint32 {
		return nil, fmt.Errorf("tide: %d stations are too many for a pack", len(stations))
	}
	sorted := append([]*Station(nil), stations...)
	for i, s := range sorted {
		if s == nil {
			return nil, fmt.Errorf("tide: station %d of %d is nil", i, len(sorted))
		}
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for i, s := range sorted {
		if s.ID == "" {
			return nil, fmt.Errorf("tide: station %q has no id", s.Name)
		}
		if i > 0 && s.ID == sorted[i-1].ID {
			return nil, fmt.Errorf("tide: station %s appears twice", s.ID)
		}
	}
	names, speeds, slot, err := packNames(sorted)
	if err != nil {
		return nil, err
	}

	b := append([]byte(nil), packMagic...)
	b = binary.LittleEndian.AppendUint16(b, packVersion)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(names))) // nodal-table names, so far fewer than 65536
	b = binary.LittleEndian.AppendUint32(b, uint32(len(sorted)))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(source)))
	b = append(b, source...)
	for i, name := range names {
		b = append(b, byte(len(name)))
		b = append(b, name...)
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(speeds[i]))
	}
	index := len(b)
	b = append(b, make([]byte, 4*len(sorted))...)
	for i, s := range sorted {
		if uint64(len(b)) > math.MaxUint32 {
			return nil, errors.New("tide: pack is over 4 GiB")
		}
		binary.LittleEndian.PutUint32(b[index+4*i:], uint32(len(b)))
		if b, err = appendRecord(b, s, slot, len(names)); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// packNames returns the constituent names of stations (sorted by id) in order
// of first appearance, with their speeds and each name's position. A name
// must be in the nodal table, appear at most once per station, and have one
// speed in range across all stations.
func packNames(stations []*Station) (names []string, speeds []float64, slot map[string]int, err error) {
	slot = make(map[string]int)
	var firstBy []string // id of the station that first gave each name's speed
	var lastIn []int     // for each name, 1 + the index of the last station listing it
	for si, s := range stations {
		for _, c := range s.Constituents {
			i, ok := slot[c.Name]
			switch {
			case ok && lastIn[i] == si+1:
				return nil, nil, nil, fmt.Errorf("tide: station %s has constituent %q twice", s.ID, c.Name)
			case ok && c.Speed != speeds[i]:
				return nil, nil, nil, fmt.Errorf("tide: constituent %q has speed %v in station %s but %v in station %s (a pack stores one speed per name)",
					c.Name, speeds[i], firstBy[i], c.Speed, s.ID)
			case !ok:
				if _, known := nodalTable[c.Name]; !known {
					return nil, nil, nil, fmt.Errorf("tide: station %s constituent %q is not in the nodal table", s.ID, c.Name)
				}
				if !(c.Speed > 0 && c.Speed <= packMaxSpeed) {
					return nil, nil, nil, fmt.Errorf("tide: station %s constituent %q has out-of-range speed %v", s.ID, c.Name, c.Speed)
				}
				i = len(names)
				slot[c.Name] = i
				names, speeds = append(names, c.Name), append(speeds, c.Speed)
				firstBy, lastIn = append(firstBy, s.ID), append(lastIn, 0)
			}
			lastIn[i] = si + 1
		}
	}
	return names, speeds, slot, nil
}

// appendRecord appends the record of s, whose constituents packNames has
// checked and placed in slot.
func appendRecord(b []byte, s *Station, slot map[string]int, nNames int) ([]byte, error) {
	for _, f := range [...]struct{ what, v string }{{"id", s.ID}, {"name", s.Name}, {"region", s.Region}} {
		if len(f.v) > math.MaxUint8 {
			return nil, fmt.Errorf("tide: station %s %s is %d bytes, over 255", s.ID, f.what, len(f.v))
		}
		b = append(b, byte(len(f.v)))
		b = append(b, f.v...)
	}
	if !(math.Abs(s.Lat) <= 90) || !(math.Abs(s.Lon) <= 180) {
		return nil, fmt.Errorf("tide: station %s has out-of-range position %v, %v", s.ID, s.Lat, s.Lon)
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(int32(math.Round(s.Lat*1e7))))
	b = binary.LittleEndian.AppendUint32(b, uint32(int32(math.Round(s.Lon*1e7))))
	if s.UTCOffset%time.Minute != 0 || s.UTCOffset < -packMaxUTCMinutes*time.Minute || s.UTCOffset > packMaxUTCMinutes*time.Minute {
		return nil, fmt.Errorf("tide: station %s UTC offset %v is not a whole number of minutes within ±18h", s.ID, s.UTCOffset)
	}
	b = binary.LittleEndian.AppendUint16(b, uint16(int16(s.UTCOffset/time.Minute)))
	var flags byte
	if s.ObservesDST {
		flags |= packObservesDST
	}
	b = append(b, flags)

	b, err := appendDatums(b, s)
	if err != nil {
		return nil, err
	}
	return appendConstituents(b, s, slot, nNames)
}

func appendDatums(b []byte, s *Station) ([]byte, error) {
	for _, name := range s.datumNames() { // sorted, so the error does not depend on map order
		if !isPackDatum(name) {
			return nil, fmt.Errorf("tide: station %s datum %q cannot be stored in a pack (want one of %v)", s.ID, name, packDatums)
		}
	}
	if _, ok := s.Datums[MSL]; !ok {
		return nil, fmt.Errorf("tide: station %s has no %q datum", s.ID, MSL)
	}
	var mask uint16
	var mm [len(packDatums)]int32
	for i, name := range packDatums {
		v, ok := s.Datums[name]
		if !ok {
			continue
		}
		n, ok := scaled(v, 1000, math.MinInt32, math.MaxInt32)
		if !ok {
			return nil, fmt.Errorf("tide: station %s datum %q %v m is out of range", s.ID, name, v)
		}
		if name != LAT && name != HAT && float64(n)/1000 != v {
			return nil, fmt.Errorf("tide: station %s datum %q %v m is not a whole number of millimeters", s.ID, name, v)
		}
		mask |= 1 << i
		mm[i] = int32(n)
	}
	b = binary.LittleEndian.AppendUint16(b, mask)
	for i, v := range mm {
		if mask&(1<<i) != 0 {
			b = binary.LittleEndian.AppendUint32(b, uint32(v))
		}
	}
	return b, nil
}

func appendConstituents(b []byte, s *Station, slot map[string]int, nNames int) ([]byte, error) {
	present := make([]byte, (nNames+7)/8)
	amps := make([]uint16, nNames)
	phases := make([]uint16, nNames)
	for _, c := range s.Constituents {
		amp, ok := scaled(c.Amplitude, 1000, 0, math.MaxUint16)
		if !ok {
			return nil, fmt.Errorf("tide: station %s constituent %q amplitude %v m is outside 0 to 65.535 m", s.ID, c.Name, c.Amplitude)
		}
		if float64(amp)/1000 != c.Amplitude {
			return nil, fmt.Errorf("tide: station %s constituent %q amplitude %v m is not a whole number of millimeters", s.ID, c.Name, c.Amplitude)
		}
		// Check the tenths before normalising them, so the check is exact:
		// math.Mod(400.3, 360) is not the float64 nearest 40.3.
		tenths, ok := scaled(c.Phase, 10, -1<<53, 1<<53)
		if !ok {
			return nil, fmt.Errorf("tide: station %s constituent %q phase %v° is out of range", s.ID, c.Name, c.Phase)
		}
		if float64(tenths)/10 != c.Phase {
			return nil, fmt.Errorf("tide: station %s constituent %q phase %v° is not a whole number of tenths of a degree", s.ID, c.Name, c.Phase)
		}
		i := slot[c.Name]
		present[i/8] |= 1 << (i % 8)
		amps[i] = uint16(amp)
		phases[i] = uint16((tenths%3600 + 3600) % 3600)
	}
	b = append(b, present...)
	for i := range amps {
		if present[i/8]&(1<<(i%8)) != 0 {
			b = binary.LittleEndian.AppendUint16(b, amps[i])
			b = binary.LittleEndian.AppendUint16(b, phases[i])
		}
	}
	return b, nil
}

func isPackDatum(name string) bool {
	for _, d := range packDatums {
		if d == name {
			return true
		}
	}
	return false
}

// scaled returns v·scale rounded to the nearest integer, or false if that is
// outside [lo, hi] or v is NaN.
func scaled(v, scale float64, lo, hi int64) (int64, bool) {
	r := math.Round(v * scale)
	if !(r >= float64(lo) && r <= float64(hi)) {
		return 0, false
	}
	return int64(r), true
}

// ParsePack reads a pack written by EncodePack. It checks the whole pack up
// front, so a truncated or corrupt pack, an unknown version, ids out of order,
// or a trailing byte is an error rather than a panic. Every station must have
// an MSL datum, and every constituent must be in the nodal table. ParsePack
// keeps a copy of data, so the caller may reuse it.
func ParsePack(data []byte) (*Pack, error) {
	p, err := parsePack(append([]byte(nil), data...))
	if err != nil {
		return nil, fmt.Errorf("tide: parse pack: %w", err)
	}
	return p, nil
}

func parsePack(data []byte) (*Pack, error) {
	r := &packReader{b: data}
	if magic := r.take(len(packMagic)); r.err == nil && string(magic) != packMagic {
		return nil, errors.New("not a tide pack (bad magic)")
	}
	if version := r.u16(); r.err == nil && version != packVersion {
		return nil, fmt.Errorf("version %d is not supported (want %d)", version, packVersion)
	}
	nNames := int(r.u16())
	nStations := r.u32()
	source := r.take(int(r.u16()))
	if r.err != nil {
		return nil, r.err
	}

	// Bound each count by the bytes left before allocating: a name takes at
	// least 10 bytes and an index entry 4.
	if nNames > r.left()/10 {
		return nil, fmt.Errorf("truncated: %d constituent names need at least %d bytes, %d left", nNames, 10*nNames, r.left())
	}
	p := &Pack{data: data, source: string(source), names: make([]string, nNames), speeds: make([]float64, nNames)}
	for i := range p.names {
		name := string(r.take(int(r.u8())))
		speed := math.Float64frombits(r.u64())
		if r.err != nil {
			return nil, r.err
		}
		if _, ok := nodalTable[name]; !ok {
			return nil, fmt.Errorf("constituent %q is not in the nodal table", name)
		}
		for _, prev := range p.names[:i] {
			if prev == name {
				return nil, fmt.Errorf("constituent %q is listed twice", name)
			}
		}
		if !(speed > 0 && speed <= packMaxSpeed) {
			return nil, fmt.Errorf("constituent %q has out-of-range speed %v", name, speed)
		}
		p.names[i], p.speeds[i] = name, speed
	}

	if uint64(nStations) > uint64(r.left()/4) {
		return nil, fmt.Errorf("truncated: %d stations need at least %d index bytes, %d left", nStations, 4*uint64(nStations), r.left())
	}
	p.offsets = make([]uint32, nStations)
	for i := range p.offsets {
		p.offsets[i] = r.u32()
	}
	var prev string
	for i, off := range p.offsets {
		if uint64(off) != uint64(r.pos) {
			return nil, fmt.Errorf("station %d has record offset %d, want %d", i, off, r.pos)
		}
		info, err := readInfo(r)
		if err != nil {
			return nil, fmt.Errorf("station %d: %w", i, err)
		}
		if i > 0 && info.ID <= prev {
			return nil, fmt.Errorf("station id %q is out of order after %q (ids must be strictly ascending)", info.ID, prev)
		}
		if err := p.readBody(r, nil); err != nil {
			return nil, fmt.Errorf("station %s: %w", info.ID, err)
		}
		prev = info.ID
	}
	if n := r.left(); n != 0 {
		return nil, fmt.Errorf("%d trailing byte(s) after the last station", n)
	}
	return p, nil
}

// Source returns the pack's source string, which each Station carries.
func (p *Pack) Source() string { return p.source }

// Len returns the number of stations in the pack.
func (p *Pack) Len() int { return len(p.offsets) }

// Stations returns every station's metadata, sorted by id, without decoding
// datums or constituents. The slice is fresh on each call.
func (p *Pack) Stations() []StationInfo {
	infos := make([]StationInfo, len(p.offsets))
	for i, off := range p.offsets {
		infos[i], _ = readInfo(&packReader{b: p.data, pos: int(off)}) // ParsePack checked every record
	}
	return infos
}

// Station decodes the station with NOAA id, with Source set to the pack's
// Source. Each call returns a fresh copy that the caller may modify. An id
// not in the pack is an error naming it.
func (p *Pack) Station(id string) (*Station, error) {
	i := sort.Search(len(p.offsets), func(i int) bool { return string(p.idAt(i)) >= id })
	if i == len(p.offsets) || string(p.idAt(i)) != id {
		return nil, fmt.Errorf("tide: pack has no station %q", id)
	}
	r := &packReader{b: p.data, pos: int(p.offsets[i])}
	info, err := readInfo(r)
	if err != nil {
		return nil, fmt.Errorf("tide: pack station %q: %w", id, err)
	}
	s := &Station{
		ID: info.ID, Name: info.Name, Region: info.Region, Lat: info.Lat, Lon: info.Lon,
		UTCOffset: info.UTCOffset, ObservesDST: info.ObservesDST, Source: p.source,
	}
	if err := p.readBody(r, s); err != nil {
		return nil, fmt.Errorf("tide: pack station %q: %w", id, err)
	}
	return s, nil
}

// earthRadiusKm is the mean Earth radius used for great-circle distances.
const earthRadiusKm = 6371.0088

// Nearest returns the station nearest to (lat, lon), in degrees, and its
// great-circle distance in kilometers (haversine, Earth radius 6371.0088 km).
// Ties go to the lower id. It scans the index and does not decode datums or
// constituents. A latitude outside ±90, a longitude outside ±180, a NaN, or an
// empty pack is an error.
func (p *Pack) Nearest(lat, lon float64) (StationInfo, float64, error) {
	if !(math.Abs(lat) <= 90) {
		return StationInfo{}, 0, fmt.Errorf("tide: latitude %v is outside ±90", lat)
	}
	if !(math.Abs(lon) <= 180) {
		return StationInfo{}, 0, fmt.Errorf("tide: longitude %v is outside ±180", lon)
	}
	if len(p.offsets) == 0 {
		return StationInfo{}, 0, errors.New("tide: pack has no stations")
	}
	best, bestKm := 0, math.Inf(1)
	for i := range p.offsets {
		slat, slon := p.positionAt(i)
		// Strictly less, so of equal distances the first, lowest id, is kept.
		if km := greatCircleKm(lat, lon, slat, slon); km < bestKm {
			best, bestKm = i, km
		}
	}
	info, err := readInfo(&packReader{b: p.data, pos: int(p.offsets[best])})
	if err != nil {
		return StationInfo{}, 0, fmt.Errorf("tide: pack station %q: %w", p.idAt(best), err)
	}
	return info, bestKm, nil
}

// positionAt returns the position of record i, in degrees, which ParsePack has
// checked. It skips the id, name and region without copying them.
func (p *Pack) positionAt(i int) (lat, lon float64) {
	pos := int(p.offsets[i])
	for range 3 {
		pos += 1 + int(p.data[pos])
	}
	lat = float64(int32(binary.LittleEndian.Uint32(p.data[pos:]))) / 1e7
	lon = float64(int32(binary.LittleEndian.Uint32(p.data[pos+4:]))) / 1e7
	return lat, lon
}

// greatCircleKm is the haversine distance between two positions in degrees.
func greatCircleKm(lat1, lon1, lat2, lon2 float64) float64 {
	const rad = math.Pi / 180
	sdlat := math.Sin((lat2 - lat1) * rad / 2)
	sdlon := math.Sin((lon2 - lon1) * rad / 2)
	h := float64(sdlat*sdlat) + float64(math.Cos(lat1*rad)*math.Cos(lat2*rad))*float64(sdlon*sdlon)
	h = math.Min(math.Max(h, 0), 1) // rounding must not push asin out of range
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(h))
}

// idAt returns the id of record i, which ParsePack has checked.
func (p *Pack) idAt(i int) []byte {
	off := int(p.offsets[i])
	return p.data[off+1 : off+1+int(p.data[off])]
}

// readInfo reads and checks the head of a record: everything before the
// datum mask.
func readInfo(r *packReader) (StationInfo, error) {
	id := r.take(int(r.u8()))
	if r.err == nil && len(id) == 0 {
		return StationInfo{}, errors.New("station has no id")
	}
	name := r.take(int(r.u8()))
	region := r.take(int(r.u8()))
	lat, lon := int32(r.u32()), int32(r.u32())
	utc := int16(r.u16())
	flags := r.u8()
	switch {
	case r.err != nil:
		return StationInfo{}, r.err
	case lat < -packMaxLatE7 || lat > packMaxLatE7 || lon < -packMaxLonE7 || lon > packMaxLonE7:
		return StationInfo{}, fmt.Errorf("station %q has out-of-range position (%d, %d) × 1e-7 degrees", id, lat, lon)
	case utc < -packMaxUTCMinutes || utc > packMaxUTCMinutes:
		return StationInfo{}, fmt.Errorf("station %q has out-of-range UTC offset %d minutes", id, utc)
	case flags&^packObservesDST != 0:
		return StationInfo{}, fmt.Errorf("station %q has unknown flags %#02x", id, flags)
	}
	return StationInfo{
		ID: string(id), Name: string(name), Region: string(region),
		Lat: float64(lat) / 1e7, Lon: float64(lon) / 1e7,
		UTCOffset:   time.Duration(utc) * time.Minute,
		ObservesDST: flags&packObservesDST != 0,
	}, nil
}

// readBody reads and checks the datums and constituents that follow a
// record's head, and stores them in s unless s is nil. Dividing the stored
// integer once (not multiplying by 0.001) gives the float64 nearest the
// decimal, which is what strconv.ParseFloat gives for NOAA's text.
func (p *Pack) readBody(r *packReader, s *Station) error {
	mask := r.u16()
	if r.err != nil {
		return r.err
	}
	if mask>>len(packDatums) != 0 {
		return fmt.Errorf("unknown datum mask bits %#04x", mask)
	}
	if s != nil {
		s.Datums = make(map[string]float64, bits.OnesCount16(mask))
	}
	hasMSL := false
	for i, name := range packDatums {
		if mask&(1<<i) == 0 {
			continue
		}
		mm := int32(r.u32())
		hasMSL = hasMSL || name == MSL
		if s != nil {
			s.Datums[name] = float64(mm) / 1000
		}
	}
	if !hasMSL {
		return fmt.Errorf("no %q datum", MSL)
	}

	present := r.take((len(p.names) + 7) / 8)
	if r.err != nil {
		return r.err
	}
	if n := len(p.names) % 8; n != 0 && present[len(present)-1]>>n != 0 {
		return errors.New("constituent bitmap has bits set past the name table")
	}
	if s != nil {
		count := 0
		for _, by := range present {
			count += bits.OnesCount8(by)
		}
		s.Constituents = make([]Constituent, 0, count)
	}
	for i, name := range p.names {
		if present[i/8]&(1<<(i%8)) == 0 {
			continue
		}
		amp, phase := r.u16(), r.u16()
		if r.err != nil {
			return r.err
		}
		if phase >= 3600 {
			return fmt.Errorf("constituent %q phase %d tenths of a degree is not below 360", name, phase)
		}
		if s != nil {
			s.Constituents = append(s.Constituents, Constituent{
				Name: name, Amplitude: float64(amp) / 1000, Phase: float64(phase) / 10, Speed: p.speeds[i],
			})
		}
	}
	return nil
}

// packReader reads a pack front to back. The first failure sticks: later
// reads return zero values and err keeps the first error.
type packReader struct {
	b   []byte
	pos int
	err error
}

func (r *packReader) left() int { return len(r.b) - r.pos }

func (r *packReader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n > r.left() {
		r.err = fmt.Errorf("truncated: want %d bytes at offset %d, %d left", n, r.pos, r.left())
		return nil
	}
	b := r.b[r.pos : r.pos+n]
	r.pos += n
	return b
}

func (r *packReader) u8() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *packReader) u16() uint16 {
	if b := r.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (r *packReader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (r *packReader) u64() uint64 {
	if b := r.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}
