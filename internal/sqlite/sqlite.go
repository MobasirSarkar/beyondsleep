package sqlite

import (
	"context"

	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func (s *Store) ActiveMissions(ctx context.Context) (MissionList, error) {
	return s.Reader.ActiveMissions(ctx)
}

func (s *Store) MissionSlugs(ctx context.Context) (SlugSet, error) {
	return s.Reader.MissionSlugs(ctx)
}

func (s *Store) BugReportForRun(ctx context.Context, run id.Run) (BugReportLookup, error) {
	return s.Reader.BugReportForRun(ctx, run)
}

func (s *Store) Commit(ctx context.Context, batch Batch) error {
	return s.Writer.Commit(ctx, batch)
}
