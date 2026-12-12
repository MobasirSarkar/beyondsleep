package serve

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

func (NotWatching) isWatching() {}
func (WatchingIn) isWatching()  {}

func (noView) isView()   {}
func (liveView) isView() {}
func (logView) isView()  {}

// A view only shows a player; when Orca fails, the player still runs and the
// log is still written.
func (s *Server) openView(ctx context.Context, start pendingStart, worktree gitwork.Worktree) view {
	watching, isWatching := s.deps.Watching.(WatchingIn)
	if !isWatching {
		return noView{}
	}
	name := start.run.String() + logSuffix
	log, err := watching.Runs.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, logMode)
	if err != nil {
		s.deps.Logger.Warn("player view", "mission", start.mission.File.Slug.String(), "err", err)
		return noView{}
	}
	path := filepath.Join(watching.Runs.Name(), name)
	terminal, err := watching.Viewer.Open(ctx, orca.OpenRequest{
		Clone:    worktree.Clone,
		Worktree: worktree.Dir,
		Title:    titleOf(start),
		Log:      path,
	})
	if err != nil {
		s.deps.Logger.Warn("player view", "mission", start.mission.File.Slug.String(), "err", err, "watch", "beyond watch "+path)
		return logView{runs: watching.Runs, log: log, name: name}
	}
	return liveView{viewer: watching.Viewer, runs: watching.Runs, log: log, name: name, terminal: terminal}
}

// A new mission's worktree did not exist when its tick showed the row, so the
// Playing row is shown once Orca has opened the player's tab in it.
func (s *Server) showPlayingRow(ctx context.Context, start pendingStart, shown view) {
	if _, isLive := shown.(liveView); !isLive {
		return
	}
	if _, isPlay := start.kind.(sqlite.PlayRun); !isPlay {
		return
	}
	s.showRow(ctx, rowSource{mission: start.mission, state: engine.Playing{Session: start.session, Since: time.Now()}, lives: start.mission.LivesLeft})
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
	case logView:
		return claude.MirrorTo{Writer: v.log}
	case noView:
	}
	return claude.NoMirror{}
}

func (s *Server) closeView(ctx context.Context, shown view) {
	if logged, isLog := shown.(logView); isLog {
		if err := errors.Join(logged.log.Close(), logged.runs.Remove(logged.name)); err != nil {
			s.deps.Logger.Warn("player view", "err", err)
		}
		return
	}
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
