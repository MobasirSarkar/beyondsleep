package claude_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

const limitLine = `{"type":"assistant","timestamp":"2026-12-14T18:59:07.007Z","message":{"role":"assistant","content":[{"type":"text","text":"You've hit your 5-hour limit"}]},"apiError":"usage_limit_reached","apiErrorParams":{"rate_limit_info":{"status":"rejected","resetsAt":1797276000,"rateLimitType":"five_hour"}}}`

const replyLine = `{"type":"assistant","timestamp":"2026-12-14T20:00:00Z","message":{"role":"assistant","content":[{"type":"text","text":"done"}]}}`

const userLine = `{"type":"user","timestamp":"2026-12-14T19:00:00Z","message":{"role":"user","content":"go on"}}`

var since = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

func TestUsageOfReadsOnlyTheLastReply(t *testing.T) {
	cases := map[string]struct {
		tail string
		want claude.Usage
	}{
		"limit last":         {`{"cut` + "\n" + replyLine + "\n" + limitLine + "\n" + userLine + "\n", claude.UsageLimitReached{Until: time.Unix(1797276000, 0).UTC()}},
		"limit then a reply": {limitLine + "\n" + replyLine + "\n", claude.UsageLeft{}},
		"no reply":           {userLine, claude.UsageLeft{}},
		"before this run":    {`{"type":"assistant","timestamp":"2026-12-14T11:00:00Z","apiError":"usage_limit_reached"}`, claude.UsageLeft{}},
		"no reset time":      {`{"type":"assistant","timestamp":"2026-12-14T18:00:00Z","apiError":"usage_limit_reached"}`, claude.UsageLimitReached{Until: time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC)}},
	}
	for name, test := range cases {
		if got := claude.UsageOf([]byte(test.tail), since); got != test.want {
			t.Errorf("%s: got %#v, want %#v", name, got, test.want)
		}
	}
}

func TestReadUsageFindsTheTranscriptUnderTheHome(t *testing.T) {
	home := t.TempDir()
	session := id.New[id.Session]()
	path := claude.TranscriptPath(home, "/state/beyond/worktrees/live.kit_2", session)
	if want := filepath.Join(home, "projects", "-state-beyond-worktrees-live-kit-2", session.String()+".jsonl"); path != want {
		t.Fatalf("path %s, want %s", path, want)
	}
	if got, err := claude.ReadUsage(path, since); err != nil || got != (claude.UsageLeft{}) {
		t.Fatalf("missing transcript: %#v, %v", got, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(replyLine+"\n"+limitLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := claude.ReadUsage(path, since); err != nil || got != (claude.UsageLimitReached{Until: time.Unix(1797276000, 0).UTC()}) {
		t.Fatalf("limited transcript: %#v, %v", got, err)
	}
}

func FuzzUsageOf(f *testing.F) {
	f.Add([]byte(limitLine))
	f.Add([]byte(replyLine + "\n" + userLine))
	f.Fuzz(func(t *testing.T, tail []byte) {
		switch claude.UsageOf(tail, since).(type) {
		case claude.UsageLeft, claude.UsageLimitReached:
		default:
			t.Fatal("no usage")
		}
	})
}
