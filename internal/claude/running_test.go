package claude_test

import (
	"errors"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
)

// The inputs named "recorded" are what Claude Code 2.1.357 gave a Stop hook,
// with ids and paths shortened.
func TestLeftRunning(t *testing.T) {
	cases := map[string]struct{ raw, want string }{
		"recorded: a background command": {
			`{"session_id":"x","hook_event_name":"Stop","stop_hook_active":false,"last_assistant_message":"Waiting.","background_tasks":[{"id":"b5k9tqg7k","type":"shell","status":"running","description":"Run the full suite","command":"sleep 12; echo SUITE-DONE"}],"session_crons":[]}`,
			"1 command",
		},
		"recorded: a background subagent": {
			`{"session_id":"x","hook_event_name":"Stop","background_tasks":[{"id":"ae6bf0843b4b2b97a","type":"subagent","status":"running","description":"Review group A","agent_type":"general-purpose"}],"session_crons":[]}`,
			"1 subagent",
		},
		"recorded: a monitor and two timers": {
			`{"background_tasks":[{"id":"b4pcgw3uh","type":"monitor","status":"running","description":"wait for a tick","command":"sleep 14; echo tick"}],"session_crons":[{"id":"2d252440","schedule":"53 2 * * *","recurring":false,"prompt":"check CI","loop":true,"next_fire_at":1798080780000},{"id":"6ed9a53a","schedule":"*/7 * * * *","recurring":true,"prompt":"check the build","next_fire_at":1798080630931.7861}]}`,
			"1 monitor, 2 timers",
		},
		"recorded: nothing left":        {`{"hook_event_name":"Stop","background_tasks":[],"session_crons":[]}`, ""},
		"an older Claude names no work": {`{"hook_event_name":"Stop"}`, ""},
		"null lists":                    {`{"background_tasks":null,"session_crons":null}`, ""},
		"ended tasks do not count":      {`{"background_tasks":[{"type":"shell","status":"completed"},{"type":"shell","status":"killed"},{"type":"subagent","status":"failed"},{"type":"monitor","status":"stopped"}]}`, ""},
		"a new kind and a new status":   {`{"background_tasks":[{"type":"teleporter","status":"warming up"},{"type":"MCP task"},{"type":"workflow","status":"running"}]}`, "3 other tasks"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			work, err := claude.LeftRunning([]byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			if work.String() != tc.want {
				t.Errorf("got %q, want %q", work, tc.want)
			}
		})
	}
	for _, raw := range []string{``, `not json`, `[]`, `{"background_tasks":[{"type":"shell","status":"running"}`, `{"background_tasks":"five"}`} {
		if work, err := claude.LeftRunning([]byte(raw)); !errors.Is(err, claude.ErrNoStopInput) || len(work) != 0 {
			t.Errorf("%q: got %v, %v; want ErrNoStopInput", raw, work, err)
		}
	}
}

func FuzzLeftRunning(f *testing.F) {
	f.Add([]byte(`{"background_tasks":[{"type":"shell","status":"running"}],"session_crons":[{"id":"1"}]}`))
	f.Add([]byte(`{"background_tasks":[{"type":"","status":""}]}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		work, err := claude.LeftRunning(raw)
		if err != nil && len(work) != 0 {
			t.Fatal("an unreadable input must name no work")
		}
		if len(work) > engine.MaxRunningWork {
			t.Fatalf("%d entries", len(work))
		}
		for _, kind := range work {
			if _, err := engine.ParseWorkKind(kind.String()); err != nil {
				t.Fatal(err)
			}
		}
	})
}
