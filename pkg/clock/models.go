package clock

import "time"

type TimeOfDay struct{ minutes int }

type Zone struct{ location *time.Location }

type ParseError struct {
	Input  string
	Reason string
}
