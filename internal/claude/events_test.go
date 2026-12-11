package claude_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
)

func TestParseEvents(t *testing.T) {
	cases := map[string]struct {
		line string
		want []claude.Event
	}{
		"text and tool":   {`{"type":"assistant","message":{"content":[{"type":"text","text":"Reading"},{"type":"tool_use","name":"Edit","input":{"file_path":"lib/a.ex"}}]}}`, []claude.Event{claude.SaidText{Text: "Reading"}, claude.UsedTool{Name: "Edit", Detail: "lib/a.ex"}}},
		"first line only": {`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"a\nb"}}]}}`, []claude.Event{claude.UsedTool{Name: "Bash", Detail: "a"}}},
		"control chars":   {`{"type":"assistant","message":{"content":[{"type":"text","text":"hi\u001b[2Jthere"}]}}`, []claude.Event{claude.SaidText{Text: "hi?[2Jthere"}}},
		"string content":  {`{"type":"assistant","message":{"content":"plain"}}`, []claude.Event{claude.OtherEvent{}}},
		"system":          {`{"type":"system","subtype":"init"}`, []claude.Event{claude.OtherEvent{}}},
		"blank":           {"  ", []claude.Event{claude.OtherEvent{}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			events, err := claude.ParseEvents([]byte(c.line))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(events, c.want) {
				t.Errorf("got %#v, want %#v", events, c.want)
			}
		})
	}
}

func TestParseEventsEndsOnTheResult(t *testing.T) {
	events, err := claude.ParseEvents([]byte(`{"type":"result","subtype":"error_max_budget_usd","is_error":true,"total_cost_usd":2}`))
	if err != nil || len(events) != 1 {
		t.Fatalf("got %v, %v", events, err)
	}
	ended, isEnd := events[0].(claude.Ended)
	if _, spent := ended.Result.Exit.(claude.BudgetSpent); !isEnd || !spent {
		t.Fatalf("got %#v", events[0])
	}
}

func TestParseEventsRejectsNonJSON(t *testing.T) {
	if _, err := claude.ParseEvents([]byte("warning: not json")); err == nil {
		t.Fatal("want an error")
	}
}

func TestMirrorGetsTheStreamAndCannotBreakTheRun(t *testing.T) {
	var copied bytes.Buffer
	invocation := play(t, claude.NewSession{})
	invocation.Mirror = claude.MirrorTo{Writer: &copied}
	if _, finished := run(t, "chatty", invocation).Exit.(claude.Finished); !finished {
		t.Fatal("want Finished")
	}
	if !strings.Contains(copied.String(), `"name":"Bash"`) || !strings.Contains(copied.String(), `"type":"result"`) {
		t.Errorf("mirror: %q", copied.String())
	}
	invocation.Mirror = claude.MirrorTo{Writer: failingWriter{}}
	if _, finished := run(t, "chatty", invocation).Exit.(claude.Finished); !finished {
		t.Fatal("a failing mirror must not end the run")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func FuzzParseEvents(f *testing.F) {
	f.Add([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`))
	f.Add([]byte(`{"type":"result","subtype":"success","total_cost_usd":1}`))
	f.Add([]byte("not json"))
	f.Fuzz(func(t *testing.T, line []byte) {
		events, err := claude.ParseEvents(line)
		if err != nil {
			return
		}
		for _, event := range events {
			switch e := event.(type) {
			case claude.SaidText:
				if strings.ContainsRune(e.Text, 0x1b) {
					t.Fatalf("escape reached the text: %q", e.Text)
				}
			case claude.UsedTool:
				if strings.ContainsAny(e.Name+e.Detail, "\x1b\n") {
					t.Fatalf("unsafe tool line: %#v", e)
				}
			case claude.Ended, claude.OtherEvent:
			}
		}
	})
}
