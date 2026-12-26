package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestRunRefusesBadUsage(t *testing.T) {
	for name, args := range map[string][]string{
		"no command":      nil,
		"unknown command": {"deploy"},
		"init no repo":    {"init", "base"},
		"init no folder":  {"init", "--repo", "acme/api"},
		"init bad repo":   {"init", "--repo", "acme", "base"},
		"doctor extra":    {"doctor", "base"},
		"start no file":   {"start"},
		"start two files": {"start", "a.md", "b.md"},
		"bug no problem":  {"bug"},
		"watch no log":    {"watch"},
		"resume no note":  {"resume", "digest"},
		"resume bad flag": {"resume", "--deadline", "3", "digest", "fixed"},
		"close no reason": {"done", "digest"},
		"done no reason":  {"done", "--pr", "470", "digest"},
		"events extra":    {"events", "api"},
		"events bad id":   {"events", "--after", "yesterday"},
		"pushed too few":  {"pushed", "base", "main"},
		"unknown flag":    {"status", "--force"},
	} {
		t.Run(name, func(t *testing.T) {
			err := run(t.Context(), args, &bytes.Buffer{})
			if _, usage := errors.AsType[*UsageError](err); !usage {
				t.Fatalf("got %v, want *UsageError", err)
			}
		})
	}
}

func TestInitMakesAGitRepoAndRefusesToRunTwice(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "base")
	args := []string{"init", "--repo", "acme/api", dir}
	var out bytes.Buffer
	if err := run(t.Context(), args, &out); err != nil {
		t.Fatal(err)
	}
	head, err := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
	if err != nil || string(head) != "ref: refs/heads/main\n" {
		t.Errorf("HEAD: got %q, %v", head, err)
	}
	if !strings.Contains(out.String(), dir) {
		t.Errorf("output: got %q", out.String())
	}
	if err := run(t.Context(), args, &bytes.Buffer{}); err == nil {
		t.Error("a second init must refuse")
	}
}

func TestBugNeedsARunningPlayer(t *testing.T) {
	t.Setenv(socketEnv, "")
	t.Setenv(runTokenEnv, "")
	if err := run(t.Context(), []string{"bug", "gh", "is", "logged", "out"}, &bytes.Buffer{}); err == nil {
		t.Fatal("want an error outside a player")
	}
}

func TestStartReadsOnlyInsideTheCurrentFolder(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv(stateHomeEnv, t.TempDir())
	for _, path := range []string{outside, "../" + filepath.Base(outside)} {
		if err := run(t.Context(), []string{"start", path}, &bytes.Buffer{}); err == nil {
			t.Errorf("%s: want an error", path)
		}
	}
	if err := os.Symlink(outside, "linked.md"); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"start", "linked.md"}, &bytes.Buffer{}); err == nil {
		t.Error("symlink out of the folder: want an error")
	}
}

func TestStateFolderMustBePrivate(t *testing.T) {
	base := t.TempDir()
	t.Setenv(stateHomeEnv, base)
	if err := os.Mkdir(filepath.Join(base, stateFolderName), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := stateFolder(); err == nil {
		t.Fatal("want an error for a 0750 state folder")
	}
	if err := os.Chmod(filepath.Join(base, stateFolderName), stateFolderMode); err != nil {
		t.Fatal(err)
	}
	if _, err := stateFolder(); err != nil {
		t.Fatal(err)
	}
}

func TestStartRefusesAPipeWithoutBlocking(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(stateHomeEnv, t.TempDir())
	if err := syscall.Mkfifo("pipe.md", 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	var running sync.WaitGroup
	running.Go(func() { done <- run(t.Context(), []string{"start", "pipe.md"}, &bytes.Buffer{}) })
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("start blocked on a named pipe")
	}
	running.Wait()
}
