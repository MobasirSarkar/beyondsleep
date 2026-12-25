package serve

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

var errTooManyConnections = errors.New("serve: too many connections from one caller")

func (startRequest) isSocketRequest()  {}
func (bugRequest) isSocketRequest()    {}
func (resumeRequest) isSocketRequest() {}
func (doneRequest) isSocketRequest()   {}
func (closeRequest) isSocketRequest()  {}

func (subscribeRequest) isSocketRequest() {}
func (pushedRequest) isSocketRequest()    {}

func (playerStartRequest) isSocketRequest()   {}
func (playerRunningRequest) isSocketRequest() {}
func (turnEndedRequest) isSocketRequest()     {}
func (turnStartedRequest) isSocketRequest()   {}
func (costRequest) isSocketRequest()          {}
func (tabClosedRequest) isSocketRequest()     {}
func (playerQuitRequest) isSocketRequest()    {}

func (resumeRequest) isOwnerRequest() {}
func (doneRequest) isOwnerRequest()   {}
func (closeRequest) isOwnerRequest()  {}

func (keepBudget) isBudgetChange()  {}
func (raiseBudget) isBudgetChange() {}

func (keepDeadline) isDeadlineChange() {}
func (moveDeadline) isDeadlineChange() {}

func (s *Server) ServeSocket(ctx context.Context) error {
	home, err := sandbox.Self()
	if err != nil {
		return err
	}
	listener, err := listen(s.deps.SocketPath)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	var connections sync.WaitGroup
	defer connections.Wait()
	slots := make(chan struct{}, maxConnections)
	callers := newCallerCounts()
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return nil
		}
		conn, err := listener.AcceptUnix()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			<-slots
			s.deps.Logger.Warn("accept failed; retrying", "err", err)
			if err := pause(ctx, acceptBackoff); err != nil {
				return nil
			}
			continue
		}
		connections.Go(func() {
			defer func() { _ = conn.Close() }()
			next := s.handle(ctx, conn, home, callers)
			<-slots
			if streaming, isStream := next.(sendEvents); isStream {
				s.stream(ctx, conn, streaming.start)
			}
		})
	}
}

func pause(ctx context.Context, length time.Duration) error {
	timer := time.NewTimer(length)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func listen(path string) (*net.UnixListener, error) {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&fs.ModeSocket == 0 {
			return nil, fmt.Errorf("serve: %s exists and is not a socket", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("serve: remove stale socket: %w", err)
		}
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("serve: listen: %w", err)
	}
	if err := os.Chmod(path, socketMode); err != nil {
		return nil, errors.Join(fmt.Errorf("serve: restrict socket: %w", err), listener.Close())
	}
	return listener, nil
}

func (s *Server) handle(ctx context.Context, conn *net.UnixConn, home sandbox.Namespace, callers *callerCounts) afterReply {
	who, namespace, err := identify(conn, home)
	if err != nil {
		s.deps.Logger.Warn("refused socket caller", "err", err)
		return hangUp{}
	}
	if err := callers.enter(namespace); err != nil {
		return hangUp{}
	}
	defer callers.leave(namespace)
	now := time.Now()
	if errors.Join(conn.SetReadDeadline(now.Add(requestWait)), conn.SetWriteDeadline(now.Add(Deadline))) != nil {
		return hangUp{}
	}
	request, err := readRequest(conn)
	if err != nil {
		_ = reply(conn, failure(err.Error()))
		return hangUp{}
	}
	response := s.route(ctx, request, who)
	_ = reply(conn, response)
	if subscribe, isSubscribe := request.(subscribeRequest); isSubscribe && response.Status == StatusOK {
		return sendEvents{start: subscribe.start}
	}
	return hangUp{}
}

func reply(conn net.Conn, response Response) error {
	line, err := json.Marshal(response)
	if err != nil {
		return err
	}
	_, err = conn.Write(append(line, '\n'))
	return err
}

func newCallerCounts() *callerCounts {
	return &callerCounts{counts: map[sandbox.Namespace]int{}}
}

func (c *callerCounts) enter(namespace sandbox.Namespace) error {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.counts[namespace] >= maxPerCaller {
		return errTooManyConnections
	}
	c.counts[namespace]++
	return nil
}

func (c *callerCounts) leave(namespace sandbox.Namespace) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.counts[namespace]--
	if c.counts[namespace] == 0 {
		delete(c.counts, namespace)
	}
}

func readRequest(conn net.Conn) (socketRequest, error) {
	var raw Request
	if err := Read(conn, &raw); err != nil {
		return nil, errors.New("unreadable request")
	}
	return parseRequest(raw)
}

func (s *Server) route(ctx context.Context, request socketRequest, who caller) Response {
	switch r := request.(type) {
	case startRequest:
		if _, owner := who.(ownerCaller); !owner {
			return failure("players cannot start missions")
		}
		return s.start(ctx, r)
	case bugRequest:
		player, isPlayer := who.(playerCaller)
		if !isPlayer {
			return failure("this command only works inside a running player")
		}
		return s.reportBug(ctx, r, player)
	case resumeRequest:
		if _, owner := who.(ownerCaller); !owner {
			return failure("players cannot resume missions")
		}
		return s.askLoop(ctx, r)
	case doneRequest:
		if _, owner := who.(ownerCaller); !owner {
			return failure("players cannot mark missions done")
		}
		return s.askLoop(ctx, r)
	case closeRequest:
		if _, owner := who.(ownerCaller); !owner {
			return failure("players cannot close missions")
		}
		return s.askLoop(ctx, r)
	case subscribeRequest:
		if _, owner := who.(ownerCaller); !owner {
			return failure("players cannot read the event stream")
		}
		return s.admitStream()
	case pushedRequest:
		if _, owner := who.(ownerCaller); !owner {
			return failure("players cannot report pushes")
		}
		return s.pushed(ctx, r)
	case playerStartRequest, playerRunningRequest, tabClosedRequest, playerQuitRequest:
		owner, isOwner := who.(ownerCaller)
		if !isOwner {
			return failure("only beyond player in an Orca tab sends this")
		}
		return s.fromTab(r, owner)
	case turnEndedRequest, turnStartedRequest, costRequest:
		player, isPlayer := who.(playerCaller)
		if !isPlayer {
			return failure("this command only works inside a running player")
		}
		return s.fromPlayer(r, player)
	}
	return failure("unknown request")
}

func parseRequest(raw Request) (socketRequest, error) {
	switch raw.Kind {
	case KindStart:
		slug, err := mission.ParseSlug(strings.TrimSuffix(raw.Slug, ".md"))
		if err != nil {
			return nil, err
		}
		return startRequest{slug: slug, raw: []byte(raw.File)}, nil
	case KindBug:
		problem, err := mission.ParseText(raw.Problem)
		if err != nil || problem.String() == "" {
			return nil, errors.New("describe the problem in a few words")
		}
		return bugRequest{token: ParseRunToken(raw.Token), problem: problem}, nil
	case KindResume:
		slug, err := mission.ParseSlug(raw.Slug)
		if err != nil {
			return nil, err
		}
		note, err := mission.ParseText(raw.Note)
		if err != nil || note.String() == "" {
			return nil, errors.New("say what was fixed in a few words")
		}
		budget, err := parseBudgetChange(raw.Budget)
		if err != nil {
			return nil, err
		}
		var deadline deadlineChange = keepDeadline{}
		if raw.By != "" {
			deadline = moveDeadline{by: raw.By}
		}
		return resumeRequest{slug: slug, note: note, budget: budget, deadline: deadline}, nil
	case KindDone:
		slug, err := mission.ParseSlug(raw.Slug)
		if err != nil {
			return nil, err
		}
		note, err := mission.ParseText(raw.Note)
		if err != nil || note.String() == "" {
			return nil, errors.New("say why the mission is done in a few words")
		}
		if raw.PR == 0 {
			return closeRequest{slug: slug, note: note}, nil
		}
		pr, err := repo.ParsePRNumber(raw.PR)
		if err != nil {
			return nil, errors.New("give the merged pull request with --pr")
		}
		return doneRequest{slug: slug, pr: pr, note: note}, nil
	case KindSubscribe:
		return parseSubscribe(raw)
	case KindPushed:
		return parsePushed(raw)
	case KindPlayerStart, KindPlayerRunning, KindTurnEnded, KindTurnStarted, KindCost, KindTabClosed, KindPlayerQuit:
		return parsePaneRequest(raw)
	}
	return nil, fmt.Errorf("unknown request kind %q", raw.Kind)
}

func parseBudgetChange(raw string) (budgetChange, error) {
	if raw == "" {
		return keepBudget{}, nil
	}
	total, err := money.ParseUSD(raw)
	if err != nil {
		return nil, err
	}
	return raiseBudget{total: total}, nil
}

func (s *Server) start(ctx context.Context, request startRequest) Response {
	if err := s.queue(ctx, request.slug, request.raw); err != nil {
		return failure(err.Error())
	}
	return Response{Status: StatusOK, Message: "queued " + request.slug.String()}
}

func (s *Server) reportBug(ctx context.Context, request bugRequest, player playerCaller) Response {
	switch found := s.tokens.lookup(request.token).(type) {
	case tokenKnown:
		if found.ref.Namespace != player.namespace {
			return failure("this command only works inside a running player")
		}
		report := sqlite.BugReport{ID: id.New[id.Request](), Mission: found.ref.Mission, Run: found.ref.Run, Body: request.problem, At: time.Now()}
		if err := s.deps.Store.Commit(ctx, sqlite.Batch{BugReports: []sqlite.BugReport{report}}); err != nil {
			return failure("could not record the bug report")
		}
		return Response{Status: StatusOK, Message: "bug report recorded; stop now"}
	case tokenUnknown:
		return failure("this command only works inside a running player")
	}
	return failure("unknown run")
}

func failure(message string) Response {
	return Response{Status: StatusErr, Message: message}
}
