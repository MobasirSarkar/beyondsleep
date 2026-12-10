package clock_test

import (
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/clock"
)

func TestNextIsTheNextOccurrenceInTheZone(t *testing.T) {
	kolkata, err := clock.ParseZone("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	seven, err := clock.ParseTimeOfDay("07:00")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct{ after, want string }{
		"later today":   {"2026-12-10T23:00:00+05:30", "2026-12-11T07:00:00+05:30"},
		"earlier today": {"2026-12-11T06:59:00+05:30", "2026-12-11T07:00:00+05:30"},
		"exactly now":   {"2026-12-11T07:00:00+05:30", "2026-12-12T07:00:00+05:30"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			after, _ := time.Parse(time.RFC3339, tc.after)
			if got := seven.Next(after, kolkata).Format(time.RFC3339); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	for _, raw := range []string{"7:00", "24:00", "07:60", "0700", "", "07:00:00"} {
		if _, err := clock.ParseTimeOfDay(raw); err == nil {
			t.Errorf("time of day %q: want an error", raw)
		}
	}
	for _, raw := range []string{"", "Local", "Mars/Olympus", "../../etc/passwd"} {
		if _, err := clock.ParseZone(raw); err == nil {
			t.Errorf("zone %q: want an error", raw)
		}
	}
}
