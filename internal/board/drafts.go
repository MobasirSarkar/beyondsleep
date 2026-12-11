package board

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
)

func (Ready) isDraftCheck()  {}
func (Broken) isDraftCheck() {}

func (c Config) ReadDrafts(now time.Time, zone clock.Zone) ([]Draft, error) {
	dir, err := c.place("missions", c.Missions)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	defaults, err := config.MissionDefaults()
	if err != nil {
		return nil, err
	}
	var drafts []Draft
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		draft := Draft{Name: entry.Name(), Modified: info.ModTime()}
		draft.Check = checkDraft(root, entry.Name(), defaults, now, zone)
		drafts = append(drafts, draft)
	}
	slices.SortFunc(drafts, func(a, b Draft) int {
		return cmp.Or(b.Modified.Compare(a.Modified), strings.Compare(a.Name, b.Name))
	})
	return drafts, nil
}

func checkDraft(root *os.Root, name string, defaults mission.Defaults, now time.Time, zone clock.Zone) DraftCheck {
	slug, err := mission.ParseSlug(strings.TrimSuffix(name, ".md"))
	if err != nil {
		return Broken{Problem: err.Error()}
	}
	raw, err := root.ReadFile(name)
	if err != nil {
		return Broken{Problem: err.Error()}
	}
	if len(raw) > mission.MaxFileSize {
		return Broken{Problem: "larger than the 64 KB mission limit"}
	}
	file, err := mission.Parse(mission.ParseRequest{Raw: raw, Slug: slug, Defaults: defaults, Now: now, Zone: zone})
	if err != nil {
		return Broken{Problem: err.Error()}
	}
	return Ready{Title: file.Title.String(), Repo: file.Repo.String()}
}

// DraftText reads one draft by its listed file name; the root keeps the read inside the drafts folder.
func (c Config) DraftText(name string) (string, error) {
	dir, err := c.place("missions", c.Missions)
	if err != nil {
		return "", err
	}
	return source.ReadText(dir, name)
}

func DraftCheckName(check DraftCheck) string {
	if _, isReady := check.(Ready); isReady {
		return "ready to start"
	}
	return "does not parse"
}

func DraftTitle(d Draft) string {
	if ready, isReady := d.Check.(Ready); isReady {
		return ready.Title
	}
	return ""
}

func DraftRepo(d Draft) string {
	if ready, isReady := d.Check.(Ready); isReady {
		return ready.Repo
	}
	return ""
}
