package serve

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/internal/prompt"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

// tabFor says whether this run plays in an Orca tab. The final check always
// runs headless: it needs --json-schema, which works only with --print.
func (s *Server) tabFor(start pendingStart) (tabPlayers, bool) {
	watching, isWatching := s.deps.Watching.(WatchingIn)
	if !isWatching {
		return tabPlayers{}, false
	}
	inTab, isTab := watching.Players.(PlayersInTab)
	if !isTab {
		return tabPlayers{}, false
	}
	switch start.work.(type) {
	case newPlay, resumePlay:
		return tabPlayers{viewer: watching.Viewer, beyond: inTab.Beyond}, true
	case checkpointRun:
	}
	return tabPlayers{}, false
}

func (s *Server) playInTab(ctx context.Context, start pendingStart, ready prepared, tab tabPlayers, check usageCheck) claude.Result {
	if live, isLive := s.livePane(ctx, start.mission.ID, tab.viewer); isLive {
		if resume, resuming := start.work.(resumePlay); resuming && live.account == start.account {
			return s.resumeInPane(ctx, start, ready, tab, paneResume{pane: live, message: resume.message}, check)
		}
		s.closePane(ctx, live, tab.viewer)
	}
	return s.openPane(ctx, start, ready, tab, check)
}

// livePane is the mission's tab when Claude still runs in it. A tab that
// ended between runs is dropped, so the run opens a new one.
func (s *Server) livePane(ctx context.Context, missionID id.Mission, viewer Viewer) (*pane, bool) {
	held, present := s.panes.byMission(missionID)
	if !present {
		return nil, false
	}
	switch held.current().(type) {
	case paneRunning:
		return held, true
	case paneClosed:
		s.panes.remove(held)
	case paneWaiting, paneClaimed, paneQuit:
		s.closePane(ctx, held, viewer)
	}
	return nil, false
}

func (s *Server) openPane(ctx context.Context, start pendingStart, ready prepared, tab tabPlayers, check usageCheck) claude.Result {
	play, err := s.playRequestFor(ready.request)
	if err != nil {
		return crashed(err)
	}
	invocation, err := claude.PaneInvocation(claude.PaneRequest{
		Session: play.Session, Start: play.Start, Dir: play.Dir, Prompt: play.Prompt, Env: play.Env, Packs: play.Packs, Beyond: tab.beyond,
	})
	if err != nil {
		return crashed(err)
	}
	opened := newPane(start.mission.ID, start.token, invocation)
	opened.account = start.account
	s.panes.add(opened)
	terminal, err := tab.viewer.Open(ctx, orca.OpenRequest{
		Clone:    ready.worktree.Clone,
		Worktree: ready.worktree.Dir,
		Title:    titleOf(start),
		Command:  orca.RunPlayer{Socket: s.deps.SocketPath, Token: start.token.String()},
	})
	if err != nil {
		s.panes.remove(opened)
		s.deps.Logger.Warn("player tab; playing headless instead", "mission", start.mission.File.Slug.String(), "err", err)
		return s.playHeadless(ctx, start, ready)
	}
	opened.terminal = terminal
	s.showPlayingRow(ctx, start)
	return s.waitTurn(ctx, paneTurn{usage: check, pane: opened, run: start.run, budget: start.budget, viewer: tab.viewer})
}

// resumeInPane types the resume prompt into the Claude that is still open,
// so the turn runs in the same process and session. If the tab is gone, the
// run opens a new tab that resumes the session.
func (s *Server) resumeInPane(ctx context.Context, start pendingStart, ready prepared, tab tabPlayers, resume paneResume, check usageCheck) claude.Result {
	live := resume.pane
	text, err := prompt.Resume(prompt.ResumeRequest{Message: resume.message, Left: start.budget})
	if err != nil {
		return crashed(err)
	}
	message, err := sendable(ready.worktree.Dir, text)
	if err != nil {
		return crashed(err)
	}
	turn := paneTurn{usage: check, pane: live, run: start.run, budget: start.budget, baseline: live.costCents.Load(), turns: live.turns.Load(), viewer: tab.viewer}
	if err := tab.viewer.Send(ctx, live.terminal, message); err != nil {
		s.deps.Logger.Warn("player tab took no prompt; opening a new one", "mission", start.mission.File.Slug.String(), "err", err)
		s.closePane(ctx, live, tab.viewer)
		return s.openPane(ctx, start, ready, tab, check)
	}
	return s.waitTurn(ctx, turn)
}

// sendable strips terminal control characters, which could end Orca's paste
// and type keys of their own. A text too long to send goes into a file the
// player is told to read.
func sendable(dir, text string) (string, error) {
	text = safetext.Printable(text)
	if len(text) <= maxSentBytes {
		return text, nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	if err := root.WriteFile(messageFile, []byte(text), logMode); err != nil {
		return "", err
	}
	return fmt.Sprintf("Beyond Sleep's next message is too long to type here, so it is in %s in your working folder. Read it and follow it. Delete the file and never commit it.\n", messageFile), nil
}

// waitTurn reads the pane each time it changes, until the turn ends, the
// player leaves, the budget runs out, the account hits its usage limit or
// serve stops the run. Claude waits at a usage limit without ending its turn,
// so the transcript is read every minute.
func (s *Server) waitTurn(ctx context.Context, turn paneTurn) claude.Result {
	held := turn.pane
	startBy := time.NewTimer(playerStartWait)
	defer startBy.Stop()
	usage := time.NewTicker(usageCheckEvery)
	defer usage.Stop()
	defer s.tokens.remove(held.token)
	registered := false
	for {
		spent := held.spentSince(turn.baseline)
		switch state := held.current().(type) {
		case paneClosed:
			s.panes.remove(held)
			return claude.Result{Exit: claude.TabClosed{}, Cost: claude.KnownCost{Total: spent}, Output: claude.NoOutput{}}
		case paneQuit:
			s.closePane(ctx, held, turn.viewer)
			return claude.Result{Exit: claude.Crashed{Detail: state.detail}, Cost: claude.KnownCost{Total: spent}, Output: claude.NoOutput{}}
		case paneRunning:
			if !registered {
				s.tokens.add(held.token, runRef{Mission: held.mission, Run: turn.run, Namespace: state.namespace})
				registered = true
			}
			if held.turns.Load() > turn.turns {
				return claude.Result{Exit: claude.Finished{}, Cost: claude.KnownCost{Total: spent}, Output: claude.NoOutput{}}
			}
			if !spent.Less(turn.budget) {
				s.closePane(ctx, held, turn.viewer)
				return claude.Result{Exit: claude.BudgetSpent{}, Cost: claude.KnownCost{Total: spent}, Output: claude.NoOutput{}}
			}
		case paneWaiting, paneClaimed:
		}
		select {
		case <-held.wake:
		case <-startBy.C:
			if _, running := held.current().(paneRunning); !running {
				s.closePane(ctx, held, turn.viewer)
				return crashed(fmt.Errorf("beyond player did not start Claude in the Orca tab within %s", playerStartWait))
			}
		case <-usage.C:
			if _, limited := s.usageOf(turn.usage).(claude.UsageLimitReached); limited {
				return claude.Result{Exit: claude.Stopped{}, Cost: claude.KnownCost{Total: held.spentSince(turn.baseline)}, Output: claude.NoOutput{}}
			}
		case <-ctx.Done():
			s.closePane(ctx, held, turn.viewer)
			return claude.Result{Exit: claude.Stopped{}, Cost: claude.KnownCost{Total: spent}, Output: claude.NoOutput{}}
		}
	}
}

// closePane closes the tab; Orca ends beyond player, which stops Claude. If
// Orca cannot close it, Claude is killed, so no player outlives its run.
func (s *Server) closePane(ctx context.Context, held *pane, viewer Viewer) {
	if !s.panes.remove(held) {
		return
	}
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), viewCloseWait)
	defer cancel()
	err := viewer.Close(closeCtx, held.terminal)
	running, isRunning := held.current().(paneRunning)
	if !isRunning {
		if err != nil {
			s.deps.Logger.Warn("close player tab", "err", err)
		}
		return
	}
	if err != nil {
		s.deps.Logger.Warn("close player tab; killing the player", "err", err)
		_ = running.process.Kill()
	}
	_ = running.process.Release()
}

// sweepPanes closes the tabs of missions that no longer play: a mission keeps
// its tab while it plays, waits for CI or has its final check.
func (s *Server) sweepPanes(ctx context.Context, keep map[id.Mission]struct{}) {
	watching, isWatching := s.deps.Watching.(WatchingIn)
	if !isWatching {
		return
	}
	for _, held := range s.panes.all() {
		_, kept := keep[held.mission]
		_, running := s.running[held.mission]
		if !kept && !running {
			s.closePane(ctx, held, watching.Viewer)
		}
	}
}

// closeAllPanes runs after every player has stopped, so no tab outlives serve.
func (s *Server) closeAllPanes(ctx context.Context) {
	watching, isWatching := s.deps.Watching.(WatchingIn)
	if !isWatching {
		return
	}
	for _, held := range s.panes.all() {
		s.closePane(ctx, held, watching.Viewer)
	}
}

func keepsPane(state engine.State) bool {
	switch state.(type) {
	case engine.Playing, engine.WaitingCI, engine.Checkpoint:
		return true
	case engine.Queued, engine.Won, engine.Failed, engine.Stuck, engine.Resting, engine.Closed:
	}
	return false
}

func crashed(err error) claude.Result {
	return claude.Result{Exit: claude.Crashed{Detail: err.Error()}, Cost: claude.UnknownCost{}, Output: claude.NoOutput{}}
}
