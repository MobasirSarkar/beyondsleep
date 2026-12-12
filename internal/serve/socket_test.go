package serve

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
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
	if _, err := Send(t.Context(), socketPath, Request{Kind: KindStart, Slug: "digest.md", File: mission}); err != nil {
		t.Fatalf("start: %v", err)
	}
	h.mission(t, "digest")

	cases := map[string]Request{
		"duplicate start":      {Kind: KindStart, Slug: "digest", File: mission},
		"path in slug":         {Kind: KindStart, Slug: "../etc/passwd", File: mission},
		"unknown repo":         {Kind: KindStart, Slug: "other", File: strings.Replace(mission, "repo: api", "repo: nope", 1)},
		"bug without a run":    {Kind: KindBug, Token: "guessed", Problem: "gh is broken"},
		"bug with no problem":  {Kind: KindBug, Token: "x"},
		"control characters":   {Kind: KindBug, Token: "x", Problem: "ok\x1b[31m"},
		"unknown request kind": {Kind: "approve"},
	}
	for name, request := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Send(t.Context(), socketPath, request)
			if _, remote := errors.AsType[*RemoteError](err); !remote {
				t.Fatalf("got %v, want *RemoteError", err)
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
		response := rawExchange(t, socketPath, `{"kind":"bug","problem":"`+strings.Repeat("a", MaxMessageBytes)+`"}`)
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
	_ = conn.SetDeadline(time.Now().Add(Deadline))
	if _, err := conn.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	_ = conn.(*net.UnixConn).CloseWrite()
	reply := make([]byte, 4096)
	n, _ := conn.Read(reply)
	return string(reply[:n])
}

func TestPlayersCannotStartMissions(t *testing.T) {
	h := newHarness(t, 1)
	socketPath := h.serveSocket(t)
	request := Request{Kind: KindStart, Slug: "child", File: missionText(t)}
	client := startSandboxedClient(t, socketPath, request)
	if got := client.send(t); !strings.Contains(got, "players cannot start missions") {
		t.Fatalf("got %q", got)
	}
	if _, err := Send(t.Context(), socketPath, request); err != nil {
		t.Fatalf("the owner must still be able to start: %v", err)
	}
}

func TestBugNeedsTheTokenOfTheCallersOwnPlayer(t *testing.T) {
	h := newHarness(t, 1)
	socketPath := h.serveSocket(t)
	missionID := h.addMission(t, "victim")
	token := newRunToken()
	request := Request{Kind: KindBug, Token: token.String(), Problem: "gh is logged out"}

	owner := startSandboxedClient(t, socketPath, request)
	thief := startSandboxedClient(t, socketPath, request)
	h.server.tokens.add(token, runRef{Mission: missionID, Run: id.New[id.Run](), Namespace: owner.namespace})

	if got := thief.send(t); !strings.HasPrefix(got, "refused:") {
		t.Fatalf("another player's token was accepted: %q", got)
	}
	if _, err := Send(t.Context(), socketPath, request); err == nil {
		t.Fatal("a token was accepted from outside any player")
	}
	if got := owner.send(t); !strings.HasPrefix(got, "ok:") {
		t.Fatalf("the owning player was refused: %q", got)
	}
}

func TestSocketSurvivesAConnectionFlood(t *testing.T) {
	socketPath := filepath.Join(t.TempDir(), "beyond.sock")
	server := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	server.Env = []string{"PATH=" + os.Getenv("PATH"), helperServerEnv + "=1", helperSocketEnv + "=" + socketPath}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Process.Kill(); _ = server.Wait() })
	waitForSocket(t, socketPath)

	var held []net.Conn
	var dialer net.Dialer
	for range helperFileLimit * 4 {
		conn, err := dialer.DialContext(t.Context(), "unix", socketPath)
		if err != nil {
			break
		}
		held = append(held, conn)
	}
	for _, conn := range held {
		_ = conn.Close()
	}
	// The server frees a flooded caller's slots only once it reads each closed connection.
	var err error
	for range 100 {
		_, err = Send(t.Context(), socketPath, Request{Kind: KindBug, Token: "x", Problem: "p"})
		if _, remote := errors.AsType[*RemoteError](err); remote {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, remote := errors.AsType[*RemoteError](err); !remote {
		t.Fatalf("after %d connections the server did not answer: %v", len(held), err)
	}
	if err := server.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("the server died: %v", err)
	}
}

func TestAFloodingPlayerCannotStarveTheOwner(t *testing.T) {
	h := newHarness(t, 1)
	socketPath := h.serveSocket(t)
	flood := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	flood.Env = []string{"PATH=" + os.Getenv("PATH"), helperFloodEnv + "=1", helperSocketEnv + "=" + socketPath}
	flood.SysProcAttr = sandbox.Attr()
	release, err := flood.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	report, err := flood.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := flood.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = release.Close(); _ = flood.Wait() })
	line, err := bufio.NewReader(report).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "holding") {
		t.Fatalf("flood helper: %q, %v", line, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if _, err := Send(ctx, socketPath, Request{Kind: KindStart, Slug: "during-flood", File: missionText(t)}); err != nil {
		t.Fatalf("the owner was starved by a flooding player: %v", err)
	}
}

func (h *harness) serveSocket(t *testing.T) string {
	t.Helper()
	socketPath := filepath.Join(t.TempDir(), "beyond.sock")
	h.server.deps.SocketPath = socketPath
	ctx, cancel := context.WithCancel(t.Context())
	var serving sync.WaitGroup
	serving.Go(func() { _ = h.server.ServeSocket(ctx) })
	t.Cleanup(func() { cancel(); serving.Wait() })
	waitForSocket(t, socketPath)
	return socketPath
}

func missionText(t *testing.T) string {
	t.Helper()
	return "---\nrepo: api\nby: \"" + time.Now().Add(3*time.Hour).UTC().Format(time.RFC3339) + "\"\n---\n# Digest\n## Why\nAsked.\n## Done when\n- a digest is sent\n"
}
