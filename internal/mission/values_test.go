package mission_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

func TestLivesUseCountsDownThenRunsOut(t *testing.T) {
	lives, err := mission.ParseLives(2)
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	for range 3 {
		switch use := lives.Use().(type) {
		case mission.LivesLeft:
			steps = append(steps, use.Lives.String())
			lives = use.Lives
		case mission.OutOfLives:
			steps = append(steps, "out")
		}
	}
	if got := strings.Join(steps, ","); got != "1,0,out" {
		t.Fatalf("got %s, want 1,0,out", got)
	}
}

func TestParseLivesRejectsOutOfRange(t *testing.T) {
	for _, raw := range []int64{-1, 10} {
		_, err := mission.ParseLives(raw)
		if _, typed := errors.AsType[*mission.ParseError](err); !typed {
			t.Errorf("%d: got %v, want *mission.ParseError", raw, err)
		}
	}
}

func TestDeadlineCheck(t *testing.T) {
	at := time.Date(2026, 12, 11, 7, 0, 0, 0, time.UTC)
	deadline := mission.NewDeadline(at)

	if _, ahead := deadline.Check(at.Add(-time.Minute)).(mission.DeadlineAhead); !ahead {
		t.Error("one minute before: want DeadlineAhead")
	}
	if _, passed := deadline.Check(at).(mission.DeadlinePassed); !passed {
		t.Error("at the deadline: want DeadlinePassed")
	}
	if _, missing := (mission.Deadline{}).Check(at).(mission.DeadlineMissing); !missing {
		t.Error("zero deadline: want DeadlineMissing")
	}
}

func TestParseSlug(t *testing.T) {
	for _, raw := range []string{"daily-digest", "r2", "a"} {
		if _, err := mission.ParseSlug(raw); err != nil {
			t.Errorf("%q: %v", raw, err)
		}
	}
	rejected := []string{"", "-rf", "digest-", "a--b", "Daily", "../etc", "a b", "a/b", strings.Repeat("a", 65), "dígest"}
	for _, raw := range rejected {
		_, err := mission.ParseSlug(raw)
		if _, typed := errors.AsType[*mission.ParseError](err); !typed {
			t.Errorf("%q: got %v, want *mission.ParseError", raw, err)
		}
	}
}

func TestParseDoneWhenLine(t *testing.T) {
	line, err := mission.ParseDoneWhenLine("  CI is green on the pull request \n")
	if err != nil || line.String() != "CI is green on the pull request" {
		t.Fatalf("got %q, %v", line, err)
	}
	for _, raw := range []string{"", "   ", "ok\x1b]0;title\x07", strings.Repeat("x", 501)} {
		_, err := mission.ParseDoneWhenLine(raw)
		if _, typed := errors.AsType[*mission.ParseError](err); !typed {
			t.Errorf("%q: got %v, want *mission.ParseError", raw, err)
		}
	}
}

func FuzzParseSlug(f *testing.F) {
	f.Add("daily-digest")
	f.Add("../../etc/passwd")
	f.Fuzz(func(t *testing.T, raw string) {
		slug, err := mission.ParseSlug(raw)
		if err != nil {
			return
		}
		text := slug.String()
		if strings.ContainsAny(text, "/\\. ") || strings.HasPrefix(text, "-") {
			t.Fatalf("accepted unsafe slug %q", raw)
		}
	})
}

func FuzzParseDoneWhenLine(f *testing.F) {
	f.Add("a digest reaches the team")
	f.Add("\x1b[2J")
	f.Fuzz(func(t *testing.T, raw string) {
		line, err := mission.ParseDoneWhenLine(raw)
		if err != nil {
			return
		}
		if strings.ContainsFunc(line.String(), func(r rune) bool { return r < 0x20 || r == 0x7f }) {
			t.Fatalf("accepted control characters in %q", raw)
		}
	})
}
