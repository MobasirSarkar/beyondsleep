package id

import (
	"fmt"
	"uuid"
)

func (e *ParseError) Error() string {
	return fmt.Sprintf("id: %q: %s", e.Input, e.Reason)
}

func New[K Kind]() K {
	return K{value{uuid.NewV7()}}
}

func Parse[K Kind](raw string) (K, error) {
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return K{}, &ParseError{Input: raw, Reason: "not a UUID"}
	}
	if version(parsed) != uuidVersion7 {
		return K{}, &ParseError{Input: raw, Reason: "not a version 7 UUID"}
	}
	return K{value{parsed}}, nil
}

func (v value) String() string {
	return v.uuid.String()
}

func (v value) MarshalText() ([]byte, error) {
	return v.uuid.MarshalText()
}

func (v *value) UnmarshalText(text []byte) error {
	parsed, err := Parse[Event](string(text))
	if err != nil {
		return err
	}
	v.uuid = parsed.uuid
	return nil
}

func version(u uuid.UUID) byte {
	return u[6] >> 4
}
