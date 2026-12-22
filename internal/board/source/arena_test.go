package source_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
)

const (
	firstEvent  = "019b0a00-0000-7000-8000-00000000000a"
	secondEvent = "019b0a00-0000-7000-8000-00000000000b"
)

func TestArenaSyncFollowsPartialPages(t *testing.T) {
	log := fakeSSH(t, map[string]status.Snapshot{
		"":          snapshot("partial", firstEvent, firstEvent),
		firstEvent:  snapshot("complete", secondEvent, secondEvent),
		secondEvent: snapshot("complete", secondEvent),
	})
	arena := mustArena(t, "dev-vm", "beyond")
	got, err := arena.Sync(t.Context(), source.FromTheStart{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Events) != 2 || got.Events[1].ID != secondEvent || got.Page.Next != secondEvent {
		t.Fatalf("merged: %+v", got)
	}
	calls := readLog(t, log)
	if len(calls) != 2 || calls[0] != "-o BatchMode=yes -o ConnectTimeout=10 -- dev-vm cd -- 'beyond' && beyond status --json" || !strings.HasSuffix(calls[1], "--since "+firstEvent) {
		t.Fatalf("ssh calls: %q", calls)
	}
}

func TestArenaRefusesBadInput(t *testing.T) {
	for _, bad := range [][2]string{{"-oProxyCommand=x", "beyond"}, {"dev-vm", "a'b"}, {"dev-vm", "-x"}, {"", "beyond"}} {
		if _, err := source.NewArena(bad[0], bad[1]); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	fakeSSHRaw(t, `{"version":99}`)
	_, err := mustArena(t, "dev-vm", "beyond").Sync(t.Context(), source.FromTheStart{})
	if arenaErr, typed := errors.AsType[*source.ArenaError](err); !typed || arenaErr.Step != "version" {
		t.Fatalf("version: got %v", err)
	}
	fakeSSHRaw(t, `{"version":1,"surprise":true}`)
	_, err = mustArena(t, "dev-vm", "beyond").Sync(t.Context(), source.FromTheStart{})
	if arenaErr, typed := errors.AsType[*source.ArenaError](err); !typed || arenaErr.Step != "decode" {
		t.Fatalf("unknown member: got %v", err)
	}
}

func TestArenaFollowHandsOverEachEventAndSaysWhyItEnded(t *testing.T) {
	line := `{"kind":"mission","id":"` + firstEvent + `","at":"2026-12-22T10:00:00Z","mission":"digest","from":"queued","to":"playing"}`
	for name, test := range map[string]struct{ script, want string }{
		"engine stopped": {"echo '" + line + "'; echo 'beyond serve ended the event stream' >&2; exit 1", "beyond serve ended the event stream"},
		"clean end":      {"echo '" + line + "'", "the event stream ended"},
		"not an event":   {"echo '" + line + "'; echo 'Welcome to Ubuntu'; sleep 30", "unreadable event"},
	} {
		dir := t.TempDir()
		install(t, dir, "#!/bin/sh\necho \"$*\" > "+dir+"/calls.log\n"+test.script+"\n")
		var got []stream.Event
		err := mustArena(t, "dev-vm", "beyond").Follow(t.Context(), func(event stream.Event) error {
			got = append(got, event)
			return nil
		})
		if arenaErr, typed := errors.AsType[*source.ArenaError](err); !typed || arenaErr.Step != "events" || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got %v", name, err)
		}
		if len(got) != 1 || got[0].Mission != "digest" {
			t.Errorf("%s: events %+v", name, got)
		}
		if calls := readLog(t, filepath.Join(dir, "calls.log")); calls[0] != "-o BatchMode=yes -o ConnectTimeout=10 -- dev-vm beyond events" {
			t.Errorf("%s: ssh %q", name, calls)
		}
	}
}

func snapshot(state, next string, events ...string) status.Snapshot {
	built := status.Snapshot{Version: status.Version, Page: status.Page{Next: next, State: state}, Missions: []status.Mission{}, Corrupt: []status.CorruptRow{}}
	for _, event := range events {
		built.Events = append(built.Events, status.Event{ID: event, Cause: status.Cause{Kind: "queued"}})
	}
	return built
}

func fakeSSH(t *testing.T, pages map[string]status.Snapshot) string {
	t.Helper()
	dir := t.TempDir()
	for since, page := range pages {
		raw, err := json.Marshal(page)
		if err != nil {
			t.Fatal(err)
		}
		name := "first.json"
		if since != "" {
			name = since + ".json"
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(dir, "calls.log")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\ncase \"$*\" in\n*--since*) for word in $*; do id=$word; done; cat " + dir + "/$id.json;;\n*) cat " + dir + "/first.json;;\nesac\n"
	install(t, dir, script)
	return log
}

func fakeSSHRaw(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	install(t, dir, "#!/bin/sh\nprintf '%s' '"+body+"'\n")
}

func install(t *testing.T, dir, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
}

func readLog(t *testing.T, log string) []string {
	t.Helper()
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func mustArena(t *testing.T, host, dir string) source.Arena {
	t.Helper()
	arena, err := source.NewArena(host, dir)
	if err != nil {
		t.Fatal(err)
	}
	return arena
}
