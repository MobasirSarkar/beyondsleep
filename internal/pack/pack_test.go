package pack_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/pack"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func dirs(t *testing.T, raw ...string) []config.PackDir {
	t.Helper()
	parsed := []config.PackDir{}
	for _, r := range raw {
		dir, err := config.ParsePackDir(r)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, dir)
	}
	return parsed
}

func TestPacksBecomePluginDirsAndOneGuidanceFile(t *testing.T) {
	base, state := t.TempDir(), t.TempDir()
	write(t, filepath.Join(base, "packs/team/beyond/guidance.md"), "- Run the migration check before you push.\n")
	write(t, filepath.Join(base, "packs/style/.claude-plugin/plugin.json"), "{}")
	write(t, filepath.Join(base, "packs/infra/beyond/guidance.md"), "\n- Validate before each commit.\n")

	packs, err := pack.Loader{Base: base, Dirs: dirs(t, "packs/team", "packs/style", "packs/infra"), State: state}.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(base, "packs/team"), filepath.Join(base, "packs/style"), filepath.Join(base, "packs/infra")}
	if strings.Join(packs.PluginDirs, "|") != strings.Join(want, "|") {
		t.Errorf("plugin dirs: got %v, want %v", packs.PluginDirs, want)
	}
	file, isFile := packs.Guidance.(claude.GuidanceFile)
	if !isFile {
		t.Fatalf("guidance: got %T, want a file", packs.Guidance)
	}
	joined, err := os.ReadFile(file.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(joined) != "- Run the migration check before you push.\n\n- Validate before each commit.\n" {
		t.Errorf("joined guidance:\n%q", joined)
	}
	info, err := os.Stat(file.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("guidance mode: %v", info.Mode().Perm())
	}
	entries, err := os.ReadDir(state)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("state folder keeps temp files: %v", entries)
	}
}

func TestGuidanceEditsApplyOnTheNextLoad(t *testing.T) {
	base, state := t.TempDir(), t.TempDir()
	guidance := filepath.Join(base, "pack/beyond/guidance.md")
	write(t, guidance, "- first")
	loader := pack.Loader{Base: base, Dirs: dirs(t, "pack"), State: state}
	if _, err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	write(t, guidance, "- second")
	packs, err := loader.Load()
	if err != nil {
		t.Fatal(err)
	}
	joined, err := os.ReadFile(packs.Guidance.(claude.GuidanceFile).Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(joined) != "- second\n" {
		t.Errorf("got %q", joined)
	}
}

func TestPackWithoutGuidanceAddsNoFile(t *testing.T) {
	base, state := t.TempDir(), t.TempDir()
	write(t, filepath.Join(base, "pack/hooks/hooks.json"), "{}")
	packs, err := pack.Loader{Base: base, Dirs: dirs(t, "pack"), State: state}.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, none := packs.Guidance.(claude.NoGuidance); !none {
		t.Errorf("guidance: got %T", packs.Guidance)
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Errorf("state folder: %v", entries)
	}
}

func TestPackWithBossesStopsTheLoad(t *testing.T) {
	base := t.TempDir()
	write(t, filepath.Join(base, "pack/beyond/bosses.yaml"), "- id: prod-tag\n")
	_, err := pack.Loader{Base: base, Dirs: dirs(t, "pack"), State: t.TempDir()}.Load()
	if !errors.Is(err, pack.ErrBossesNotBuilt) {
		t.Fatalf("got %v, want ErrBossesNotBuilt", err)
	}
}

func TestBrokenPacksStopTheLoad(t *testing.T) {
	base := t.TempDir()
	write(t, filepath.Join(base, "file"), "x")
	write(t, filepath.Join(base, "big/beyond/guidance.md"), strings.Repeat("x", 65<<10))
	if err := os.Symlink("/etc", filepath.Join(base, "escape")); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{"missing": "absent", "a file": "file", "too big": "big", "symlink out": "escape"} {
		_, err := pack.Loader{Base: base, Dirs: dirs(t, dir), State: t.TempDir()}.Load()
		if failure, isPack := errors.AsType[*pack.Error](err); !isPack || failure.Pack != dir {
			t.Errorf("%s: got %v", name, err)
		}
	}
	_, err := pack.Loader{Base: base, Dirs: dirs(t, "absent"), State: t.TempDir()}.Load()
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing pack must wrap fs.ErrNotExist: %v", err)
	}
}
