package intake_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/intake"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestListSeesOnlyMissionFilesPushedToMain(t *testing.T) {
	base := cloneWith(t, map[string]string{
		"missions/digest.md":         "# Digest\n",
		"missions/drafts/later.md":   "# Later\n",
		"missions/.gitkeep":          "",
		"missions/notes.txt":         "not a mission\n",
		"missions/Bad Name.md":       "# Bad\n",
		"elsewhere/not-a-mission.md": "# Elsewhere\n",
	})
	write(t, filepath.Join(base, "missions", "untracked.md"), "# Untracked\n")
	write(t, filepath.Join(base, "missions", "unpushed.md"), "# Unpushed\n")
	git(t, base, "add", "missions/unpushed.md")
	git(t, base, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "local only")

	source := intake.NewSource("git", base, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()})
	listing, err := source.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range listing.Entries {
		names = append(names, entry.Slug.String())
	}
	if !slices.Equal(names, []string{"digest"}) {
		t.Fatalf("entries: %v", names)
	}
	if len(listing.Rejected) != 1 || listing.Rejected[0].Name.String() != "Bad Name.md" || listing.Rejected[0].Err == nil {
		t.Fatalf("rejected: %+v", listing.Rejected)
	}
	raw, err := source.Read(t.Context(), listing.Entries[0])
	if err != nil || string(raw) != "# Digest\n" {
		t.Fatalf("read: %q, %v", raw, err)
	}
}

func TestListFailsWithoutAPushedMain(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "--quiet", "--initial-branch=main")
	source := intake.NewSource("git", dir, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()})
	if _, err := source.List(t.Context()); err == nil {
		t.Fatal("a repo with no origin/main must be an error, not an empty list")
	}
}

func cloneWith(t *testing.T, files map[string]string) string {
	t.Helper()
	origin := filepath.Join(t.TempDir(), "origin.git")
	seed := t.TempDir()
	git(t, "", "init", "--quiet", "--bare", "--initial-branch=main", origin)
	git(t, seed, "init", "--quiet", "--initial-branch=main")
	for path, text := range files {
		write(t, filepath.Join(seed, path), text)
	}
	git(t, seed, "add", "-A")
	git(t, seed, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "seed")
	git(t, seed, "push", "--quiet", origin, "main")
	base := filepath.Join(t.TempDir(), "base")
	git(t, "", "clone", "--quiet", origin, base)
	return base
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}
