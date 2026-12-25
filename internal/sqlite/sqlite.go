package sqlite

import (
	"context"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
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

func (s *Store) MissionBySlug(ctx context.Context, slug mission.Slug) (Mission, error) {
	return s.Reader.MissionBySlug(ctx, slug)
}

func (s *Store) LastPlaySession(ctx context.Context, missionID id.Mission) (SessionLookup, error) {
	return s.Reader.LastPlaySession(ctx, missionID)
}

func (s *Store) LastRed(ctx context.Context, missionID id.Mission) (engine.LastRed, error) {
	return s.Reader.LastRed(ctx, missionID)
}

func (s *Store) RunStarts(ctx context.Context, missionID id.Mission) (engine.RunStarts, error) {
	return s.Reader.RunStarts(ctx, missionID)
}

func (s *Store) MissionSpend(ctx context.Context, missionID id.Mission) (money.USD, error) {
	return s.Reader.MissionSpend(ctx, missionID)
}

func (s *Store) EndedMissions(ctx context.Context) (MissionList, error) {
	return s.Reader.EndedMissions(ctx)
}

func (s *Store) AccountRests(ctx context.Context) (account.Rests, error) {
	return s.Reader.AccountRests(ctx)
}

func (s *Store) StreamAfter(ctx context.Context, cursor EventCursor, size PageSize) (StreamPage, error) {
	return s.Reader.StreamAfter(ctx, cursor, size)
}

func (s *Store) LatestEvent(ctx context.Context) (EventCursor, error) {
	return s.Reader.LatestEvent(ctx)
}

func (s *Store) Changed() <-chan struct{} {
	return s.Writer.Changed()
}

func (s *Store) Commit(ctx context.Context, batch Batch) error {
	return s.Writer.Commit(ctx, batch)
}
