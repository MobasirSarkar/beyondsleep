package watch_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/MobasirSarkar/beyondsleep/internal/watch"
)

const (
	toolLine   = `{"type":"assistant","message":{"content":[{"type":"text","text":"Reading the plan"},{"type":"tool_use","name":"Bash","input":{"command":"mix test"}}]}}` + "\n"
	resultLine = `{"type":"result","subtype":"success","is_error":false,"total_cost_usd":1.255}` + "\n"
)

func TestFollowPrintsToolsTextAndTheEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.jsonl")
	if err := os.WriteFile(path, []byte(`{"type":"system","subtype":"init"}`+"\nnot json\n"+toolLine+resultLine), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := watch.Follow(t.Context(), watch.FollowRequest{Path: path, Out: &out}); err != nil {
		t.Fatal(err)
	}
	want := "  Reading the plan\n▸ Bash  mix test\n■ finished · $1.26\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

func TestFollowWaitsForLinesStillBeingWritten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "run.jsonl")
		half := len(toolLine) / 2
		if err := os.WriteFile(path, []byte(toolLine[:half]), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		var done sync.WaitGroup
		done.Go(func() {
			if err := watch.Follow(t.Context(), watch.FollowRequest{Path: path, Out: &out}); err != nil {
				t.Error(err)
			}
		})
		synctest.Wait()
		if out.Len() != 0 {
			t.Fatalf("a half line printed: %q", out.String())
		}
		file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.WriteString(toolLine[half:] + resultLine)
		_ = file.Close()
		done.Wait()
		if !strings.Contains(out.String(), "▸ Bash  mix test") || !strings.HasSuffix(out.String(), "■ finished · $1.26\n") {
			t.Errorf("got %q", out.String())
		}
	})
}

func TestFollowStopsWithItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "run.jsonl")
		if err := os.WriteFile(path, []byte(toolLine), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		var done sync.WaitGroup
		done.Go(func() {
			if err := watch.Follow(ctx, watch.FollowRequest{Path: path, Out: &bytes.Buffer{}}); err != nil {
				t.Error(err)
			}
		})
		synctest.Wait()
		cancel()
		done.Wait()
	})
}

func TestFollowNamesAMissingLog(t *testing.T) {
	err := watch.Follow(t.Context(), watch.FollowRequest{Path: filepath.Join(t.TempDir(), "none.jsonl"), Out: &bytes.Buffer{}})
	if _, typed := errors.AsType[*watch.FollowError](err); !typed {
		t.Fatalf("got %v", err)
	}
}
