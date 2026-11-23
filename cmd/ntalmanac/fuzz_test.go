// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// FuzzCLI feeds arbitrary flag sequences into the ntalmanac CLI entrypoint. It
// never panics, returns a documented exit code (0, 1, or 2), and writes nothing
// to stdout on error.
func FuzzCLI(f *testing.F) {
	f.Add("-date\x002026-06-12")
	f.Add("-date\x002026-06-12\x00-at\x0022:30\x00-datum\x00MSL")
	f.Add("-days\x002\x00-datum\x00NAVD88")
	f.Add("-station\x009999999")
	f.Add("-bogus")

	now := func() time.Time { return time.Date(2026, 6, 12, 16, 0, 0, 0, time.UTC) }
	f.Fuzz(func(t *testing.T, raw string) {
		var args []string
		if raw != "" {
			args = strings.Split(raw, "\x00")
			if len(args) > 12 {
				args = args[:12]
			}
			// Cap -days during fuzzing so a random "-days 9999999" does not spin for seconds.
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "-days" || args[i] == "--days" {
					if len(args[i+1]) > 1 {
						args[i+1] = args[i+1][:1]
					}
				}
			}
		}
		var so, se bytes.Buffer
		code := run(args, &so, &se, now)
		if code != 0 && code != 1 && code != 2 {
			t.Fatalf("unexpected exit code %d for args %q", code, args)
		}
		if code != 0 && so.Len() != 0 {
			t.Fatalf("non-zero exit %d wrote to stdout: %q", code, so.String())
		}
	})
}
