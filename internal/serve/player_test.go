package serve

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
)

const tabReportWait = 10 * time.Second

// TestBeyondPlayerInATab runs the real beyond player binary against the real
// socket. Its Claude is testdata/fakeclaude, which runs the status line and
// hooks from its own namespace the way Claude Code does. The first tab is
// closed by hand, as Orca does it: SIGTERM to beyond player. The second ends a
// turn while a command still runs, wakes by itself and then finishes.
func TestBeyondPlayerInATab(t *testing.T) {
	h, viewer, _ := tabHarness(t)
	bin := buildPlayerBinaries(t)
	h.server.deps.SocketPath = filepath.Join(bin, "s")
	h.server.deps.Watching = WatchingIn{Viewer: viewer, Runs: h.server.deps.Watching.(WatchingIn).Runs, Players: PlayersInTab{Beyond: filepath.Join(bin, "beyond")}}
	serveSocket(t, h.server)
	h.addMission(t, "digest")

	var players []*exec.Cmd
	viewer.onOpen = func(request orca.OpenRequest) {
		command := request.Command.(orca.RunPlayer)
		player := exec.CommandContext(t.Context(), filepath.Join(bin, "beyond"), "player", "--socket", command.Socket, command.Token)
		player.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
		if err := player.Start(); err != nil {
			t.Error(err)
			return
		}
		players = append(players, player)
		if len(players) > 1 {
			return
		}
		held, _ := h.server.panes.byToken(ParseRunToken(command.Token))
		if !costReported(held) {
			t.Error("the player's status line never reported a cost")
			return
		}
		_ = player.Process.Signal(syscall.SIGTERM)
	}
	t.Cleanup(func() {
		for _, player := range players {
			_ = player.Process.Signal(syscall.SIGTERM)
			_ = player.Wait()
		}
	})

	h.step(t, "Playing")
	first := players[0]
	if err := first.Wait(); err != nil {
		t.Errorf("beyond player must report the closed tab and exit cleanly: %v", err)
	}
	h.tick(t, "digest", "Playing")
	waitsForItsWork(t, h)
	if len(players) != 2 {
		t.Fatalf("got %d tabs; a closed tab is resumed in a new one", len(players))
	}
	if spent := spentOn(t, h, "digest"); spent != "0.75" {
		t.Errorf("spend: got %s, want the cost the closed tab's status line reported", spent)
	}
	h.tick(t, "digest", "Waiting")
	if work := h.mission(t, "digest").State.(engine.Waiting).Work.String(); work != "1 command" {
		t.Errorf("work: got %q", work)
	}

	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	if err := os.WriteFile(filepath.Join(bin, "woken"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.server.players.Wait()
	h.step(t, "WaitingCI")
	if spent := spentOn(t, h, "digest"); spent != "1.50" {
		t.Errorf("spend: got %s, want both runs", spent)
	}
}

func costReported(held *pane) bool {
	deadline := time.NewTimer(tabReportWait)
	defer deadline.Stop()
	for held.costCents.Load() == 0 {
		select {
		case <-held.wake:
		case <-deadline.C:
			return false
		}
	}
	return true
}

func buildPlayerBinaries(t *testing.T) string {
	t.Helper()
	// A socket path must stay under 108 bytes, which t.TempDir can pass.
	bin, err := os.MkdirTemp("", "bs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(bin) })
	for target, source := range map[string]string{"beyond": "../../cmd/beyond", "claude": "../../testdata/fakeclaude"} {
		build := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(bin, target), source)
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v: %s", target, err, output)
		}
	}
	return bin
}

func serveSocket(t *testing.T, server *Server) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	var listening sync.WaitGroup
	listening.Go(func() {
		if err := server.ServeSocket(ctx); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(func() { stop(); listening.Wait() })
	deadline := time.NewTimer(tabReportWait)
	defer deadline.Stop()
	for {
		if _, err := os.Stat(server.deps.SocketPath); err == nil {
			return
		}
		select {
		case <-deadline.C:
			t.Fatal("serve never listened")
		case <-time.After(10 * time.Millisecond):
		}
	}
}
