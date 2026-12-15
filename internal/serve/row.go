package serve

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
)

// showRow puts the mission's state on its worktree's row in Orca. Like a view,
// a row only shows the mission, so an Orca failure is logged and ignored.
func (s *Server) showRow(ctx context.Context, source rowSource) {
	watching, isWatching := s.deps.Watching.(WatchingIn)
	if !isWatching {
		return
	}
	slug := source.mission.File.Slug
	target, err := s.repoOf(source.mission)
	if err != nil {
		s.deps.Logger.Warn("orca row", "mission", slug.String(), "err", err)
		return
	}
	paths := rowPaths{clone: s.deps.Worktrees.Clone(target.Name), worktree: s.deps.Worktrees.Dir(slug)}
	if _, err := os.Stat(paths.worktree); err != nil {
		return
	}
	spent, err := s.deps.Store.MissionSpend(ctx, source.mission.ID)
	if err != nil {
		s.deps.Logger.Warn("orca row", "mission", slug.String(), "err", err)
		return
	}
	row, err := rowOf(source, paths, rowFacts{spent: spent, zone: s.deps.Config.Zone.Location()})
	if err != nil {
		s.deps.Logger.Warn("orca row", "mission", slug.String(), "err", err)
		return
	}
	rowCtx, cancel := context.WithTimeout(ctx, rowWait)
	defer cancel()
	if err := watching.Viewer.Describe(rowCtx, row); err != nil {
		s.deps.Logger.Warn("orca row", "mission", slug.String(), "err", err)
	}
}

func rowOf(source rowSource, paths rowPaths, facts rowFacts) (orca.RowRequest, error) {
	row := orca.RowRequest{
		Clone:     paths.clone,
		Worktree:  paths.worktree,
		Name:      "Mission: " + source.mission.File.Slug.String(),
		PR:        orca.KeepPR{},
		Attention: orca.NoAttention{},
	}
	switch state := source.state.(type) {
	case engine.Queued:
		row.Status, row.Note = orca.Todo, "Queued, starts when a player slot is free"
		return row, nil
	case engine.Playing:
		row.Status, row.Note = orca.InProgress, "Playing · $"+facts.spent.String()+" spent"
		return row, nil
	case engine.WaitingCI:
		row.Status, row.Note, row.PR = orca.InProgress, "Waiting for CI", orca.LinkPR{PR: state.PR}
		return row, nil
	case engine.Checkpoint:
		row.Status, row.Note, row.PR = orca.InReview, "Final check · "+source.lives.String()+" lives left", orca.LinkPR{PR: state.PR}
		return row, nil
	case engine.Won:
		row.Status, row.Note, row.PR, row.Attention = orca.InReview, "Won · PR green", orca.LinkPR{PR: state.PR}, orca.NeedsOwner{}
		return row, nil
	case engine.Failed:
		unmet := make([]string, 0, len(state.Unmet))
		for _, line := range state.Unmet {
			unmet = append(unmet, line.String())
		}
		row.Status, row.Note, row.PR, row.Attention = orca.InReview, "Failed · unmet: "+strings.Join(unmet, "; "), orca.LinkPR{PR: state.PR}, orca.NeedsOwner{}
		return row, nil
	case engine.Stuck:
		reason, err := stuckNote(state.Reason, facts.zone)
		if err != nil {
			return orca.RowRequest{}, err
		}
		row.Status, row.Note, row.Attention = orca.Todo, "Stuck · "+reason, orca.NeedsOwner{}
		return row, nil
	case engine.Resting:
		row.Status, row.Note = orca.InProgress, "Resting · account at its usage limit until "+state.Until.In(facts.zone).Format("Mon 15:04")
		return row, nil
	case engine.Closed:
		row.Status, row.Note = orca.InReview, "Closed by the owner"
		return row, nil
	}
	return orca.RowRequest{}, fmt.Errorf("serve: unknown state %T", source.state)
}

func stuckNote(reason engine.StuckReason, zone *time.Location) (string, error) {
	switch r := reason.(type) {
	case engine.StuckNoPullRequest:
		return "ended without a pull request", nil
	case engine.StuckCrashed:
		return "the player crashed", nil
	case engine.StuckBudgetSpent:
		return "the budget ran out", nil
	case engine.StuckBugReported:
		return "the player reported a setup problem", nil
	case engine.StuckDeadline:
		return "not done by " + r.At.In(zone).Format("Mon 15:04"), nil
	}
	return "", fmt.Errorf("serve: unknown stuck reason %T", reason)
}
