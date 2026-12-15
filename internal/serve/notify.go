package serve

import (
	"context"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/notify"
)

func (NotNotifying) isNotifying()  {}
func (NotifyingWith) isNotifying() {}

// notify tells the owner's command that a mission changed state. Like a row,
// it only reports, so a failure is logged and the tick goes on.
func (s *Server) notify(ctx context.Context, source rowSource) {
	notifying, isNotifying := s.deps.Notifying.(NotifyingWith)
	if !isNotifying {
		return
	}
	slug := source.mission.File.Slug.String()
	spent, err := s.deps.Store.MissionSpend(ctx, source.mission.ID)
	if err != nil {
		s.deps.Logger.Warn("notify", "mission", slug, "err", err)
		return
	}
	row, err := rowOf(source, rowPaths{}, rowFacts{spent: spent, zone: s.deps.Config.Zone.Location()})
	if err != nil {
		s.deps.Logger.Warn("notify", "mission", slug, "err", err)
		return
	}
	name, err := stateName(source.state)
	if err != nil {
		s.deps.Logger.Warn("notify", "mission", slug, "err", err)
		return
	}
	if err := notifying.Notifier.Send(ctx, notify.Notice{Mission: slug, State: name, Note: row.Note}); err != nil {
		s.deps.Logger.Warn("notify", "mission", slug, "err", err)
	}
}

func stateName(state engine.State) (string, error) {
	switch state.(type) {
	case engine.Queued:
		return "queued", nil
	case engine.Playing:
		return "playing", nil
	case engine.WaitingCI:
		return "waiting_ci", nil
	case engine.Checkpoint:
		return "checkpoint", nil
	case engine.Won:
		return "won", nil
	case engine.Failed:
		return "failed", nil
	case engine.Stuck:
		return "stuck", nil
	case engine.Resting:
		return "resting", nil
	case engine.Closed:
		return "closed", nil
	}
	return "", fmt.Errorf("serve: unknown state %T", state)
}
