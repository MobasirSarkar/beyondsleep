package stream_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/stream"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestAnEventIsOneLineThatReadsBack(t *testing.T) {
	sent := stream.Event{Kind: stream.KindMerge, ID: "019b0a00-0000-7000-8000-00000000000a", At: "2026-12-22T10:00:00Z", Repo: "api", Branch: "main", From: strings.Repeat("a", 40), To: strings.Repeat("b", 40), PR: 12}
	var out bytes.Buffer
	if err := stream.Write(&out, sent); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\n") != 1 || !strings.HasSuffix(out.String(), "\n") {
		t.Fatalf("got %q", out.String())
	}
	got, err := stream.Parse(bytes.TrimSpace(out.Bytes()))
	if err != nil || got != sent {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, raw := range []string{``, `{}`, `{"kind":"deploy","at":"x"}`, `{"kind":"push","at":"x","admin":true}`, `{"kind":"push","kind":"merge","at":"x"}`} {
		if _, err := stream.Parse([]byte(raw)); err == nil {
			t.Errorf("%s: want an error", raw)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(`{"kind":"push","id":"x","at":"x","repo":"api"}`)
	f.Fuzz(func(t *testing.T, raw string) {
		event, err := stream.Parse([]byte(raw))
		if err != nil {
			return
		}
		var out bytes.Buffer
		if err := stream.Write(&out, event); err != nil {
			t.Fatal(err)
		}
		if again, err := stream.Parse(out.Bytes()); err != nil || again != event {
			t.Fatalf("%q read back as %+v, %v", raw, again, err)
		}
	})
}
