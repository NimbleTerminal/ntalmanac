// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"nimbleterminal.dev/ntalmanac/tide"
)

const (
	maxRequests   = 4               // requests in flight at once, to be polite to NOAA
	attempts      = 3               // tries per URL for network errors, HTTP 5xx and 429
	userAgent     = "ntstations"    // generic, with no personal details
	maxRetryAfter = 5 * time.Minute // the longest Retry-After build waits for
)

// retryDelay is the wait before the second attempt at a URL; the wait before
// the third is twice as long. A Retry-After header replaces it.
var retryDelay = 2 * time.Second

// sleep waits d, or until ctx is done. Tests replace it to record the waits.
var sleep = func(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// limitHeaders are the response headers that an error for an HTTP status
// quotes when they are present.
var limitHeaders = []string{
	"Retry-After",
	"X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset",
	"RateLimit-Limit", "RateLimit-Remaining", "RateLimit-Reset",
	"x-amzn-ErrorType",
}

// options are build's pacing, caching and clock. None changes what build
// returns apart from the counts of responses, except that an offline build
// fails where another would fetch.
type options struct {
	Interval time.Duration    // least time between the starts of any two requests, retries included; 0 for none
	Cache    string           // directory keeping each response body for later builds; "" for none
	Offline  bool             // use only responses in Cache and make no request; a miss is an error
	Now      func() time.Time // the current time, for a Retry-After given as an HTTP date; nil ignores such dates
}

// skipped is a listed station left out of the pack, with the reason.
type skipped struct{ ID, Name, State, Reason string }

// result is what build downloaded: every listed station is in Stations or in
// Skipped, each sorted by id.
type result struct {
	Stations     []*tide.Station
	Skipped      []skipped
	Raw          map[string][]byte // "8469198/harcon.json" etc., only for ids in keepRaw
	Affiliations map[string]string // the station list's "affiliations" by id, for the provenance table
	Responses    int               // response bodies used, fetched or read from the cache
	FromCache    int               // of Responses, those read from the cache
}

// listEntry is the part of a station-list entry that tide.ParseNOAAStations
// does not return, plus what names a station it rejects.
type listEntry struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	State        string `json:"state"`
	Affiliations string `json:"affiliations"`
}

// outcome is one station after download: built, or rejected with the reason.
type outcome struct {
	station *tide.Station
	reject  error
	raw     map[string][]byte
}

// build downloads everything from base (the mdapi root URL) using client,
// paced and cached as opt says.
//
// It fetches the harmonic station list, then each listed station's harcon and
// datums payloads, and for the ids in keepRaw also stations/{id}.json; those
// three files are kept in Raw as served. A station that the list leaves
// unusable, that tide.ParseNOAA rejects, that is not plausible, or that a pack
// cannot store is skipped with the reason. A fetch failure, after retries,
// fails the build, as does a cache file that cannot be written. Offline, every
// response comes from the cache, and one it lacks fails the build.
func build(ctx context.Context, client *http.Client, base string, keepRaw []string, opt options) (*result, error) {
	base = strings.TrimSuffix(base, "/")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if opt.Cache != "" {
		if err := os.MkdirAll(opt.Cache, 0o755); err != nil {
			return nil, fmt.Errorf("cache: %w", err)
		}
	}
	f := &fetcher{client: client, opt: opt, pace: pacer{interval: opt.Interval}}

	listURL := base + "/stations.json?type=harcon"
	body, err := f.get(ctx, listURL, "stations")
	if err != nil {
		return nil, err
	}
	r := &result{Raw: map[string][]byte{}, Affiliations: map[string]string{}}
	infos, err := readList(body, r)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", listURL, err)
	}

	keep := make(map[string]bool, len(keepRaw))
	for _, id := range keepRaw {
		keep[id] = true
	}
	// maxRequests workers, each making one request at a time, keep at most
	// maxRequests in flight; one waiting to retry holds its place. The pacer
	// also spaces the starts of all their requests.
	outcomes := make([]outcome, len(infos))
	jobs := make(chan int)
	var (
		wg      sync.WaitGroup
		once    sync.Once
		failure error
	)
	for range maxRequests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				o, err := fetchStation(ctx, f, base, infos[i], keep[infos[i].ID])
				if err != nil {
					once.Do(func() { failure = err; cancel() })
					continue
				}
				outcomes[i] = o
			}
		}()
	}
send:
	for i := range infos {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break send
		}
	}
	close(jobs)
	wg.Wait()
	if failure != nil {
		return nil, failure
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	for i, o := range outcomes {
		for k, v := range o.raw {
			r.Raw[k] = v
		}
		if o.reject != nil {
			info := infos[i]
			r.Skipped = append(r.Skipped, skipped{ID: info.ID, Name: info.Name, State: info.Region, Reason: o.reject.Error()})
			continue
		}
		r.Stations = append(r.Stations, o.station)
	}
	sort.Slice(r.Stations, func(i, j int) bool { return r.Stations[i].ID < r.Stations[j].ID })
	sort.SliceStable(r.Skipped, func(i, j int) bool { return r.Skipped[i].ID < r.Skipped[j].ID })
	r.Responses, r.FromCache = int(f.responses.Load()), int(f.fromCache.Load())
	return r, nil
}

// readList decodes the station list one entry at a time, so that an entry
// with no id, a repeated id, or a value tide.ParseNOAAStations rejects (such
// as a null timezonecorr) is added to r.Skipped rather than failing the list.
// It records each usable entry's affiliations in r and returns its metadata.
// A payload with no entries is an error.
func readList(body []byte, r *result) ([]tide.StationInfo, error) {
	var list struct {
		Stations []json.RawMessage `json:"stations"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("not a station list: %w", err)
	}
	if len(list.Stations) == 0 {
		return nil, errors.New("the station list has no stations")
	}
	seen := make(map[string]bool, len(list.Stations))
	infos := make([]tide.StationInfo, 0, len(list.Stations))
	for i, raw := range list.Stations {
		var e listEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			r.Skipped = append(r.Skipped, skipped{Reason: fmt.Sprintf("list entry %d: %v", i, err)})
			continue
		}
		skip := func(reason string) {
			r.Skipped = append(r.Skipped, skipped{ID: e.ID, Name: e.Name, State: e.State, Reason: reason})
		}
		switch {
		case e.ID == "":
			skip(fmt.Sprintf("list entry %d has no id", i))
			continue
		case seen[e.ID]:
			skip("listed more than once")
			continue
		}
		seen[e.ID] = true
		one, err := tide.ParseNOAAStations([]byte(`{"stations":[` + string(raw) + `]}`))
		if err != nil {
			skip(err.Error())
			continue
		}
		r.Affiliations[e.ID] = e.Affiliations
		infos = append(infos, one[0])
	}
	return infos, nil
}

// fetchStation downloads one station's payloads and builds it. An error is a
// fetch failure; a station that fails its checks comes back with reject set.
func fetchStation(ctx context.Context, f *fetcher, base string, info tide.StationInfo, keep bool) (outcome, error) {
	prefix := base + "/stations/" + url.PathEscape(info.ID)
	harcon, err := f.get(ctx, prefix+"/harcon.json?units=metric", "HarmonicConstituents")
	if err != nil {
		return outcome{}, err
	}
	datums, err := f.get(ctx, prefix+"/datums.json?units=metric", "datums")
	if err != nil {
		return outcome{}, err
	}
	var o outcome
	if keep {
		meta, err := f.get(ctx, prefix+".json", "stations")
		if err != nil {
			return outcome{}, err
		}
		o.raw = map[string][]byte{
			info.ID + "/harcon.json":  harcon,
			info.ID + "/datums.json":  datums,
			info.ID + "/station.json": meta,
		}
	}
	o.station, o.reject = assemble(harcon, datums, info)
	return o, nil
}

// assemble builds a station from its payloads and list metadata, and checks
// that it is plausible and that a pack can store it. An error is the reason
// to skip it.
func assemble(harcon, datums []byte, info tide.StationInfo) (*tide.Station, error) {
	s, err := tide.ParseNOAA(harcon, datums)
	if err != nil {
		return nil, err
	}
	if err := s.ApplyInfo(info); err != nil {
		return nil, err
	}
	if err := plausible(s); err != nil {
		return nil, err
	}
	// Encoding it on its own finds a value a pack cannot store, so this
	// station is skipped instead of the whole pack failing to encode.
	if _, err := tide.EncodePack([]*tide.Station{s}, ""); err != nil {
		return nil, err
	}
	return s, nil
}

// datumOrder is the order these levels must keep, lowest first. NOAA
// publishes MLW a few millimeters below MLLW, or MHHW below MHW, at some
// microtidal stations, so MLW and MHW are not in it.
var datumOrder = [...]string{tide.MLLW, tide.MSL, tide.MHHW}

// reachLevels are the levels that must lie within levelReach × the sum of the
// amplitudes of MSL. STND, NAVD88, DTL and MTL are not tidal extremes, and
// STND and NAVD88 may lie anywhere.
var reachLevels = [...]string{tide.MLLW, tide.MLW, tide.MHW, tide.MHHW, tide.LAT, tide.HAT}

// levelReach bounds how far from MSL a tidal level may lie, as a multiple of
// the sum of the amplitudes. The tide moves away from MSL by at most that sum
// scaled by nodal factors near 1, so a level further out belongs to another
// basis or another station.
const levelReach = 1.5

// plausible reports why s is not worth packing: no constituent has a non-zero
// amplitude; among the levels it has, MLLW <= MSL <= MHHW does not hold; or one
// of MLLW, MLW, MHW, MHHW, LAT and HAT that it has lies further from MSL than
// 1.5 × the sum of |amplitude| over its constituents. Only the levels s has
// are checked, so at an MSL-only station only the amplitudes are.
func plausible(s *tide.Station) error {
	var sum float64
	for _, c := range s.Constituents {
		sum += math.Abs(c.Amplitude)
	}
	if sum == 0 {
		return errors.New("no constituent has a non-zero amplitude")
	}
	msl, ok := s.Datums[tide.MSL]
	if !ok {
		return fmt.Errorf("no %s datum", tide.MSL)
	}
	prev := ""
	for _, name := range datumOrder {
		v, ok := s.Datums[name]
		if !ok {
			continue
		}
		if prev != "" && v < s.Datums[prev] {
			return fmt.Errorf("datums out of order: %s %v m is below %s %v m (want MLLW <= MSL <= MHHW)",
				name, v, prev, s.Datums[prev])
		}
		prev = name
	}
	reach := levelReach * sum
	for _, name := range reachLevels {
		v, ok := s.Datums[name]
		if !ok {
			continue
		}
		if d := math.Abs(v - msl); d > reach {
			return fmt.Errorf("datum %s is %.3f m from MSL, more than %v × the %.3f m sum of amplitudes", name, d, levelReach, sum)
		}
	}
	return nil
}

// mslOnly says whether s is a station whose constants NOAA publishes but not
// its datums: tide.ParseNOAA gives it MSL 0 as its only level, and its
// heights are relative to mean sea level. A station that publishes only a
// real MSL value (one relative to its station datum) is not one.
func mslOnly(s *tide.Station) bool {
	msl, ok := s.Datums[tide.MSL]
	return ok && msl == 0 && len(s.Datums) == 1
}

// fetcher makes build's requests: paced, retried, and through the cache.
type fetcher struct {
	client               *http.Client
	opt                  options
	pace                 pacer
	responses, fromCache atomic.Int64
}

// get returns the body of u. With a cache, a body kept from an earlier build
// is used instead of a request; a cache file that is missing, unreadable or
// fails the payload checks is a miss. Offline, a miss is an error naming u.
// Otherwise get fetches u and keeps the body in the cache.
func (f *fetcher) get(ctx context.Context, u, payload string) ([]byte, error) {
	var cached string
	if f.opt.Cache != "" {
		cached = cacheFile(f.opt.Cache, u)
		body, err := os.ReadFile(cached)
		if err == nil {
			err = checkPayload(body, payload)
		}
		if err == nil {
			f.responses.Add(1)
			f.fromCache.Add(1)
			return body, nil
		}
		if f.opt.Offline {
			return nil, fmt.Errorf("offline, and the cache %s has no usable response for %s: %w", f.opt.Cache, u, err)
		}
	}
	if f.opt.Offline {
		return nil, fmt.Errorf("offline, and no cache to read %s from", u)
	}
	body, err := f.fetch(ctx, u, payload)
	if err != nil {
		return nil, err
	}
	if cached != "" {
		if err := writeFile(cached, body); err != nil {
			return nil, fmt.Errorf("cache the body of %s: %w", u, err)
		}
	}
	f.responses.Add(1)
	return body, nil
}

// cacheFile is where a cache in dir keeps the body of URL u.
func cacheFile(dir, u string) string {
	sum := sha256.Sum256([]byte(u))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".json")
}

// fetch requests u and returns its body. Network errors, HTTP 5xx and 429 are
// tried again, up to attempts tries in all, after retryDelay and then twice
// that, or after the wait a Retry-After header asks for. Any other status but
// 200 is a failure at once, as is a Retry-After over maxRetryAfter, a body
// that is not a JSON object, or one with a top-level "error" and no payload
// (the key that holds the data). Every error names u.
func (f *fetcher) fetch(ctx context.Context, u, payload string) ([]byte, error) {
	for attempt := 1; ; attempt++ {
		body, retry, after, err := f.try(ctx, u)
		if err == nil {
			if err := checkPayload(body, payload); err != nil {
				return nil, fmt.Errorf("fetch %s: %w", u, err)
			}
			return body, nil
		}
		if !retry || attempt == attempts {
			if attempt > 1 {
				return nil, fmt.Errorf("fetch %s: %w (after %d attempts)", u, err, attempt)
			}
			return nil, fmt.Errorf("fetch %s: %w", u, err)
		}
		wait := retryDelay << (attempt - 1)
		if after >= 0 {
			wait = after
		}
		if err := sleep(ctx, wait); err != nil {
			return nil, fmt.Errorf("fetch %s: %w", u, err)
		}
	}
}

// try makes one request for u, once the pacer lets it start. On failure,
// retry says whether another attempt may succeed, and after is how long the
// response's Retry-After asks to wait first, or -1 if it gives no usable one.
func (f *fetcher) try(ctx context.Context, u string) (body []byte, retry bool, after time.Duration, err error) {
	if err := f.pace.wait(ctx); err != nil {
		return nil, false, -1, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false, -1, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := f.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the caller names the URL
		}
		return nil, ctx.Err() == nil, -1, err
	}
	defer resp.Body.Close()
	body, err = io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		status := fmt.Errorf("HTTP %s%s", resp.Status, quoteHeaders(resp.Header))
		switch {
		case resp.StatusCode == http.StatusForbidden:
			return nil, false, -1, fmt.Errorf("%w: the server refused this client; %s", status, f.refusedAdvice())
		case resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests:
			return nil, false, -1, status
		}
		d, ok := retryAfter(resp.Header.Get("Retry-After"), f.opt.Now)
		switch {
		case !ok:
			return nil, true, -1, status
		case d > maxRetryAfter:
			return nil, false, -1, fmt.Errorf("%w: the server asked to wait %v before trying again, over the %v cap", status, d, maxRetryAfter)
		}
		return nil, true, d, status
	}
	if err != nil {
		return nil, ctx.Err() == nil, -1, err
	}
	return body, false, -1, nil
}

// quoteHeaders returns the limitHeaders present in h as
// " (Name: value; ...)", or "" if there are none.
func quoteHeaders(h http.Header) string {
	var quoted []string
	for _, name := range limitHeaders {
		if v := h.Get(name); v != "" {
			quoted = append(quoted, name+": "+v)
		}
	}
	if len(quoted) == 0 {
		return ""
	}
	return " (" + strings.Join(quoted, "; ") + ")"
}

// retryAfter returns the wait that a Retry-After value asks for: a number of
// seconds, or an HTTP date measured from now (a nil now ignores dates). A
// date in the past asks for no wait, and a number too large for a Duration
// for the longest one. ok is false for an absent or malformed value.
func retryAfter(v string, now func() time.Time) (d time.Duration, ok bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if strings.Trim(v, "0123456789") == "" {
		secs, err := strconv.ParseInt(v, 10, 64)
		if err != nil || secs > int64(math.MaxInt64/time.Second) { // only digits, so only out of range
			return math.MaxInt64, true
		}
		return time.Duration(secs) * time.Second, true
	}
	if now == nil {
		return 0, false
	}
	t, err := http.ParseTime(v)
	if err != nil {
		return 0, false
	}
	return max(t.Sub(now()), 0), true
}

// refusedAdvice says what to do after a 403, which NOAA's gateway answers to a
// client that has sent too fast.
func (f *fetcher) refusedAdvice() string {
	if f.opt.Cache != "" {
		return fmt.Sprintf("wait, then re-run with the same -cache directory (%s) and a larger -interval than %v", f.opt.Cache, f.opt.Interval)
	}
	return fmt.Sprintf("wait, then re-run with a larger -interval than %v, and with a -cache directory so that later runs keep what they fetch", f.opt.Interval)
}

// pacer spaces the starts of requests at least interval apart.
type pacer struct {
	interval time.Duration
	mu       sync.Mutex
	next     <-chan time.Time // fires when the next request may start; nil before the first
}

// wait returns once a request may start, or with ctx's error.
func (p *pacer) wait(ctx context.Context) error {
	if p.interval <= 0 {
		return nil
	}
	// Holding the lock while waiting queues the other requests behind this one.
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.next != nil {
		select {
		case <-p.next:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	p.next = time.After(p.interval)
	return nil
}

// checkPayload reports why body is not a payload to parse: it is not a JSON
// object, or it has a top-level "error" and no payload key.
func checkPayload(body []byte, payload string) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return fmt.Errorf("the response is not a JSON object: %w", err)
	}
	if top == nil {
		return errors.New("the response is not a JSON object: null")
	}
	if e := top["error"]; !isNull(e) && isNull(top[payload]) {
		return fmt.Errorf("NOAA answered with an error and no %q: %s", payload, e)
	}
	return nil
}

// isNull says whether a decoded object value is absent or JSON null.
func isNull(v json.RawMessage) bool { return len(v) == 0 || string(v) == "null" }
