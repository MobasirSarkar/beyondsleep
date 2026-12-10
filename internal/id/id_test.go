package id_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/MobasirSarkar/beyondsleep/internal/id"
)

func TestNewIsVersion7AndRoundTrips(t *testing.T) {
	session := id.New[id.Session]()

	parsed, err := id.Parse[id.Session](session.String())
	if err != nil {
		t.Fatalf("parse %s: %v", session, err)
	}
	if parsed != session {
		t.Fatalf("round trip: got %s, want %s", parsed, session)
	}
}

func TestNewIsUnique(t *testing.T) {
	seen := map[id.Run]struct{}{}
	for range 1000 {
		run := id.New[id.Run]()
		if _, taken := seen[run]; taken {
			t.Fatalf("duplicate id %s", run)
		}
		seen[run] = struct{}{}
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"empty":     "",
		"not uuid":  "mission-1",
		"version 4": uuid.NewV4().String(),
		"nil":       uuid.Nil().String(),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := id.Parse[id.Mission](raw)
			if _, typed := errors.AsType[*id.ParseError](err); !typed {
				t.Fatalf("got %v, want *id.ParseError", err)
			}
		})
	}
}

func TestTextRoundTrip(t *testing.T) {
	request := id.New[id.Request]()
	text, err := request.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	var decoded id.Request
	if err := decoded.UnmarshalText(text); err != nil {
		t.Fatal(err)
	}
	if decoded != request {
		t.Fatalf("got %s, want %s", decoded, request)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(id.New[id.Event]().String())
	f.Add("")
	f.Add("--version")
	f.Fuzz(func(t *testing.T, raw string) {
		parsed, err := id.Parse[id.Event](raw)
		if err != nil {
			return
		}
		again, err := id.Parse[id.Event](parsed.String())
		if err != nil || again != parsed {
			t.Fatalf("accepted %q but did not round trip", raw)
		}
	})
}
