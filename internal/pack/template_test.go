package pack_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/pack"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
)

func TestTheTemplateIsAWorkingBaseRepo(t *testing.T) {
	base, err := filepath.Abs("../../template")
	if err != nil {
		t.Fatal(err)
	}
	zone, err := clock.ParseZone("UTC")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(base, "beyond.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := config.Parse(raw, zone)
	if err != nil {
		t.Fatal(err)
	}
	packs, err := pack.Loader{Base: base, Dirs: settings.Packs, State: t.TempDir()}.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, guided := packs.Guidance.(claude.GuidanceFile); !guided || len(packs.PluginDirs) != 1 {
		t.Errorf("packs: got %+v, want one pack with guidance", packs)
	}
	draft, err := os.ReadFile(filepath.Join(base, "missions/drafts/example.md"))
	if err != nil {
		t.Fatal(err)
	}
	slug, err := mission.ParseSlug("example")
	if err != nil {
		t.Fatal(err)
	}
	file, err := mission.Parse(mission.ParseRequest{Raw: draft, Slug: slug, Defaults: settings.Defaults, Now: time.Now(), Zone: zone})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Repos.Lookup(file.Repo); err != nil {
		t.Error(err)
	}
}
