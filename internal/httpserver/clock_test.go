// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"testing"
	"time"
)

// The start of the clock is noon in Berlin at every time of day, so a few looks do not pass midnight.
func TestClockStartsAtNoon(t *testing.T) {
	t.Parallel()
	berlin := mustZone(t, "Europe/Berlin")
	for name, tc := range map[string]struct{ now, want string }{
		"shortly before midnight": {"2026-12-25T23:30:00+01:00", "2026-12-25T12:00:00+01:00"},
		"shortly after midnight":  {"2026-12-26T00:10:00+01:00", "2026-12-25T12:00:00+01:00"},
		"other day in UTC":        {"2026-07-01T22:30:00Z", "2026-07-01T12:00:00+02:00"},
		"at noon":                 {"2026-12-25T12:00:00+01:00", "2026-12-25T12:00:00+01:00"},
		"clocks go forward":       {"2026-03-29T03:30:00+02:00", "2026-03-28T12:00:00+01:00"},
		"clocks go back":          {"2026-10-25T23:30:00+01:00", "2026-10-25T12:00:00+01:00"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			now, err := time.Parse(time.RFC3339, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			if got := lastNoon(now, berlin).Format(time.RFC3339); got != tc.want {
				t.Errorf("start %s, want %s", got, tc.want)
			}
		})
	}
}
