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

	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sandbox"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/wire"
)

//sumtype:decl
type socketRequest interface{ isSocketRequest() }

type startRequest struct {
	slug mission.Slug
	raw  []byte
}

type bugRequest struct {
	token   RunToken
	problem mission.Text
}

func (startRequest) isSocketRequest() {}
func (bugRequest) isSocketRequest()   {}

const (
	socketMode     = 0o600
	maxConnections = 16
	maxPerCaller   = 4
	requestWait    = 2 * time.Second
	acceptBackoff  = time.Second
)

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
			defer func() { <-slots }()
			s.handle(ctx, conn, home, callers)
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

func (s *Server) handle(ctx context.Context, conn *net.UnixConn, home sandbox.Namespace, callers *callerCounts) {
	defer func() { _ = conn.Close() }()
	who, namespace, err := identify(conn, home)
	if err != nil {
		s.deps.Logger.Warn("refused socket caller", "err", err)
		return
	}
	if err := callers.enter(namespace); err != nil {
		return
	}
	defer callers.leave(namespace)
	now := time.Now()
	if errors.Join(conn.SetReadDeadline(now.Add(requestWait)), conn.SetWriteDeadline(now.Add(wire.Deadline))) != nil {
		return
	}
	_ = json.MarshalWrite(conn, s.answer(ctx, conn, who))
}

type callerCounts struct {
	lock   sync.Mutex
	counts map[sandbox.Namespace]int
}

func newCallerCounts() *callerCounts {
	return &callerCounts{counts: map[sandbox.Namespace]int{}}
}

var errTooManyConnections = errors.New("serve: too many connections from one caller")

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

func (s *Server) answer(ctx context.Context, conn *net.UnixConn, who caller) wire.Response {
	var raw wire.Request
	if err := wire.Read(conn, &raw); err != nil {
		return failure("unreadable request")
	}
	request, err := parseRequest(raw)
	if err != nil {
		return failure(err.Error())
	}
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
	}
	return failure("unknown request")
}

func parseRequest(raw wire.Request) (socketRequest, error) {
	switch raw.Kind {
	case wire.KindStart:
		slug, err := mission.ParseSlug(strings.TrimSuffix(raw.Slug, ".md"))
		if err != nil {
			return nil, err
		}
		return startRequest{slug: slug, raw: []byte(raw.File)}, nil
	case wire.KindBug:
		problem, err := mission.ParseText(raw.Problem)
		if err != nil || problem.String() == "" {
			return nil, errors.New("describe the problem in a few words")
		}
		return bugRequest{token: ParseRunToken(raw.Token), problem: problem}, nil
	}
	return nil, fmt.Errorf("unknown request kind %q", raw.Kind)
}

func (s *Server) start(ctx context.Context, request startRequest) wire.Response {
	file, err := mission.Parse(mission.ParseRequest{
		Raw: request.raw, Slug: request.slug, Defaults: s.deps.Config.Defaults, Now: time.Now(), Zone: s.deps.Config.Zone,
	})
	if err != nil {
		return failure(err.Error())
	}
	if _, err := s.deps.Config.Repos.Lookup(file.Repo); err != nil {
		return failure(err.Error())
	}
	batch := sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: id.New[id.Mission](), File: file, At: time.Now()}}}
	if err := s.deps.Store.Commit(ctx, batch); err != nil {
		return failure("could not queue " + request.slug.String() + "; a mission with that name may exist")
	}
	return wire.Response{Status: wire.StatusOK, Message: "queued " + request.slug.String()}
}

func (s *Server) reportBug(ctx context.Context, request bugRequest, player playerCaller) wire.Response {
	switch found := s.tokens.lookup(request.token).(type) {
	case tokenKnown:
		if found.ref.Namespace != player.namespace {
			return failure("this command only works inside a running player")
		}
		report := sqlite.BugReport{ID: id.New[id.Request](), Mission: found.ref.Mission, Run: found.ref.Run, Body: request.problem, At: time.Now()}
		if err := s.deps.Store.Commit(ctx, sqlite.Batch{BugReports: []sqlite.BugReport{report}}); err != nil {
			return failure("could not record the bug report")
		}
		return wire.Response{Status: wire.StatusOK, Message: "bug report recorded; stop now"}
	case tokenUnknown:
		return failure("this command only works inside a running player")
	}
	return failure("unknown run")
}

func failure(message string) wire.Response {
	return wire.Response{Status: wire.StatusErr, Message: message}
}
