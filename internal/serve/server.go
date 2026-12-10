package serve

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

type Dependencies struct {
	Config     config.Config
	Store      Store
	Players    Players
	CI         CI
	Worktrees  Worktrees
	SocketPath string
	Packs      func() (claude.Packs, error)
	Logger     *slog.Logger
}

type Server struct {
	deps     Dependencies
	tokens   *tokenBook
	running  map[id.Mission]activeRun
	finished chan finishedRun
	players  sync.WaitGroup
}

type activeRun struct {
	run    id.Run
	kind   sqlite.RunKind
	slot   sqlite.PlayerSlot
	token  RunToken
	cancel context.CancelFunc
}

type finishedRun struct {
	mission id.Mission
	run     id.Run
	kind    sqlite.RunKind
	result  claude.Result
}

const (
	tickEvery        = 30 * time.Second
	finishedBuffer   = 64
	shutdownDeadline = 2 * time.Minute
)

func New(deps Dependencies) *Server {
	return &Server{
		deps:     deps,
		tokens:   newTokenBook(),
		running:  map[id.Mission]activeRun{},
		finished: make(chan finishedRun, finishedBuffer),
	}
}

func (s *Server) Run(ctx context.Context) error {
	ticker := time.NewTicker(tickEvery)
	defer ticker.Stop()
	s.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return s.shutdown(ctx)
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Server) shutdown(ctx context.Context) error {
	for _, active := range s.running {
		active.cancel()
	}
	waiting := len(s.running)
	ended := make([]finishedRun, 0, waiting)
	for range waiting {
		ended = append(ended, <-s.finished)
	}
	s.players.Wait()
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownDeadline)
	defer cancel()
	s.recordEndedRuns(flush, ended)
	return nil
}
