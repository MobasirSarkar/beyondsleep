package serve

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

func (NotWatching) isWatching() {}
func (WatchingIn) isWatching()  {}

func (noView) isView()   {}
func (liveView) isView() {}

// A view only shows a player; when Orca fails, the player still runs.
func (s *Server) openView(ctx context.Context, start pendingStart, worktree gitwork.Worktree) view {
	switch w := s.deps.Watching.(type) {
	case WatchingIn:
		shown, err := openLiveView(ctx, w, start, worktree)
		if err != nil {
			s.deps.Logger.Warn("player view", "mission", start.mission.File.Slug.String(), "err", err)
			return noView{}
		}
		return shown
	case NotWatching, nil:
	}
	return noView{}
}

func openLiveView(ctx context.Context, watching WatchingIn, start pendingStart, worktree gitwork.Worktree) (liveView, error) {
	name := start.run.String() + logSuffix
	log, err := watching.Runs.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, logMode)
	if err != nil {
		return liveView{}, err
	}
	terminal, err := watching.Viewer.Open(ctx, orca.OpenRequest{
		Clone:    worktree.Clone,
		Worktree: worktree.Dir,
		Title:    titleOf(start),
		Log:      filepath.Join(watching.Runs.Name(), name),
	})
	if err != nil {
		return liveView{}, errors.Join(err, log.Close(), watching.Runs.Remove(name))
	}
	return liveView{viewer: watching.Viewer, runs: watching.Runs, log: log, name: name, terminal: terminal}, nil
}

func titleOf(start pendingStart) string {
	switch start.kind.(type) {
	case sqlite.CheckpointRun:
		return "Checkpoint: " + start.mission.File.Slug.String()
	case sqlite.PlayRun:
	}
	return "Mission: " + start.mission.File.Slug.String()
}

func mirrorOf(shown view) claude.Mirror {
	switch v := shown.(type) {
	case liveView:
		return claude.MirrorTo{Writer: v.log}
	case noView:
	}
	return claude.NoMirror{}
}

func (s *Server) closeView(ctx context.Context, shown view) {
	live, isLive := shown.(liveView)
	if !isLive {
		return
	}
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), viewCloseWait)
	defer cancel()
	if err := errors.Join(live.viewer.Close(closeCtx, live.terminal), live.log.Close(), live.runs.Remove(live.name)); err != nil {
		s.deps.Logger.Warn("player view", "err", err)
	}
}
