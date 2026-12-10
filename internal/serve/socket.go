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

const socketMode = 0o600

func (s *Server) ServeSocket(ctx context.Context) error {
	listener, err := listen(s.deps.SocketPath)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	var connections sync.WaitGroup
	defer connections.Wait()
	for {
		conn, err := listener.AcceptUnix()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("serve: accept: %w", err)
		}
		connections.Go(func() { s.handle(ctx, conn) })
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

func (s *Server) handle(ctx context.Context, conn *net.UnixConn) {
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(wire.Deadline)); err != nil {
		return
	}
	if err := checkPeer(conn); err != nil {
		s.deps.Logger.Warn("refused socket caller", "err", err)
		return
	}
	response := s.answer(ctx, conn)
	if err := json.MarshalWrite(conn, response); err != nil {
		s.deps.Logger.Warn("write socket response", "err", err)
	}
}

func (s *Server) answer(ctx context.Context, conn *net.UnixConn) wire.Response {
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
		return s.start(ctx, r)
	case bugRequest:
		return s.reportBug(ctx, r)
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

func (s *Server) reportBug(ctx context.Context, request bugRequest) wire.Response {
	switch found := s.tokens.lookup(request.token).(type) {
	case tokenKnown:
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
