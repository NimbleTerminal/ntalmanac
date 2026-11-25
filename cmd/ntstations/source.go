// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"nimbleterminal.dev/ntalmanac/tide"
)

const (
	usGroup  = "US states and territories"
	usStatus = "NOAA CO-OPS; U.S. Government work, 17 U.S.C. § 105"
	// otherStatus makes no claim about data NOAA serves for other places.
	otherStatus = "Served by NOAA CO-OPS; status of the underlying observations not stated"
)

// usStates are the USPS codes of the 50 states, the District of Columbia and
// the territories American Samoa, Guam, the Northern Mariana Islands, Puerto
// Rico and the US Virgin Islands.
var usStates = map[string]bool{
	"AL": true, "AK": true, "AZ": true, "AR": true, "CA": true, "CO": true, "CT": true, "DE": true,
	"FL": true, "GA": true, "HI": true, "ID": true, "IL": true, "IN": true, "IA": true, "KS": true,
	"KY": true, "LA": true, "ME": true, "MD": true, "MA": true, "MI": true, "MN": true, "MS": true,
	"MO": true, "MT": true, "NE": true, "NV": true, "NH": true, "NJ": true, "NM": true, "NY": true,
	"NC": true, "ND": true, "OH": true, "OK": true, "OR": true, "PA": true, "RI": true, "SC": true,
	"SD": true, "TN": true, "TX": true, "UT": true, "VT": true, "VA": true, "WA": true, "WV": true,
	"WI": true, "WY": true,
	"DC": true,
	"AS": true, "GU": true, "MP": true, "PR": true, "VI": true,
}

// usNames are the state values that name the United States or one of its
// territories in words.
var usNames = map[string]bool{
	"United States of America": true,
	"American Samoa":           true,
	"Guam":                     true,
	"Northern Mariana Islands": true,
	"Puerto Rico":              true,
	"U.S. Virgin Islands":      true,
	"Virgin Islands":           true,
}

// usState says whether NOAA's state value puts a station in the US group: a
// USPS code of a state or territory, "United States of America", or a
// territory's name. The value is taken as given; NOAA's "AS" also covers some
// stations in independent Samoa.
func usState(state string) bool {
	return usStates[state] || usNames[state]
}

// sourceMarkdown returns the SOURCE.md text for a pack of r.Stations: the
// retrieval date, the URLs, the counts and the pack's SHA-256, the provenance
// and licence of the packed stations, the packed stations without published
// datums (MSL-only), and every skipped station with its reason. Stations,
// groups and skipped stations are sorted, so the same inputs in any order
// give the same text.
func sourceMarkdown(r *result, base string, retrieved time.Time, packSHA256 string) string {
	base = strings.TrimSuffix(base, "/")
	var b strings.Builder
	stations := append([]*tide.Station(nil), r.Stations...)
	sort.Slice(stations, func(i, j int) bool { return stations[i].ID < stations[j].ID })
	var noDatums []*tide.Station
	for _, s := range stations {
		if mslOnly(s) {
			noDatums = append(noDatums, s)
		}
	}

	b.WriteString("# NOAA tide stations\n\n")
	fmt.Fprintf(&b, "NOAA CO-OPS harmonic tide stations, retrieved %s from the NOAA CO-OPS metadata API (mdapi) by `cmd/ntstations` (`task stations:update`).\n",
		retrieved.UTC().Format("2006-01-02"))
	b.WriteString("Heights are meters; datum levels are relative to each station's station datum (STND)")
	if len(noDatums) > 0 {
		b.WriteString(", except at the stations without published datums, whose only level is MSL")
	}
	b.WriteString(".\n")

	b.WriteString("\n## URLs\n\n")
	fmt.Fprintf(&b, "- Station list: `%s/stations.json?type=harcon`\n", base)
	fmt.Fprintf(&b, "- Harmonic constituents, per station: `%s/stations/{id}/harcon.json?units=metric`\n", base)
	fmt.Fprintf(&b, "- Datums, per station: `%s/stations/{id}/datums.json?units=metric`\n", base)
	if ids := metadataIDs(r.Raw); len(ids) > 0 {
		fmt.Fprintf(&b, "- Station metadata, for the test data of %s only: `%s/stations/{id}.json`\n", strings.Join(ids, ", "), base)
	}

	b.WriteString("\n## Counts\n\n")
	fmt.Fprintf(&b, "- Listed: %d\n- Packed: %d\n  - MSL-only (no published datums): %d\n- Skipped: %d\n- Pack SHA-256: `%s`\n",
		len(r.Stations)+len(r.Skipped), len(r.Stations), len(noDatums), len(r.Skipped), packSHA256)

	b.WriteString("\n## Provenance and licence\n\n")
	b.WriteString("| Group | Stations | Operator or programme | Status |\n|---|---|---|---|\n")
	var us []*tide.Station
	others := map[string][]*tide.Station{} // by group name
	for _, s := range stations {
		switch {
		case usState(s.Region):
			us = append(us, s)
		case s.Region == "":
			others["(not stated)"] = append(others["(not stated)"], s)
		default:
			others[s.Region] = append(others[s.Region], s)
		}
	}
	if len(us) > 0 {
		fmt.Fprintf(&b, "| %s | %d | %s | %s |\n", usGroup, len(us), operators(us, r.Affiliations), usStatus)
	}
	groups := make([]string, 0, len(others))
	for g := range others {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	for _, g := range groups {
		names := make([]string, len(others[g]))
		for i, s := range others[g] {
			names[i] = s.ID + " " + s.Name
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", cell(g), cell(strings.Join(names, "; ")), operators(others[g], r.Affiliations), otherStatus)
	}

	b.WriteString("\n## Stations without published datums\n\n")
	if len(noDatums) == 0 {
		b.WriteString("None.\n")
	} else {
		b.WriteString("NOAA publishes harmonic constituents for these stations but no datums, so they are packed with MSL as their only level: their heights are relative to mean sea level, and their station datum is unknown.\n\n")
		b.WriteString("| ID | Name | State |\n|---|---|---|\n")
		for _, s := range noDatums {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", cell(s.ID), cell(s.Name), cell(s.Region))
		}
	}

	b.WriteString("\n## Skipped stations\n\n")
	if len(r.Skipped) == 0 {
		b.WriteString("None.\n")
		return b.String()
	}
	skips := append([]skipped(nil), r.Skipped...)
	sort.Slice(skips, func(i, j int) bool {
		if skips[i].ID != skips[j].ID {
			return skips[i].ID < skips[j].ID
		}
		return skips[i].Reason < skips[j].Reason
	})
	b.WriteString("| ID | Name | State | Reason |\n|---|---|---|---|\n")
	for _, s := range skips {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", cell(s.ID), cell(s.Name), cell(s.State), cell(s.Reason))
	}
	return b.String()
}

// operators returns the distinct non-empty affiliations of stations, sorted
// and joined, or "not stated".
func operators(stations []*tide.Station, affiliations map[string]string) string {
	seen := map[string]bool{}
	var list []string
	for _, s := range stations {
		if a := affiliations[s.ID]; a != "" && !seen[a] {
			seen[a] = true
			list = append(list, a)
		}
	}
	if len(list) == 0 {
		return "not stated"
	}
	sort.Strings(list)
	return cell(strings.Join(list, ", "))
}

// metadataIDs returns the sorted ids whose stations/{id}.json is in raw.
func metadataIDs(raw map[string][]byte) []string {
	var ids []string
	for k := range raw {
		if id, ok := strings.CutSuffix(k, "/station.json"); ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

var cellEscaper = strings.NewReplacer("|", `\|`, "\r", " ", "\n", " ")

// cell escapes s for a Markdown table cell.
func cell(s string) string { return cellEscaper.Replace(s) }
