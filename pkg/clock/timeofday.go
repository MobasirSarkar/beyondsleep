package clock

import (
	"fmt"
	"time"
)

type TimeOfDay struct{ minutes int }

type Zone struct{ location *time.Location }

type ParseError struct {
	Input  string
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("clock: %q: %s", e.Input, e.Reason)
}

func ParseTimeOfDay(raw string) (TimeOfDay, error) {
	parsed, err := time.Parse("15:04", raw)
	if err != nil || len(raw) != len("15:04") {
		return TimeOfDay{}, &ParseError{Input: raw, Reason: "use 24-hour HH:MM"}
	}
	return TimeOfDay{minutes: parsed.Hour()*60 + parsed.Minute()}, nil
}

func (t TimeOfDay) Next(after time.Time, zone Zone) time.Time {
	local := after.In(zone.Location())
	candidate := time.Date(local.Year(), local.Month(), local.Day(), t.minutes/60, t.minutes%60, 0, 0, zone.Location())
	if !candidate.After(local) {
		candidate = candidate.AddDate(0, 0, 1)
	}
	return candidate
}

func (t TimeOfDay) Latest(atOrBefore time.Time, zone Zone) time.Time {
	local := atOrBefore.In(zone.Location())
	candidate := time.Date(local.Year(), local.Month(), local.Day(), t.minutes/60, t.minutes%60, 0, 0, zone.Location())
	if candidate.After(local) {
		candidate = candidate.AddDate(0, 0, -1)
	}
	return candidate
}

func (t TimeOfDay) String() string {
	return fmt.Sprintf("%02d:%02d", t.minutes/60, t.minutes%60)
}

func ParseZone(raw string) (Zone, error) {
	if raw == "" || raw == "Local" {
		return Zone{}, &ParseError{Input: raw, Reason: "use an IANA zone such as Europe/London"}
	}
	location, err := time.LoadLocation(raw)
	if err != nil {
		return Zone{}, &ParseError{Input: raw, Reason: "unknown time zone"}
	}
	return Zone{location: location}, nil
}

func SystemZone() Zone {
	return Zone{location: time.Local}
}

func (z Zone) Location() *time.Location {
	return z.location
}

func (z Zone) String() string {
	return z.Location().String()
}
