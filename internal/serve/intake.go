package serve

import (
	"context"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/intake"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func (e *QueueError) Error() string {
	return "could not queue " + e.Slug.String() + "; a mission with that name may exist"
}

func (e *QueueError) Unwrap() error {
	return e.Err
}

// takeIn queues each mission file on main whose name was never queued, so a push is the go and each name starts once.
func (s *Server) takeIn(ctx context.Context) {
	listing, err := s.deps.Missions.List(ctx)
	if err != nil {
		s.noteProblem(err)
		return
	}
	known, err := s.deps.Store.MissionSlugs(ctx)
	if err != nil {
		s.noteProblem(err)
		return
	}
	s.noteProblem(nil)
	for _, rejected := range listing.Rejected {
		s.refuse(rejected.Name, rejected.Blob, rejected.Err)
	}
	for _, entry := range listing.Entries {
		if known.Has(entry.Slug) || s.refused[entry.Name] == entry.Blob {
			continue
		}
		if err := s.takeEntry(ctx, entry); err != nil {
			s.refuse(entry.Name, entry.Blob, err)
			continue
		}
		delete(s.refused, entry.Name)
		s.deps.Logger.Info("queued a mission from main", "mission", entry.Slug.String())
	}
}

func (s *Server) queue(ctx context.Context, slug mission.Slug, raw []byte) error {
	file, err := mission.Parse(mission.ParseRequest{
		Raw: raw, Slug: slug, Defaults: s.deps.Config.Defaults, Now: time.Now(), Zone: s.deps.Config.Zone,
	})
	if err != nil {
		return err
	}
	if _, err := s.deps.Config.Repos.Lookup(file.Repo); err != nil {
		return err
	}
	batch := sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: id.New[id.Mission](), File: file, At: time.Now()}}}
	if err := s.deps.Store.Commit(ctx, batch); err != nil {
		return &QueueError{Slug: slug, Err: err}
	}
	return nil
}

func (s *Server) noteProblem(err error) {
	text := ""
	if err != nil {
		text = err.Error()
	}
	if text != "" && text != s.problem {
		s.deps.Logger.Error("cannot read mission files from main", "err", err)
	}
	s.problem = text
}

func (s *Server) refuse(name intake.FileName, blob intake.BlobID, err error) {
	if s.refused[name] == blob {
		return
	}
	s.refused[name] = blob
	s.deps.Logger.Error("mission file not started; fix it and push again", "file", name.String(), "err", err)
}

func (s *Server) takeEntry(ctx context.Context, entry intake.Entry) error {
	raw, err := s.deps.Missions.Read(ctx, entry)
	if err != nil {
		return err
	}
	return s.queue(ctx, entry.Slug, raw)
}
