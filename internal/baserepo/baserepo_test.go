package baserepo_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/baserepo"
	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/pack"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
)

func repos(t *testing.T, raw ...string) []repo.FullName {
	t.Helper()
	parsed := []repo.FullName{}
	for _, r := range raw {
		fullName, err := repo.ParseFullName(r)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, fullName)
	}
	return parsed
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestCreateWritesABaseRepoTheEngineAccepts(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "base")
	if err := baserepo.Create(baserepo.Request{Dir: dir, Repos: repos(t, "Acme/Web_App.v2", "acme/api")}); err != nil {
		t.Fatal(err)
	}
	zone, err := clock.ParseZone("UTC")
	if err != nil {
		t.Fatal(err)
	}
	settings, err := config.Parse(read(t, filepath.Join(dir, "beyond.yaml")), zone)
	if err != nil {
		t.Fatal(err)
	}
	listed := []string{}
	for _, r := range settings.Repos.Sorted() {
		listed = append(listed, r.Name.String()+"="+r.FullName.String())
	}
	if got := strings.Join(listed, " "); got != "api=acme/api web-app-v2=Acme/Web_App.v2" {
		t.Errorf("repos: got %q", got)
	}
	packs, err := pack.Loader{Base: dir, Dirs: settings.Packs, State: t.TempDir()}.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, guided := packs.Guidance.(claude.GuidanceFile); !guided || len(packs.PluginDirs) != 1 {
		t.Errorf("packs: got %+v, want one pack with guidance", packs)
	}
	slug, err := mission.ParseSlug("example")
	if err != nil {
		t.Fatal(err)
	}
	file, err := mission.Parse(mission.ParseRequest{
		Raw: read(t, filepath.Join(dir, "missions/drafts/example.md")), Slug: slug, Defaults: settings.Defaults, Now: time.Now(), Zone: zone,
	})
	if err != nil {
		t.Fatal(err)
	}
	if file.Repo.String() != "web-app-v2" {
		t.Errorf("example mission: got repo %s, want the first repo", file.Repo)
	}
	for _, name := range []string{".gitignore", "knowledge/README.md", "packs/starter/.claude-plugin/plugin.json", "packs/starter/hooks/guard.py", "packs/starter/hooks/guard.json"} {
		if len(read(t, filepath.Join(dir, name))) == 0 {
			t.Errorf("%s is empty", name)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "packs/starter/hooks/*_test.py")); len(left) != 0 {
		t.Errorf("the template's own tests were copied: %v", left)
	}
}

func TestCreateLeavesAFolderWithFilesAlone(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := baserepo.Create(baserepo.Request{Dir: dir, Repos: repos(t, "acme/api")}); !errors.Is(err, baserepo.ErrNotEmpty) {
		t.Fatalf("got %v, want ErrNotEmpty", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("files were added: %v", entries)
	}
}

func TestCreateRefusesReposItCannotName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "base")
	if err := baserepo.Create(baserepo.Request{Dir: dir}); !errors.Is(err, baserepo.ErrNoRepo) {
		t.Errorf("no repo: got %v", err)
	}
	err := baserepo.Create(baserepo.Request{Dir: dir, Repos: repos(t, "acme/api", "other/API")})
	if _, same := errors.AsType[*baserepo.SameNameError](err); !same {
		t.Errorf("same name: got %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused init left a folder: %v", err)
	}
}
