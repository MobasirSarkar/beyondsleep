package serve

import (
	"context"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/intake"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func New(deps Dependencies) *Server {
	return &Server{
		deps:     deps,
		tokens:   newTokenBook(),
		panes:    newPaneBook(),
		running:  map[id.Mission]activeRun{},
		finished: make(chan finishedRun, finishedBuffer),
		asks:     make(chan ownerAsk),
		streams:  make(chan struct{}, maxStreams),
		refused:  map[intake.FileName]intake.BlobID{},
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
		case ask := <-s.asks:
			ask.reply <- s.handleOwner(ctx, ask.request)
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
	s.closeAllPanes(flush)
	return nil
}
