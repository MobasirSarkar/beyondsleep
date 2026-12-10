package serve

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/wire"
)

func TestSocket(t *testing.T) {
	h := newHarness(t, 1)
	socketPath := filepath.Join(t.TempDir(), "beyond.sock")
	h.server.deps.SocketPath = socketPath
	ctx, cancel := context.WithCancel(t.Context())
	var serving sync.WaitGroup
	serving.Go(func() { _ = h.server.ServeSocket(ctx) })
	t.Cleanup(func() { cancel(); serving.Wait() })
	waitForSocket(t, socketPath)

	info, err := os.Stat(socketPath)
	if err != nil || info.Mode().Perm() != socketMode {
		t.Fatalf("socket mode: %v, %v", info.Mode().Perm(), err)
	}

	mission := "---\nrepo: api\nby: \"" + time.Now().Add(3*time.Hour).UTC().Format(time.RFC3339) + "\"\n---\n# Digest\n## Why\nAsked.\n## Done when\n- a digest is sent\n"
	if _, err := wire.Send(t.Context(), socketPath, wire.Request{Kind: wire.KindStart, Slug: "digest.md", File: mission}); err != nil {
		t.Fatalf("start: %v", err)
	}
	h.mission(t, "digest")

	cases := map[string]wire.Request{
		"duplicate start":      {Kind: wire.KindStart, Slug: "digest", File: mission},
		"path in slug":         {Kind: wire.KindStart, Slug: "../etc/passwd", File: mission},
		"unknown repo":         {Kind: wire.KindStart, Slug: "other", File: strings.Replace(mission, "repo: api", "repo: nope", 1)},
		"bug without a run":    {Kind: wire.KindBug, Token: "guessed", Problem: "gh is broken"},
		"bug with no problem":  {Kind: wire.KindBug, Token: "x"},
		"control characters":   {Kind: wire.KindBug, Token: "x", Problem: "ok\x1b[31m"},
		"unknown request kind": {Kind: "approve"},
	}
	for name, request := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := wire.Send(t.Context(), socketPath, request)
			if _, remote := errors.AsType[*wire.RemoteError](err); !remote {
				t.Fatalf("got %v, want *wire.RemoteError", err)
			}
		})
	}

	t.Run("unknown fields are refused", func(t *testing.T) {
		response := rawExchange(t, socketPath, `{"kind":"start","slug":"x","admin":true}`)
		if !strings.Contains(response, `"status":"error"`) {
			t.Fatalf("got %s", response)
		}
	})
	t.Run("oversized request is refused", func(t *testing.T) {
		response := rawExchange(t, socketPath, `{"kind":"bug","problem":"`+strings.Repeat("a", wire.MaxMessageBytes)+`"}`)
		if !strings.Contains(response, `"status":"error"`) {
			t.Fatalf("got %s", response)
		}
	})
}

func TestSocketRefusesToReplaceAFile(t *testing.T) {
	h := newHarness(t, 1)
	path := filepath.Join(t.TempDir(), "beyond.sock")
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.server.deps.SocketPath = path
	if err := h.server.ServeSocket(t.Context()); err == nil {
		t.Fatal("want an error")
	}
	if body, _ := os.ReadFile(path); string(body) != "keep" {
		t.Fatal("the file was replaced")
	}
}

func waitForSocket(t *testing.T, path string) {
	t.Helper()
	for range 200 {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("socket never appeared")
}

func rawExchange(t *testing.T, path, body string) string {
	t.Helper()
	var dialer net.Dialer
	conn, err := dialer.DialContext(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(wire.Deadline))
	if _, err := conn.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	_ = conn.(*net.UnixConn).CloseWrite()
	reply := make([]byte, 4096)
	n, _ := conn.Read(reply)
	return string(reply[:n])
}
