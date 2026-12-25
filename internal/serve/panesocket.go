package serve

import (
	"errors"
	"math"
	"os"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

var errNoToken = errors.New("give the player's run token")

func parsePaneRequest(raw Request) (socketRequest, error) {
	if raw.Token == "" {
		return nil, errNoToken
	}
	token := ParseRunToken(raw.Token)
	switch raw.Kind {
	case KindPlayerStart:
		return playerStartRequest{token: token}, nil
	case KindPlayerRunning:
		if raw.PID <= 0 || raw.PID > math.MaxInt32 {
			return nil, errors.New("give claude's process id")
		}
		return playerRunningRequest{token: token, pid: int(raw.PID)}, nil
	case KindTurnEnded:
		work, err := parseWork(raw.Work)
		if err != nil {
			return nil, err
		}
		return turnEndedRequest{token: token, work: work}, nil
	case KindTurnStarted:
		return turnStartedRequest{token: token}, nil
	case KindCost:
		cost, err := money.ParseCost(raw.Cost)
		if err != nil {
			return nil, err
		}
		return costRequest{token: token, cost: cost}, nil
	case KindTabClosed:
		return tabClosedRequest{token: token}, nil
	case KindPlayerQuit:
		detail, err := mission.ParseText(raw.Note)
		if err != nil {
			return nil, err
		}
		return playerQuitRequest{token: token, detail: detail}, nil
	}
	return nil, errors.New("unknown player request")
}

func parseWork(names []string) (engine.RunningWork, error) {
	if len(names) > engine.MaxRunningWork {
		return nil, errors.New("too much running work")
	}
	var work engine.RunningWork
	for _, name := range names {
		kind, err := engine.ParseWorkKind(name)
		if err != nil {
			return nil, err
		}
		work = append(work, kind)
	}
	return work, nil
}

// fromTab answers beyond player, which runs as the owner in the tab and
// starts Claude in its own namespace.
func (s *Server) fromTab(request socketRequest, owner ownerCaller) Response {
	switch r := request.(type) {
	case playerStartRequest:
		held, found := s.panes.byToken(r.token)
		if !found || !held.claim() {
			return failure("no player tab waits for this token")
		}
		return Response{Status: StatusOK, Message: "start claude", Dir: held.invocation.Dir, Args: held.invocation.Args, Env: held.invocation.Env}
	case playerRunningRequest:
		return s.playerRunning(r, owner)
	case tabClosedRequest:
		held, found := s.panes.byToken(r.token)
		if !found {
			return failure("no player tab has this token")
		}
		held.end(paneClosed{})
		return Response{Status: StatusOK, Message: "tab closed"}
	case playerQuitRequest:
		held, found := s.panes.byToken(r.token)
		if !found {
			return failure("no player tab has this token")
		}
		held.end(paneQuit{detail: r.detail.String()})
		return Response{Status: StatusOK, Message: "player quit"}
	case startRequest, bugRequest, resumeRequest, doneRequest, closeRequest, subscribeRequest, pushedRequest, turnEndedRequest, turnStartedRequest, costRequest:
	}
	return failure("unknown request")
}

// playerRunning ties the pane to Claude's namespace. The pid must be a child
// of the caller in a namespace of its own, so a token alone cannot claim
// another process. The pidfd that os.FindProcess opens keeps the pid from
// being reused while serve holds it.
func (s *Server) playerRunning(request playerRunningRequest, owner ownerCaller) Response {
	held, found := s.panes.byToken(request.token)
	if !found {
		return failure("no player tab has this token")
	}
	process, err := os.FindProcess(request.pid)
	if err != nil {
		return failure("claude is not running")
	}
	parent, err := sandbox.Parent(request.pid)
	if err != nil || parent != owner.pid {
		_ = process.Release()
		return failure("claude must be a child of beyond player")
	}
	namespace, err := sandbox.Of(request.pid)
	if err != nil || namespace == owner.namespace {
		_ = process.Release()
		return failure("claude must run in its own namespace")
	}
	if !held.run(paneRunning{process: process, namespace: namespace}) {
		_ = process.Release()
		return failure("this player tab is not starting")
	}
	return Response{Status: StatusOK, Message: "playing"}
}

// fromPlayer answers Claude's hooks, which run inside the player's namespace.
func (s *Server) fromPlayer(request socketRequest, player playerCaller) Response {
	switch r := request.(type) {
	case turnEndedRequest:
		held, isOwn := s.ownPane(r.token, player)
		if !isOwn {
			return failure("this command only works inside a running player")
		}
		held.turnEnded(r.work)
		return Response{Status: StatusOK, Message: "turn ended"}
	case turnStartedRequest:
		held, isOwn := s.ownPane(r.token, player)
		if !isOwn {
			return failure("this command only works inside a running player")
		}
		held.turnStarted()
		return Response{Status: StatusOK, Message: "turn started"}
	case costRequest:
		held, isOwn := s.ownPane(r.token, player)
		if !isOwn {
			return failure("this command only works inside a running player")
		}
		held.reportCost(r.cost)
		return Response{Status: StatusOK, Message: "cost noted"}
	case startRequest, bugRequest, resumeRequest, doneRequest, closeRequest, subscribeRequest, pushedRequest, playerStartRequest, playerRunningRequest, tabClosedRequest, playerQuitRequest:
	}
	return failure("unknown request")
}

func (s *Server) ownPane(token RunToken, player playerCaller) (*pane, bool) {
	held, found := s.panes.byToken(token)
	if !found {
		return nil, false
	}
	running, isRunning := held.current().(paneRunning)
	if !isRunning || running.namespace != player.namespace {
		return nil, false
	}
	return held, true
}
