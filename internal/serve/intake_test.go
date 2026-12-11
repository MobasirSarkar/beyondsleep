package serve

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

type baseRepo struct {
	seed  string
	clone string
}

type lockedBuffer struct {
	lock sync.Mutex
	buf  bytes.Buffer
}

func TestAMissionPushedToMainStartsOnce(t *testing.T) {
	h := newHarness(t, 1)
	h.base.push(t, map[string]string{"missions/digest.md": validMission(), "missions/drafts/later.md": validMission()})

	h.step(t, "Playing")
	restarted := New(h.server.deps)
	restarted.tick(t.Context())
	restarted.players.Wait()

	limit, err := sqlite.ParseRecentLimit(10)
	if err != nil {
		t.Fatal(err)
	}
	list, err := h.store.Reader.RecentMissions(t.Context(), limit)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Missions) != 1 || list.Missions[0].File.Slug.String() != "digest" {
		t.Fatalf("missions: %+v", list.Missions)
	}
	if strings.Contains(h.logs.String(), "level=ERROR") {
		t.Fatalf("a known mission must be skipped quietly:\n%s", h.logs.String())
	}
}

func TestABrokenMissionFileIsReportedOnceUntilFixed(t *testing.T) {
	h := newHarness(t, 1)
	h.base.push(t, map[string]string{"missions/digest.md": "---\nrepo: api\n---\n# Digest\n", "missions/Bad Name.md": validMission()})

	h.server.tick(t.Context())
	h.server.tick(t.Context())
	for _, file := range []string{"file=digest.md", `file="Bad Name.md"`} {
		if got := strings.Count(h.logs.String(), file); got != 1 {
			t.Fatalf("%s reported %d times, want 1:\n%s", file, got, h.logs.String())
		}
	}
	if h.lastState(t) != "none" {
		t.Fatal("a broken file must not queue a mission")
	}

	h.base.push(t, map[string]string{"missions/digest.md": validMission()})
	h.step(t, "Playing")
}

func newBaseRepo(t *testing.T) baseRepo {
	t.Helper()
	origin := filepath.Join(t.TempDir(), "base.git")
	base := baseRepo{seed: t.TempDir()}
	runGit(t, "", "init", "--quiet", "--bare", "--initial-branch=main", origin)
	runGit(t, base.seed, "init", "--quiet", "--initial-branch=main")
	runGit(t, base.seed, "remote", "add", "origin", origin)
	base.push(t, map[string]string{"README.md": "base\n"})
	base.clone = filepath.Join(t.TempDir(), "base")
	runGit(t, "", "clone", "--quiet", origin, base.clone)
	return base
}

func (b baseRepo) push(t *testing.T, files map[string]string) {
	t.Helper()
	for path, text := range files {
		full := filepath.Join(b.seed, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, b.seed, "add", "-A")
	runGit(t, b.seed, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "push")
	runGit(t, b.seed, "push", "--quiet", "origin", "main")
	if b.clone != "" {
		runGit(t, b.clone, "fetch", "--quiet", "origin")
	}
}

func validMission() string {
	return "---\nrepo: api\nby: \"" + time.Now().Add(3*time.Hour).UTC().Format(time.RFC3339) + "\"\n---\n# Digest\n## Why\nAsked.\n## Done when\n- a digest is sent\n- CI is green\n"
}

func gitEnv(t *testing.T) []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.buf.String()
}
