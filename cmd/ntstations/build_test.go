// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"nimbleterminal.dev/ntalmanac/tide"
)

func TestMain(m *testing.M) {
	retryDelay = time.Millisecond // keep the retry tests fast
	os.Exit(m.Run())
}

const (
	stamfordID  = "8469198"
	stamfordDir = "../../tide/testdata/stations/8469198" // Stamford's real NOAA payloads
	// Narragansett Pier's real NOAA payloads: constants, but no datums.
	narragansettDir = "../../tide/testdata/stations/8454658"
	// apiPath is the fake mdapi root, so the tests also check that every URL
	// is built under base rather than at the host root.
	apiPath = "/mdapi/prod/webapi"
)

// fakeStation is one station the fake NOAA serves: its entry in the station
// list and its three payloads.
type fakeStation struct {
	id                      string
	entry                   []byte // stations.json?type=harcon entry
	harcon, datums, station []byte
}

// stamfordAs returns Stamford's real payloads relabelled as station id. The id
// is replaced everywhere it appears: the list entry and the self URLs.
func stamfordAs(t *testing.T, id string) fakeStation {
	t.Helper()
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(stamfordDir, name))
		if err != nil {
			t.Fatal(err)
		}
		return bytes.ReplaceAll(b, []byte(stamfordID), []byte(id))
	}
	st := fakeStation{id: id, harcon: read("harcon.json"), datums: read("datums.json"), station: read("station.json")}
	var meta struct {
		Stations []json.RawMessage `json:"stations"`
	}
	if err := json.Unmarshal(st.station, &meta); err != nil || len(meta.Stations) != 1 {
		t.Fatalf("station.json: %d stations, %v", len(meta.Stations), err)
	}
	st.entry = meta.Stations[0]
	return st
}

// editJSON decodes the JSON object b, applies edit and encodes it again.
func editJSON(t *testing.T, b []byte, edit func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// setDatum sets the value of the named level in a decoded datums payload.
func setDatum(m map[string]any, name string, v float64) {
	for _, d := range m["datums"].([]any) {
		if d := d.(map[string]any); d["name"] == name {
			d["value"] = v
		}
	}
}

// setFirstAmplitude sets the amplitude of the first constituent in a decoded
// harcon payload; nil gives JSON null.
func setFirstAmplitude(m map[string]any, v any) {
	m["HarmonicConstituents"].([]any)[0].(map[string]any)["amplitude"] = v
}

// setAmplitudes sets every amplitude in a decoded harcon payload to 0, then
// the first constituent's (M2's) to first.
func setAmplitudes(m map[string]any, first float64) {
	for _, c := range m["HarmonicConstituents"].([]any) {
		c.(map[string]any)["amplitude"] = 0.0
	}
	setFirstAmplitude(m, first)
}

// threeStations is the list TestBuild serves: Stamford as NOAA publishes it;
// a copy as 1778000 in Samoa with Apia's published figures (MSL at station
// datum, MLLW 1.61 m below it, LAT -0.684, HAT 0.705, amplitudes summing to
// 0.821 m, no MLW, MHW or MHHW), so MLLW is further from MSL than the tide
// reaches; and a copy as 9999999 with a null amplitude.
func threeStations(t *testing.T) []fakeStation {
	t.Helper()
	apia := stamfordAs(t, "1778000")
	apia.entry = editJSON(t, apia.entry, func(m map[string]any) { m["name"], m["state"] = "Apia", "Samoa" })
	apia.harcon = editJSON(t, apia.harcon, func(m map[string]any) { setAmplitudes(m, 0.821) })
	apia.datums = editJSON(t, apia.datums, func(m map[string]any) {
		setDatum(m, tide.MSL, 0)
		setDatum(m, tide.MLLW, -1.61)
		for _, d := range m["datums"].([]any) {
			if d := d.(map[string]any); d["name"] == tide.MLW || d["name"] == tide.MHW || d["name"] == tide.MHHW {
				d["value"] = nil
			}
		}
		m["LAT"], m["HAT"] = -0.684, 0.705
	})
	null := stamfordAs(t, "9999999")
	null.entry = editJSON(t, null.entry, func(m map[string]any) { m["name"] = "Null Amplitude" })
	null.harcon = editJSON(t, null.harcon, func(m map[string]any) { setFirstAmplitude(m, nil) })
	return []fakeStation{stamfordAs(t, stamfordID), apia, null}
}

// fakeNOAA serves the mdapi URLs that build fetches and records what it saw.
type fakeNOAA struct {
	srv  *httptest.Server
	base string // mdapi root URL to pass to build

	mu          sync.Mutex
	bodies      map[string][]byte            // by request URI; a missing one is a 404
	statuses    map[string][]int             // by request URI: statuses to answer, in order, before the body
	headers     map[string]map[string]string // by request URI: headers sent with those statuses
	hits        map[string]int               // requests by URI
	agents      map[string]int               // requests by User-Agent
	inFlight    int
	maxInFlight int
	delay       time.Duration // each request is held this long, so overlapping requests show
	arrivals    []time.Time   // when each request arrived, in order
}

func newFakeNOAA(t *testing.T, stations []fakeStation) *fakeNOAA {
	t.Helper()
	f := &fakeNOAA{
		bodies: map[string][]byte{}, statuses: map[string][]int{}, headers: map[string]map[string]string{},
		hits: map[string]int{}, agents: map[string]int{},
	}
	list := struct {
		Count    int               `json:"count"`
		Units    any               `json:"units"`
		Stations []json.RawMessage `json:"stations"`
	}{Count: len(stations)}
	for _, st := range stations {
		list.Stations = append(list.Stations, st.entry)
		if st.id == "" {
			continue
		}
		f.bodies[apiPath+"/stations/"+st.id+"/harcon.json?units=metric"] = st.harcon
		f.bodies[apiPath+"/stations/"+st.id+"/datums.json?units=metric"] = st.datums
		f.bodies[apiPath+"/stations/"+st.id+".json"] = st.station
	}
	b, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	f.bodies[apiPath+"/stations.json?type=harcon"] = b
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	f.base = f.srv.URL + apiPath
	return f
}

func (f *fakeNOAA) serve(w http.ResponseWriter, r *http.Request) {
	uri := r.URL.RequestURI()
	f.mu.Lock()
	f.arrivals = append(f.arrivals, time.Now())
	f.inFlight++
	f.maxInFlight = max(f.maxInFlight, f.inFlight)
	f.agents[r.UserAgent()]++
	f.hits[uri]++
	status := http.StatusOK
	if s := f.statuses[uri]; f.hits[uri] <= len(s) {
		status = s[f.hits[uri]-1]
	}
	body, ok := f.bodies[uri]
	header := f.headers[uri]
	delay := f.delay
	f.mu.Unlock()

	time.Sleep(delay)
	// Leave before answering: the client cannot send its next request until
	// it has this answer, so a request is never counted after it is done.
	f.mu.Lock()
	f.inFlight--
	f.mu.Unlock()

	switch {
	case status != http.StatusOK:
		for k, v := range header {
			w.Header().Set(k, v)
		}
		http.Error(w, http.StatusText(status), status)
	case !ok:
		http.NotFound(w, r)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}
}

// url returns the full URL of a request URI.
func (f *fakeNOAA) url(uri string) string { return f.srv.URL + uri }

// swapBodies serves bodies from now on (nil: every URL answers 404), forgets
// the requests seen so far, and returns the bodies served until now.
func (f *fakeNOAA) swapBodies(bodies map[string][]byte) map[string][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	old := f.bodies
	f.bodies, f.hits, f.arrivals = bodies, map[string]int{}, nil
	return old
}

// requests returns how many requests the server has seen.
func (f *fakeNOAA) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.arrivals)
}

func skippedIDs(r *result) []string {
	ids := make([]string, len(r.Skipped))
	for i, s := range r.Skipped {
		ids[i] = s.ID
	}
	return ids
}

func TestBuild(t *testing.T) {
	stations := threeStations(t)
	f := newFakeNOAA(t, stations)
	r, err := build(context.Background(), f.srv.Client(), f.base, []string{stamfordID}, options{})
	if err != nil {
		t.Fatal(err)
	}

	if len(r.Stations) != 1 {
		t.Fatalf("packed %d stations, want 1 (skipped %+v)", len(r.Stations), r.Skipped)
	}
	s := r.Stations[0]
	if s.ID != stamfordID || s.Name != "Stamford Harbor" || s.Region != "CT" ||
		s.UTCOffset != -5*time.Hour || !s.ObservesDST || s.Lat != 41.0383 || s.Lon != -73.5467 {
		t.Errorf("station metadata = %s %q %q %v DST=%v (%v, %v), want 8469198 \"Stamford Harbor\" \"CT\" -5h DST=true (41.0383, -73.5467)",
			s.ID, s.Name, s.Region, s.UTCOffset, s.ObservesDST, s.Lat, s.Lon)
	}
	if len(s.Constituents) != 37 || s.Datums[tide.MSL] != 3.175 {
		t.Errorf("station has %d constituents and MSL %v, want 37 and 3.175", len(s.Constituents), s.Datums[tide.MSL])
	}

	want := []struct{ id, name, state, reason string }{
		{"1778000", "Apia", "Samoa", "datum MLLW is 1.610 m from MSL, more than 1.5 × the 0.821 m sum of amplitudes"},
		{"9999999", "Null Amplitude", "CT", "null or missing amplitude"},
	}
	if len(r.Skipped) != len(want) {
		t.Fatalf("skipped %+v, want %d", r.Skipped, len(want))
	}
	for i, w := range want {
		got := r.Skipped[i]
		if got.ID != w.id || got.Name != w.name || got.State != w.state || !strings.Contains(got.Reason, w.reason) {
			t.Errorf("skipped[%d] = %+v, want %s %q %q with a reason mentioning %q", i, got, w.id, w.name, w.state, w.reason)
		}
	}

	wantRaw := map[string][]byte{
		"8469198/harcon.json":  stations[0].harcon,
		"8469198/datums.json":  stations[0].datums,
		"8469198/station.json": stations[0].station,
	}
	if !reflect.DeepEqual(r.Raw, wantRaw) {
		keys := make([]string, 0, len(r.Raw))
		for k := range r.Raw {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Errorf("Raw has %v, want Stamford's three files as served", keys)
	}
}

// TestBuildListEntries checks that a station the list itself makes unusable,
// or that a pack cannot store, is skipped and the rest are built.
func TestBuildListEntries(t *testing.T) {
	noZone := stamfordAs(t, "8000001")
	noZone.entry = editJSON(t, noZone.entry, func(m map[string]any) { m["timezonecorr"] = nil })
	subMillimeter := stamfordAs(t, "8000002")
	subMillimeter.harcon = editJSON(t, subMillimeter.harcon, func(m map[string]any) { setFirstAmplitude(m, 1.1165) })
	partner := stamfordAs(t, "8000003")
	partner.entry = editJSON(t, partner.entry, func(m map[string]any) { m["affiliations"] = "NWLON" })
	noID := fakeStation{entry: []byte(`{"name":"No Id","lat":1,"lng":2,"timezonecorr":0}`)}
	stamford := stamfordAs(t, stamfordID)
	f := newFakeNOAA(t, []fakeStation{stamford, noZone, subMillimeter, partner, noID, stamford})

	r, err := build(context.Background(), f.srv.Client(), f.base, nil, options{})
	if err != nil {
		t.Fatal(err)
	}
	var packed []string
	for _, s := range r.Stations {
		packed = append(packed, s.ID)
	}
	if want := []string{"8000003", stamfordID}; !reflect.DeepEqual(packed, want) {
		t.Errorf("packed %v, want %v", packed, want)
	}
	want := []struct{ id, reason string }{
		{"", "list entry 4 has no id"},
		{"8000001", "timezonecorr"},
		{"8000002", "not a whole number of millimeters"},
		{stamfordID, "listed more than once"},
	}
	if len(r.Skipped) != len(want) {
		t.Fatalf("skipped %+v, want ids %v", r.Skipped, want)
	}
	for i, w := range want {
		if got := r.Skipped[i]; got.ID != w.id || !strings.Contains(got.Reason, w.reason) {
			t.Errorf("skipped[%d] = %+v, want id %q with a reason mentioning %q", i, got, w.id, w.reason)
		}
	}
	if got := r.Affiliations["8000003"]; got != "NWLON" {
		t.Errorf("Affiliations[8000003] = %q, want NWLON", got)
	}
	if len(r.Raw) != 0 {
		t.Errorf("Raw has %d files, want none: keepRaw named no station", len(r.Raw))
	}
	if n := f.hits[apiPath+"/stations/8000001/harcon.json?units=metric"]; n != 0 {
		t.Errorf("fetched the harcon of a station the list made unusable %d times, want 0", n)
	}
}

// TestBuildMSLOnly checks that a station whose datums payload is all nulls, as
// NOAA serves Narragansett Pier's, is packed with MSL as its only level and
// listed as such in SOURCE.md, and that one with levels but no MSL is skipped.
func TestBuildMSLOnly(t *testing.T) {
	narragansett := fakeStation{
		id:     "8454658",
		entry:  []byte(`{"id":"8454658","name":"NARRAGANSETT PIER","state":"RI","lat":41.4217,"lng":-71.455,"timezonecorr":-5,"observedst":true}`),
		harcon: readFile(t, filepath.Join(narragansettDir, "harcon.json")),
		datums: readFile(t, filepath.Join(narragansettDir, "datums.json")),
	}
	noMSL := stamfordAs(t, "8000004")
	noMSL.datums = editJSON(t, noMSL.datums, func(m map[string]any) {
		var kept []any
		for _, d := range m["datums"].([]any) {
			if n := d.(map[string]any)["name"]; n == tide.STND || n == tide.MHHW || n == tide.MHW {
				kept = append(kept, d)
			}
		}
		m["datums"] = kept
	})
	f := newFakeNOAA(t, []fakeStation{stamfordAs(t, stamfordID), narragansett, noMSL})
	r, err := build(context.Background(), f.srv.Client(), f.base, nil, options{})
	if err != nil {
		t.Fatal(err)
	}

	var packed []string
	for _, s := range r.Stations {
		packed = append(packed, s.ID)
	}
	if want := []string{"8454658", stamfordID}; !reflect.DeepEqual(packed, want) {
		t.Fatalf("packed %v, want %v (skipped %+v)", packed, want, r.Skipped)
	}
	if s := r.Stations[0]; !reflect.DeepEqual(s.Datums, map[string]float64{tide.MSL: 0}) || s.Name != "NARRAGANSETT PIER" || s.Region != "RI" {
		t.Errorf("station 8454658 = %q %q with datums %v, want NARRAGANSETT PIER, RI, with MSL 0 only", s.Name, s.Region, s.Datums)
	}
	if len(r.Skipped) != 1 || r.Skipped[0].ID != "8000004" || !strings.Contains(r.Skipped[0].Reason, `no "MSL" datum`) {
		t.Errorf("skipped %+v, want only 8000004 for having no MSL", r.Skipped)
	}

	md := sourceMarkdown(r, "base", time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC), "sha")
	for _, want := range []string{
		"- Packed: 2\n  - MSL-only (no published datums): 1\n- Skipped: 1\n",
		"## Stations without published datums\n",
		"| ID | Name | State |\n|---|---|---|\n| 8454658 | NARRAGANSETT PIER | RI |\n\n## Skipped stations\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("SOURCE.md lacks %q\n%s", want, md)
		}
	}
}

func TestBuildFetchFailure(t *testing.T) {
	datums := apiPath + "/stations/1778000/datums.json?units=metric"
	list := apiPath + "/stations.json?type=harcon"
	for _, tc := range []struct {
		name, uri string
		body      string // "" removes the URL, so it answers 404
	}{
		{"datums error body", datums, `{"error":{"message":"x"}}`},
		{"datums HTML", datums, "<html><body>Service temporarily unavailable</body></html>"},
		{"datums JSON null", datums, "null"},
		{"datums 404", datums, ""},
		{"list error body", list, `{"error":{"message":"x"}}`},
		{"list empty", list, `{"count":0,"units":null,"stations":[]}`},
		{"list not a station list", list, `{"count":3,"units":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeNOAA(t, threeStations(t))
			if tc.body == "" {
				delete(f.bodies, tc.uri)
			} else {
				f.bodies[tc.uri] = []byte(tc.body)
			}
			r, err := build(context.Background(), f.srv.Client(), f.base, nil, options{})
			if err == nil {
				t.Fatalf("build succeeded with %d stations packed and %d skipped, want an error", len(r.Stations), len(r.Skipped))
			}
			if !strings.Contains(err.Error(), f.url(tc.uri)) {
				t.Errorf("error %q does not name the URL %s", err, f.url(tc.uri))
			}
		})
	}
}

func TestBuildRetries(t *testing.T) {
	uri := apiPath + "/stations/8469198/datums.json?units=metric"
	for _, tc := range []struct {
		name     string
		statuses []int
		ok       bool
		hits     int
	}{
		{"503 twice then OK", []int{503, 503}, true, 3},
		{"503 three times", []int{503, 503, 503}, false, 3},
		{"429 then 500 then OK", []int{429, 500}, true, 3},
		{"404 is not retried", []int{404}, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeNOAA(t, []fakeStation{stamfordAs(t, stamfordID)})
			f.statuses[uri] = tc.statuses
			r, err := build(context.Background(), f.srv.Client(), f.base, nil, options{})
			if tc.ok {
				if err != nil {
					t.Fatal(err)
				}
				if len(r.Stations) != 1 {
					t.Errorf("packed %d stations, want 1", len(r.Stations))
				}
			} else {
				if err == nil {
					t.Fatal("build succeeded, want an error")
				}
				if want := f.url(uri); !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name the URL %s", err, want)
				}
			}
			if got := f.hits[uri]; got != tc.hits {
				t.Errorf("server saw %d requests for the URL, want %d", got, tc.hits)
			}
		})
	}
}

func TestBuildUserAgentAndConcurrency(t *testing.T) {
	var stations []fakeStation
	for i := 0; i < 20; i++ {
		stations = append(stations, stamfordAs(t, fmt.Sprintf("80000%02d", i)))
	}
	f := newFakeNOAA(t, stations)
	f.delay = 5 * time.Millisecond
	r, err := build(context.Background(), f.srv.Client(), f.base, nil, options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Stations) != 20 {
		t.Errorf("packed %d stations, want 20 (skipped %+v)", len(r.Stations), r.Skipped)
	}
	if want := map[string]int{"ntstations": 41}; !reflect.DeepEqual(f.agents, want) {
		t.Errorf("requests by User-Agent = %v, want %v", f.agents, want)
	}
	if f.maxInFlight > 4 {
		t.Errorf("server saw %d requests in flight, want at most 4", f.maxInFlight)
	}
	if f.maxInFlight < 2 {
		t.Errorf("server saw at most %d request in flight; the bound of 4 went untested", f.maxInFlight)
	}
}

func TestBuildPacing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		interval time.Duration
	}{
		{"20ms", 20 * time.Millisecond},
		{"none", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stations []fakeStation
			for i := 0; i < 4; i++ {
				stations = append(stations, stamfordAs(t, fmt.Sprintf("80000%02d", i)))
			}
			f := newFakeNOAA(t, stations)
			f.statuses[apiPath+"/stations/8000000/datums.json?units=metric"] = []int{503} // a retry is paced too
			if _, err := build(context.Background(), f.srv.Client(), f.base, nil, options{Interval: tc.interval}); err != nil {
				t.Fatal(err)
			}
			if len(f.arrivals) < 8 {
				t.Fatalf("server saw %d requests, want at least 8", len(f.arrivals))
			}
			closest := time.Duration(1<<63 - 1)
			for i := 1; i < len(f.arrivals); i++ {
				closest = min(closest, f.arrivals[i].Sub(f.arrivals[i-1]))
			}
			const about = 15 * time.Millisecond
			switch {
			case tc.interval > 0 && closest < about:
				t.Errorf("two of %d requests arrived %v apart, want at least about %v (interval %v)", len(f.arrivals), closest, about, tc.interval)
			case tc.interval == 0 && closest >= about:
				t.Errorf("the closest of %d requests arrived %v apart; with no interval, want them unpaced", len(f.arrivals), closest)
			}
		})
	}
}

// sameBuild fails unless a and b give the same pack and SOURCE.md.
func sameBuild(t *testing.T, a, b *result) {
	t.Helper()
	pa, err := tide.EncodePack(a.Stations, "test")
	if err != nil {
		t.Fatal(err)
	}
	pb, err := tide.EncodePack(b.Stations, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pa, pb) {
		t.Error("the packs differ")
	}
	retrieved := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	if ma, mb := sourceMarkdown(a, "base", retrieved, "sha"), sourceMarkdown(b, "base", retrieved, "sha"); ma != mb {
		t.Errorf("SOURCE.md differs:\n%s\n---\n%s", ma, mb)
	}
	if !reflect.DeepEqual(a.Raw, b.Raw) {
		t.Error("Raw differs")
	}
}

func TestBuildCache(t *testing.T) {
	ctx := context.Background()
	stations := threeStations(t)
	keep := []string{stamfordID}

	t.Run("failed responses are not cached", func(t *testing.T) {
		f := newFakeNOAA(t, stations)
		bad := apiPath + "/stations/1778000/datums.json?units=metric"
		f.bodies[bad] = []byte(`{"error":{"message":"x"}}`)
		dir := t.TempDir()
		if _, err := build(ctx, f.srv.Client(), f.base, keep, options{Cache: dir}); err == nil {
			t.Fatal("build succeeded, want an error")
		}
		if _, err := os.Stat(cacheFile(dir, f.url(bad))); !os.IsNotExist(err) {
			t.Errorf("the error response was cached (stat: %v)", err)
		}
	})

	f := newFakeNOAA(t, stations)
	dir := t.TempDir()
	first, err := build(ctx, f.srv.Client(), f.base, keep, options{Cache: dir})
	if err != nil {
		t.Fatal(err)
	}
	if first.Responses != 8 || first.FromCache != 0 {
		t.Errorf("first build used %d responses, %d from the cache; want 8, 0", first.Responses, first.FromCache)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") || strings.HasPrefix(e.Name(), ".") {
			t.Errorf("cache holds %q, want only <sha256>.json files", e.Name())
		}
	}
	if len(entries) != 8 {
		t.Errorf("cache holds %d files, want one per response, 8", len(entries))
	}
	harcon := apiPath + "/stations/8469198/harcon.json?units=metric"
	if got := readFile(t, cacheFile(dir, f.url(harcon))); !bytes.Equal(got, stations[0].harcon) {
		t.Error("the cached harcon differs from what was served")
	}

	served := f.swapBodies(nil) // from now on every request fails
	second, err := build(ctx, f.srv.Client(), f.base, keep, options{Cache: dir})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.requests(); n != 0 {
		t.Errorf("second build made %d requests, want none", n)
	}
	if second.Responses != 8 || second.FromCache != 8 {
		t.Errorf("second build used %d responses, %d from the cache; want 8, 8", second.Responses, second.FromCache)
	}
	sameBuild(t, first, second)

	// A corrupt or unreadable cache file is a miss: fetched again and replaced.
	f.swapBodies(served)
	misses := map[string]bool{
		apiPath + "/stations/8469198/datums.json?units=metric": true,
		apiPath + "/stations/1778000/harcon.json?units=metric": true,
	}
	if err := os.WriteFile(cacheFile(dir, f.url(apiPath+"/stations/8469198/datums.json?units=metric")), []byte(`{"units":"met`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile(dir, f.url(apiPath+"/stations/1778000/harcon.json?units=metric")), []byte(`{"error":{"message":"x"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	unreadable := apiPath + "/stations/9999999/harcon.json?units=metric"
	if err := os.Chmod(cacheFile(dir, f.url(unreadable)), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(cacheFile(dir, f.url(unreadable))); err != nil {
		misses[unreadable] = true
	} else {
		t.Log("cannot make a file unreadable here (Windows or root); checking only corrupt files")
		if err := os.Chmod(cacheFile(dir, f.url(unreadable)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	third, err := build(ctx, f.srv.Client(), f.base, keep, options{Cache: dir})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.requests(); n != len(misses) {
		t.Errorf("third build made %d requests (%v), want %d, one per bad cache file", n, f.hits, len(misses))
	}
	for uri := range misses {
		if f.hits[uri] != 1 {
			t.Errorf("third build fetched %s %d times, want 1", uri, f.hits[uri])
		}
		if got := readFile(t, cacheFile(dir, f.url(uri))); !bytes.Equal(got, served[uri]) {
			t.Errorf("the cache file for %s was not replaced with what was served", uri)
		}
	}
	if third.FromCache != 8-len(misses) {
		t.Errorf("third build read %d responses from the cache, want %d", third.FromCache, 8-len(misses))
	}
	sameBuild(t, first, third)
}

func TestBuildRefused(t *testing.T) {
	uri := apiPath + "/stations/8469198/harcon.json?units=metric"
	for _, withCache := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache=%v", withCache), func(t *testing.T) {
			f := newFakeNOAA(t, []fakeStation{stamfordAs(t, stamfordID)})
			f.statuses[uri] = []int{403, 403, 403}
			f.headers[uri] = map[string]string{"x-amzn-ErrorType": "ForbiddenException", "X-Other": "unquoted"}
			var opt options
			want := []string{f.url(uri), "HTTP 403", "x-amzn-ErrorType: ForbiddenException", "refused this client", "a larger -interval", "-cache"}
			if withCache {
				opt.Cache = t.TempDir()
				want = append(want, "the same -cache directory ("+opt.Cache+")")
			}
			_, err := build(context.Background(), f.srv.Client(), f.base, nil, opt)
			if err == nil {
				t.Fatal("build succeeded, want an error")
			}
			for _, w := range want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
			if strings.Contains(err.Error(), "unquoted") {
				t.Errorf("error %q quotes a header that is not a rate-limit header", err)
			}
			if n := f.hits[uri]; n != 1 {
				t.Errorf("server saw %d requests for the refused URL, want 1 (a 403 is not retried)", n)
			}
		})
	}
}

// recordSleeps replaces sleep for the rest of the test with one that records
// each wait and returns at once.
func recordSleeps(t *testing.T) func() []time.Duration {
	var mu sync.Mutex
	var waits []time.Duration
	orig := sleep
	sleep = func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		defer mu.Unlock()
		waits = append(waits, d)
		return ctx.Err()
	}
	t.Cleanup(func() { sleep = orig })
	return func() []time.Duration {
		mu.Lock()
		defer mu.Unlock()
		return append([]time.Duration(nil), waits...)
	}
}

func TestBuildRetryAfter(t *testing.T) {
	uri := apiPath + "/stations/8469198/datums.json?units=metric"
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, retryAfter string
		status           int
		wait             time.Duration // the one wait before the second attempt
		errHas           []string      // nil: build succeeds after that wait
	}{
		{"seconds", "1", 429, time.Second, nil},
		{"HTTP date", now.Add(90 * time.Second).Format(http.TimeFormat), 503, 90 * time.Second, nil},
		{"date in the past", now.Add(-time.Minute).Format(http.TimeFormat), 503, 0, nil},
		{"malformed is ignored", "soon", 503, retryDelay, nil},
		{"over the cap", "600", 503, 0, []string{"HTTP 503", "Retry-After: 600", "asked to wait 10m0s", "5m0s"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			waits := recordSleeps(t)
			f := newFakeNOAA(t, []fakeStation{stamfordAs(t, stamfordID)})
			f.statuses[uri] = []int{tc.status}
			f.headers[uri] = map[string]string{"Retry-After": tc.retryAfter}
			r, err := build(context.Background(), f.srv.Client(), f.base, nil, options{Now: func() time.Time { return now }})
			if tc.errHas != nil {
				if err == nil {
					t.Fatal("build succeeded, want an error")
				}
				for _, w := range append(tc.errHas, f.url(uri)) {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("error %q lacks %q", err, w)
					}
				}
				if n := f.hits[uri]; n != 1 {
					t.Errorf("server saw %d requests, want 1: a wait over the cap is not retried", n)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Stations) != 1 || f.hits[uri] != 2 {
				t.Errorf("packed %d stations after %d requests, want 1 after 2", len(r.Stations), f.hits[uri])
			}
			if got := waits(); !reflect.DeepEqual(got, []time.Duration{tc.wait}) {
				t.Errorf("waited %v before retrying, want [%v]", got, tc.wait)
			}
		})
	}
}

func TestRetryAfterHeader(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	for _, tc := range []struct {
		v   string
		now func() time.Time
		d   time.Duration
		ok  bool
	}{
		{"0", clock, 0, true},
		{" 120 ", clock, 2 * time.Minute, true},
		{"99999999999999999999", clock, math.MaxInt64, true},
		{now.Add(time.Hour).Format(http.TimeFormat), clock, time.Hour, true},
		{"Tuesday, 24-Nov-26 12:00:30 GMT", clock, 30 * time.Second, true}, // RFC 850
		{"Tue Nov 24 12:00:30 2026", clock, 30 * time.Second, true},        // ANSI C asctime
		{now.Add(time.Hour).Format(http.TimeFormat), nil, 0, false},        // no clock, no dates
		{"", clock, 0, false},
		{"soon", clock, 0, false},
		{"-1", clock, 0, false},
		{"+1", clock, 0, false},
		{"1.5", clock, 0, false},
	} {
		if d, ok := retryAfter(tc.v, tc.now); d != tc.d || ok != tc.ok {
			t.Errorf("retryAfter(%q) = %v, %v; want %v, %v", tc.v, d, ok, tc.d, tc.ok)
		}
	}
}

func parseStamford(t *testing.T) *tide.Station {
	t.Helper()
	s, err := tide.ParseNOAA(readFile(t, filepath.Join(stamfordDir, "harcon.json")), readFile(t, filepath.Join(stamfordDir, "datums.json")))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func checkPlausible(t *testing.T, s *tide.Station, errHas string) {
	t.Helper()
	err := plausible(s)
	switch {
	case errHas == "" && err != nil:
		t.Errorf("plausible = %v, want nil", err)
	case errHas != "" && (err == nil || !strings.Contains(err.Error(), errHas)):
		t.Errorf("plausible = %v, want an error mentioning %q", err, errHas)
	}
}

func TestPlausible(t *testing.T) {
	// NOAA publishes MLW a few millimeters below MLLW, or MHHW below MHW, at
	// some microtidal stations; those orders are not checked.
	nearlyEqual := parseStamford(t)
	nearlyEqual.Datums[tide.MLW] = nearlyEqual.Datums[tide.MLLW] - 0.002
	nearlyEqual.Datums[tide.MHHW] = nearlyEqual.Datums[tide.MHW] - 0.001

	m2 := []tide.Constituent{{Name: "M2", Amplitude: 1, Speed: 28.984104}} // 1.5 m reach
	apia := []tide.Constituent{{Name: "M2", Amplitude: 0.5, Speed: 28.984104}, {Name: "K1", Amplitude: 0.321, Speed: 15.041069}}
	type levels = map[string]float64
	for _, tc := range []struct {
		name   string
		s      *tide.Station
		errHas string // "" for plausible
	}{
		{"Stamford", parseStamford(t), ""},
		{"MLW below MLLW and MHHW below MHW", nearlyEqual, ""},
		{"missing levels are passed over", &tide.Station{Datums: levels{tide.MLLW: 1, tide.MSL: 2, tide.MHHW: 3}, Constituents: m2}, ""},
		{"MSL-only", &tide.Station{Datums: levels{tide.MSL: 0}, Constituents: m2}, ""},
		{"equal levels", &tide.Station{Datums: levels{tide.MLLW: 1, tide.MLW: 1, tide.MSL: 1, tide.MHW: 1, tide.MHHW: 1}, Constituents: m2}, ""},
		{"other bases are not checked", &tide.Station{Datums: levels{tide.STND: -50, tide.MSL: 0, tide.NAVD88: 100, tide.DTL: 9, tide.MTL: -9}, Constituents: m2}, ""},
		{"MSL below MLLW", &tide.Station{Datums: levels{tide.MLLW: 1, tide.MSL: 0}, Constituents: m2}, "MSL 0 m is below MLLW 1 m (want MLLW <= MSL <= MHHW)"},
		{"MHHW below MSL", &tide.Station{Datums: levels{tide.MLLW: 0, tide.MSL: 1, tide.MHHW: 0.5}, Constituents: m2}, "MHHW 0.5 m is below MSL 1 m (want MLLW <= MSL <= MHHW)"},
		{"Apia", &tide.Station{Datums: levels{tide.MSL: 0, tide.MLLW: -1.61, tide.LAT: -0.684, tide.HAT: 0.705}, Constituents: apia},
			"datum MLLW is 1.610 m from MSL, more than 1.5 × the 0.821 m sum of amplitudes"},
		{"MLW too low", &tide.Station{Datums: levels{tide.MSL: 0, tide.MLW: -2}, Constituents: m2}, "datum MLW is 2.000 m from MSL, more than 1.5 × the 1.000 m sum"},
		{"MHW too high", &tide.Station{Datums: levels{tide.MSL: 0, tide.MHW: 2}, Constituents: m2}, "datum MHW is 2.000 m from MSL"},
		{"MHHW too high", &tide.Station{Datums: levels{tide.MSL: 0, tide.MHHW: 2}, Constituents: m2}, "datum MHHW is 2.000 m from MSL"},
		{"LAT too low", &tide.Station{Datums: levels{tide.MSL: 0, tide.LAT: -2}, Constituents: m2}, "datum LAT is 2.000 m from MSL"},
		{"HAT too high", &tide.Station{Datums: levels{tide.MSL: 0, tide.HAT: 2}, Constituents: m2}, "datum HAT is 2.000 m from MSL"},
		{"no MSL", &tide.Station{Datums: levels{tide.MLLW: 0}, Constituents: m2}, "no MSL"},
		{"every amplitude zero", &tide.Station{Datums: levels{tide.MSL: 0}, Constituents: []tide.Constituent{{Name: "M2", Speed: 28.984104}, {Name: "S2", Speed: 30}}}, "non-zero amplitude"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkPlausible(t, tc.s, tc.errHas) })
	}
}

// TestPlausibleReach checks the 1.5 × sum of |amplitude| bound at its edge,
// with values that binary floating point holds exactly: amplitudes 0.5 and
// -0.25 sum to 0.75 in magnitude, a reach of 1.125 m from MSL 2. Just over is
// a level one or two float64 steps beyond the reach, chosen so that its
// distance from MSL is computed exactly.
func TestPlausibleReach(t *testing.T) {
	over := math.Nextafter(1.125, math.Inf(1))
	amps := []tide.Constituent{{Name: "M2", Amplitude: 0.5, Speed: 28.984104}, {Name: "K1", Amplitude: -0.25, Speed: 15.041069}}
	for _, tc := range []struct {
		name   string
		level  string
		v      float64
		errHas string
	}{
		{"HAT at the reach", tide.HAT, 3.125, ""},
		{"HAT just over", tide.HAT, math.Nextafter(3.125, math.Inf(1)), "datum HAT is 1.125 m from MSL, more than 1.5 × the 0.750 m sum of amplitudes"},
		{"MLLW at the reach", tide.MLLW, 0.875, ""},
		{"MLLW just over", tide.MLLW, 2 - over, "datum MLLW is 1.125 m from MSL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &tide.Station{Datums: map[string]float64{tide.MSL: 2, tc.level: tc.v}, Constituents: amps}
			checkPlausible(t, s, tc.errHas)
		})
	}
}

func TestUSState(t *testing.T) {
	if len(usStates) != 56 {
		t.Errorf("usStates has %d codes, want 56 (50 states, DC, AS, GU, MP, PR, VI)", len(usStates))
	}
	for state, want := range map[string]bool{
		"CT": true, "HI": true, "DC": true, "AS": true, "GU": true, "MP": true, "PR": true, "VI": true,
		"United States of America": true,
		// The territories spelled out.
		"American Samoa": true, "Guam": true, "Puerto Rico": true, "Northern Mariana Islands": true,
		"U.S. Virgin Islands": true, "Virgin Islands": true,
		"Samoa": false, "": false, "ct": false, "UM": false, "FM": false, "Fiji": false,
		"american samoa": false, "British Virgin Islands": false,
	} {
		if got := usState(state); got != want {
			t.Errorf("usState(%q) = %v, want %v", state, got, want)
		}
	}
}

func TestSourceMarkdown(t *testing.T) {
	const (
		base     = "https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi"
		sha      = "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0"
		reachWhy = "datum MLLW is 1.610 m from MSL, more than 1.5 × the 0.821 m sum of amplitudes"
		nullWhy  = `tide: constituent "M2" has null or missing amplitude`
	)
	type levels = map[string]float64
	newResult := func() *result {
		return &result{
			Stations: []*tide.Station{
				{ID: "8469198", Name: "Stamford Harbor", Region: "CT", Datums: levels{tide.MSL: 3.175, tide.MLLW: 2.004}},
				{ID: "8454658", Name: "NARRAGANSETT PIER", Region: "RI", Datums: levels{tide.MSL: 0}},
				{ID: "1778000", Name: "Apia", Region: "Samoa", Datums: levels{tide.MSL: 0, tide.LAT: -0.684, tide.HAT: 0.705}},
				{ID: "8000005", Name: "No | Datums", Region: "RI", Datums: levels{tide.MSL: 0}},
			},
			Skipped: []skipped{
				{ID: "1770000", Name: "Out Of Reach", State: "Samoa", Reason: reachWhy},
				{ID: "9999999", Name: "Null Amplitude", State: "CT", Reason: nullWhy},
			},
			Raw: map[string][]byte{
				"8469198/harcon.json": nil, "8469198/datums.json": nil, "8469198/station.json": nil,
			},
			Affiliations: map[string]string{"8469198": "", "1778000": "Global", "1770000": "Skipped Partner"},
		}
	}
	retrieved := time.Date(2026, 11, 24, 15, 4, 5, 0, time.UTC)
	got := sourceMarkdown(newResult(), base, retrieved, sha)

	for _, want := range []string{
		"2026-11-24",
		"Heights are meters; datum levels are relative to each station's station datum (STND), except at the stations without published datums, whose only level is MSL.\n",
		"`" + base + "/stations.json?type=harcon`",
		"`" + base + "/stations/{id}/harcon.json?units=metric`",
		"`" + base + "/stations/{id}/datums.json?units=metric`",
		"`" + base + "/stations/{id}.json`",
		"- Listed: 6\n- Packed: 4\n  - MSL-only (no published datums): 2\n- Skipped: 2\n",
		sha,
		"| Group | Stations | Operator or programme | Status |\n",
		"| US states and territories | 3 | not stated | NOAA CO-OPS; U.S. Government work, 17 U.S.C. § 105 |\n",
		"| Samoa | 1778000 Apia | Global | Served by NOAA CO-OPS; status of the underlying observations not stated |\n",
		// Sorted by id; Apia has levels besides MSL, so it is not listed.
		"| ID | Name | State |\n|---|---|---|\n| 8000005 | No \\| Datums | RI |\n| 8454658 | NARRAGANSETT PIER | RI |\n\n",
		"| 1770000 | Out Of Reach | Samoa | " + reachWhy + " |\n",
		"| 9999999 | Null Amplitude | CT | " + nullWhy + " |\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("SOURCE.md lacks %q\n%s", want, got)
		}
	}
	if strings.Contains(got, "Skipped Partner") {
		t.Errorf("the provenance table names the affiliation of a skipped station\n%s", got)
	}
	last := -1
	for _, heading := range []string{"# ", "## URLs", "## Counts", "## Provenance and licence", "## Stations without published datums", "## Skipped stations"} {
		i := strings.Index(got, heading)
		if i <= last {
			t.Errorf("heading %q at %d, want it after %d\n%s", heading, i, last, got)
		}
		last = i
	}

	if again := sourceMarkdown(newResult(), base, retrieved, sha); again != got {
		t.Errorf("identical inputs gave different text:\n%s\n---\n%s", got, again)
	}
	reordered := newResult()
	st, sk := reordered.Stations, reordered.Skipped
	for i, j := 0, len(st)-1; i < j; i, j = i+1, j-1 {
		st[i], st[j] = st[j], st[i]
	}
	sk[0], sk[1] = sk[1], sk[0]
	if again := sourceMarkdown(reordered, base, retrieved, sha); again != got {
		t.Errorf("stations in another order gave different text:\n%s\n---\n%s", got, again)
	}

	none := newResult()
	none.Stations = none.Stations[:1]
	md := sourceMarkdown(none, base, retrieved, sha)
	for _, want := range []string{
		"Heights are meters; datum levels are relative to each station's station datum (STND).\n",
		"- Packed: 1\n  - MSL-only (no published datums): 0\n",
		"## Stations without published datums\n\nNone.\n\n## Skipped stations",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("with no MSL-only station, SOURCE.md lacks %q\n%s", want, md)
		}
	}
}

func TestMSLOnly(t *testing.T) {
	type levels = map[string]float64
	for _, tc := range []struct {
		name   string
		datums levels
		want   bool
	}{
		{"MSL 0 only", levels{tide.MSL: 0}, true},
		{"a published MSL only", levels{tide.MSL: 3.1}, false},
		{"MSL 0 and LAT", levels{tide.MSL: 0, tide.LAT: -0.5}, false},
		{"MSL 0 and MLLW", levels{tide.MSL: 0, tide.MLLW: -1}, false},
		{"no MSL", levels{tide.MHW: 0}, false},
		{"no datums", nil, false},
	} {
		if got := mslOnly(&tide.Station{Datums: tc.datums}); got != tc.want {
			t.Errorf("%s: mslOnly(%v) = %v, want %v", tc.name, tc.datums, got, tc.want)
		}
	}
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// noRequests is a transport that fails the test if a request is made.
type noRequests struct{ t *testing.T }

func (n noRequests) RoundTrip(r *http.Request) (*http.Response, error) {
	n.t.Errorf("request for %s, want none", r.URL)
	return nil, fmt.Errorf("no request may be made: %s", r.URL)
}

// TestBuildOffline checks that an offline build reads every response from the cache, makes no
// request, and fails on a response the cache lacks or holds unusable, naming its URL.
func TestBuildOffline(t *testing.T) {
	ctx := context.Background()
	f := newFakeNOAA(t, threeStations(t))
	keep := []string{stamfordID}
	dir := t.TempDir()
	online, err := build(ctx, f.srv.Client(), f.base, keep, options{Cache: dir})
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: noRequests{t}}
	offline, err := build(ctx, client, f.base, keep, options{Cache: dir, Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	if offline.Responses != 8 || offline.FromCache != 8 {
		t.Errorf("offline build used %d responses, %d from the cache; want 8, 8", offline.Responses, offline.FromCache)
	}
	sameBuild(t, online, offline)

	for _, tc := range []struct {
		name  string
		uri   string
		spoil func(path string) error
	}{
		{"missing", apiPath + "/stations/1778000/datums.json?units=metric", os.Remove},
		{"corrupt", apiPath + "/stations/8469198/harcon.json?units=metric", func(path string) error {
			return os.WriteFile(path, []byte(`{"error":{"message":"x"}}`), 0o644)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spoilt := t.TempDir()
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if err := os.WriteFile(filepath.Join(spoilt, e.Name()), readFile(t, filepath.Join(dir, e.Name())), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := tc.spoil(cacheFile(spoilt, f.url(tc.uri))); err != nil {
				t.Fatal(err)
			}
			_, err = build(ctx, &http.Client{Transport: noRequests{t}}, f.base, keep, options{Cache: spoilt, Offline: true})
			if err == nil || !strings.Contains(err.Error(), f.url(tc.uri)) || !strings.Contains(err.Error(), "offline") {
				t.Errorf("offline build with the response for %s %s: error %v, want one naming the URL and offline", tc.uri, tc.name, err)
			}
		})
	}
}

// encodePackAs replaces encodePack for the rest of the test.
func encodePackAs(t *testing.T, fn func([]*tide.Station, string) ([]byte, error)) {
	orig := encodePack
	encodePack = fn
	t.Cleanup(func() { encodePack = orig })
}

// TestRunChecksPack checks that a pack that does not parse back, or holds another number of
// stations than were packed, fails the run before anything is written.
func TestRunChecksPack(t *testing.T) {
	for _, tc := range []struct {
		name   string
		encode func(st []*tide.Station, source string) ([]byte, error)
		errHas string
	}{
		{"does not parse", func(st []*tide.Station, source string) ([]byte, error) {
			b, err := tide.EncodePack(st, source)
			return b[:len(b)-1], err
		}, "the encoded pack does not parse"},
		{"a station short", func(st []*tide.Station, source string) ([]byte, error) {
			return tide.EncodePack(st[:len(st)-1], source)
		}, "the encoded pack holds 1 stations, want 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encodePackAs(t, tc.encode)
			f := newFakeNOAA(t, []fakeStation{stamfordAs(t, stamfordID), stamfordAs(t, "8000003")})
			dir := t.TempDir()
			out, source := filepath.Join(dir, "stations.ntpack"), filepath.Join(dir, "SOURCE.md")
			code, stderr := runTool(t, f, out, source, filepath.Join(dir, "fixture"))
			if code != 1 || !strings.Contains(stderr, tc.errHas) {
				t.Errorf("exit %d, stderr %q; want 1 and an error mentioning %q", code, stderr, tc.errHas)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Errorf("directory holds %v (%v), want nothing written", entries, err)
			}
		})
	}
}

func runTool(t *testing.T, f *fakeNOAA, out, source, fixture string, extra ...string) (code int, stderr string) {
	t.Helper()
	var buf bytes.Buffer
	args := append([]string{"-base", f.base, "-out", out, "-source", source, "-fixture", fixture, "-interval", "0"}, extra...)
	code = run(context.Background(), args, &buf, func() time.Time { return time.Date(2026, 11, 24, 15, 4, 5, 0, time.UTC) })
	return code, buf.String()
}

func TestRun(t *testing.T) {
	stations := threeStations(t)
	f := newFakeNOAA(t, stations)
	dir := t.TempDir()
	out := filepath.Join(dir, "noaa", "stations.ntpack")
	source := filepath.Join(dir, "noaa", "SOURCE.md")
	fixture := filepath.Join(dir, "testdata", "stations", "8469198")
	code, stderr := runTool(t, f, out, source, fixture)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if want := "3 listed, 1 packed, 2 skipped; 8 responses, 0 from the cache"; !strings.Contains(stderr, want) {
		t.Errorf("stderr %q lacks %q", stderr, want)
	}

	pack := readFile(t, out)
	p, err := tide.ParsePack(pack)
	if err != nil {
		t.Fatal(err)
	}
	if p.Len() != 1 || p.Stations()[0].ID != stamfordID {
		t.Errorf("pack holds %+v, want only 8469198", p.Stations())
	}
	if got, want := p.Source(), "NOAA CO-OPS mdapi, retrieved 2026-11-24; see tide/noaa/SOURCE.md"; got != want {
		t.Errorf("pack source %q, want %q", got, want)
	}
	sum := sha256.Sum256(pack)
	if md := readFile(t, source); !bytes.Contains(md, []byte(hex.EncodeToString(sum[:]))) {
		t.Errorf("SOURCE.md lacks the pack's SHA-256\n%s", md)
	}
	for name, want := range map[string][]byte{
		"harcon.json": stations[0].harcon, "datums.json": stations[0].datums, "station.json": stations[0].station,
	} {
		if got := readFile(t, filepath.Join(fixture, name)); !bytes.Equal(got, want) {
			t.Errorf("fixture %s differs from what NOAA served", name)
		}
	}
}

// TestRunWritesNothing checks that a failure leaves every file as it was:
// failures found before anything is written, and a write failure after the
// pack and SOURCE.md are written to temporary files.
func TestRunWritesNothing(t *testing.T) {
	nullAmplitude := func(t *testing.T, st fakeStation) fakeStation {
		st.harcon = editJSON(t, st.harcon, func(m map[string]any) { setFirstAmplitude(m, nil) })
		return st
	}
	for _, tc := range []struct {
		name     string
		stations func(t *testing.T) []fakeStation
		setup    func(f *fakeNOAA, dir string) (fixture string)
		errHas   string
	}{
		{"fetch failure", threeStations, func(f *fakeNOAA, dir string) string {
			f.bodies[apiPath+"/stations/1778000/datums.json?units=metric"] = []byte(`{"error":{"message":"x"}}`)
			return filepath.Join(dir, "fixture")
		}, `NOAA answered with an error and no "datums"`},
		{"nothing to pack", func(t *testing.T) []fakeStation { return threeStations(t)[1:] }, func(f *fakeNOAA, dir string) string {
			return filepath.Join(dir, "fixture")
		}, "no station to pack: all 2 listed were skipped"},
		{"fixture station skipped", func(t *testing.T) []fakeStation {
			return []fakeStation{nullAmplitude(t, stamfordAs(t, stamfordID)), stamfordAs(t, "8000003")}
		}, func(f *fakeNOAA, dir string) string {
			return filepath.Join(dir, "fixture")
		}, "fixture station 8469198 was skipped: tide: constituent \"M2\" has null or missing amplitude"},
		{"fixture not writable", threeStations, func(f *fakeNOAA, dir string) string {
			return filepath.Join(dir, "old.txt", "fixture") // a directory under a regular file
		}, "old.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeNOAA(t, tc.stations(t))
			dir := t.TempDir()
			out, source := filepath.Join(dir, "stations.ntpack"), filepath.Join(dir, "SOURCE.md")
			for _, name := range []string{out, filepath.Join(dir, "old.txt")} {
				if err := os.WriteFile(name, []byte("old"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			code, stderr := runTool(t, f, out, source, tc.setup(f, dir))
			if code != 1 || !strings.HasPrefix(stderr, "ntstations: ") || !strings.Contains(stderr, tc.errHas) {
				t.Errorf("exit %d, stderr %q; want 1 and an error mentioning %q", code, stderr, tc.errHas)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, e := range entries {
				names = append(names, e.Name())
			}
			if want := []string{"old.txt", "stations.ntpack"}; !reflect.DeepEqual(names, want) {
				t.Errorf("directory holds %v, want only %v", names, want)
			}
			if got := readFile(t, out); string(got) != "old" {
				t.Errorf("the old pack was replaced with %d bytes", len(got))
			}
		})
	}
}

// TestRunCache checks that a run from the cache makes no request and writes
// the same pack and SOURCE.md, whatever the interval, given the retrieval
// date; without it the date is unknown and the run writes nothing.
func TestRunCache(t *testing.T) {
	f := newFakeNOAA(t, threeStations(t))
	cache := t.TempDir()
	runOnce := func(extra ...string) (pack, md []byte, stderr string) {
		dir := t.TempDir()
		out, source := filepath.Join(dir, "stations.ntpack"), filepath.Join(dir, "SOURCE.md")
		code, stderr := runTool(t, f, out, source, filepath.Join(dir, "fixture"), append([]string{"-cache", cache}, extra...)...)
		if code != 0 {
			t.Fatalf("%q: exit %d, stderr %q", extra, code, stderr)
		}
		return readFile(t, out), readFile(t, source), stderr
	}
	pack1, md1, stderr1 := runOnce("-interval", "0")
	if want := "8 responses, 0 from the cache"; !strings.Contains(stderr1, want) {
		t.Errorf("first run: stderr %q lacks %q", stderr1, want)
	}
	f.swapBodies(nil) // from now on every request fails

	dir := t.TempDir()
	code, stderr := runTool(t, f, filepath.Join(dir, "stations.ntpack"), filepath.Join(dir, "SOURCE.md"), filepath.Join(dir, "fixture"), "-cache", cache)
	if code != 1 || !strings.Contains(stderr, "retrieval date is unknown") || !strings.Contains(stderr, "-retrieved") {
		t.Errorf("from the cache without -retrieved: exit %d, stderr %q; want 1 and to pass -retrieved", code, stderr)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("from the cache without -retrieved: directory holds %v (%v), want nothing written", entries, err)
	}

	for _, extra := range [][]string{
		{"-interval", "1ms", "-retrieved", "2026-11-24"},
		{"-offline", "-retrieved", "2026-11-24"},
	} {
		pack2, md2, stderr2 := runOnce(extra...)
		if want := "8 responses, 8 from the cache"; !strings.Contains(stderr2, want) {
			t.Errorf("%q: stderr %q lacks %q", extra, stderr2, want)
		}
		if !bytes.Equal(pack1, pack2) || !bytes.Equal(md1, md2) {
			t.Errorf("%q: the run from the cache wrote a different pack or SOURCE.md:\n%s\n---\n%s", extra, md1, md2)
		}
	}
	if n := f.requests(); n != 0 {
		t.Errorf("the runs from the cache made %d requests, want none", n)
	}
}

// TestRunRetrieved checks that -retrieved, not today, is the date a run that
// fetches records.
func TestRunRetrieved(t *testing.T) {
	f := newFakeNOAA(t, threeStations(t))
	dir := t.TempDir()
	out, source := filepath.Join(dir, "stations.ntpack"), filepath.Join(dir, "SOURCE.md")
	if code, stderr := runTool(t, f, out, source, filepath.Join(dir, "fixture"), "-retrieved", "2026-01-02"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	p, err := tide.ParsePack(readFile(t, out))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := p.Source(), "NOAA CO-OPS mdapi, retrieved 2026-01-02; see tide/noaa/SOURCE.md"; got != want {
		t.Errorf("pack source %q, want %q", got, want)
	}
	if md := readFile(t, source); !bytes.Contains(md, []byte("retrieved 2026-01-02 from")) || bytes.Contains(md, []byte("2026-11-24")) {
		t.Errorf("SOURCE.md does not record 2026-01-02 alone:\n%s", md)
	}
}

func TestRunBadFlags(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		errHas string
	}{
		{[]string{"-retrieved", "2026-13-01"}, "-retrieved: want YYYY-MM-DD"},
		{[]string{"-retrieved", "24/11/2026"}, "-retrieved: want YYYY-MM-DD"},
		{[]string{"-retrieved", ""}, "-retrieved: want YYYY-MM-DD"},
		{[]string{"-offline"}, "-offline needs -cache"},
		{[]string{"-offline", "-cache", ""}, "-offline needs -cache"},
	} {
		var stderr bytes.Buffer
		if code := run(context.Background(), tc.args, &stderr, time.Now); code != 2 || !strings.Contains(stderr.String(), tc.errHas) {
			t.Errorf("%q: exit %d, stderr %q; want 2 and a message mentioning %q", tc.args, code, stderr.String(), tc.errHas)
		}
	}
}

func TestRunBadInterval(t *testing.T) {
	var stderr bytes.Buffer
	if code := run(context.Background(), []string{"-interval", "-1s"}, &stderr, time.Now); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "-interval") {
		t.Errorf("stderr %q does not name -interval", stderr.String())
	}
}
