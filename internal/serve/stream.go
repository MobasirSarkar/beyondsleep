package serve

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

// ErrStreamEnded means serve stopped or dropped a reader that fell behind.
// Subscribe again after the last event id.
var ErrStreamEnded = errors.New("beyond serve ended the event stream")

func (startNow) isStreamStart()   {}
func (startAfter) isStreamStart() {}

func (hangUp) isAfterReply()     {}
func (sendEvents) isAfterReply() {}

// Subscribe calls handle for each event until ctx ends, handle fails or serve
// ends the stream.
func Subscribe(ctx context.Context, options SubscribeOptions, handle func(stream.Event) error) error {
	conn, err := dial(ctx, options.SocketPath, Request{Kind: KindSubscribe, After: options.After})
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer func() { stop(); _ = conn.Close() }()
	lines := bufio.NewScanner(conn)
	lines.Buffer(nil, stream.MaxLineBytes)
	if !lines.Scan() {
		return endOf(ctx, lines)
	}
	var response Response
	if err := json.Unmarshal(lines.Bytes(), &response, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("wire: %w", err)
	}
	if response.Status != StatusOK {
		return &RemoteError{Message: response.Message}
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return err
	}
	for lines.Scan() {
		event, err := stream.Parse(lines.Bytes())
		if err != nil {
			return err
		}
		if err := handle(event); err != nil {
			return err
		}
	}
	return endOf(ctx, lines)
}

func endOf(ctx context.Context, lines *bufio.Scanner) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := lines.Err(); err != nil {
		return errors.Join(ErrStreamEnded, err)
	}
	return ErrStreamEnded
}

func parseSubscribe(raw Request) (socketRequest, error) {
	if raw.After == "" {
		return subscribeRequest{start: startNow{}}, nil
	}
	event, err := id.Parse[id.Event](raw.After)
	if err != nil {
		return nil, err
	}
	return subscribeRequest{start: startAfter{event: event}}, nil
}

func (s *Server) admitStream() Response {
	select {
	case s.streams <- struct{}{}:
		return Response{Status: StatusOK, Message: "subscribed"}
	default:
		return failure("too many event streams are open")
	}
}

func (s *Server) stream(ctx context.Context, conn net.Conn, start streamStart) {
	defer func() { <-s.streams }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	cursor, err := s.streamCursor(ctx, start)
	if err != nil {
		s.deps.Logger.Error("start an event stream", "err", err)
		return
	}
	if err := sendLine(conn, stream.Alive(cursor, time.Now())); err != nil {
		return
	}
	alive := time.NewTicker(aliveEvery)
	defer alive.Stop()
	for {
		changed := s.deps.Store.Changed()
		cursor, err = s.sendAfter(ctx, conn, cursor)
		if err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-alive.C:
			if err := sendLine(conn, stream.Alive(cursor, time.Now())); err != nil {
				return
			}
		}
	}
}

func (s *Server) streamCursor(ctx context.Context, start streamStart) (sqlite.EventCursor, error) {
	switch from := start.(type) {
	case startNow:
		return s.deps.Store.LatestEvent(ctx)
	case startAfter:
		return sqlite.AfterEvent{Event: from.event}, nil
	}
	return nil, fmt.Errorf("serve: unknown stream start %T", start)
}

func (s *Server) sendAfter(ctx context.Context, conn net.Conn, cursor sqlite.EventCursor) (sqlite.EventCursor, error) {
	size, err := sqlite.ParsePageSize(streamPage)
	if err != nil {
		return cursor, err
	}
	for {
		page, err := s.deps.Store.StreamAfter(ctx, cursor, size)
		if err != nil {
			if ctx.Err() == nil {
				s.deps.Logger.Error("read the event stream", "err", err)
			}
			return cursor, err
		}
		for _, corrupt := range page.Corrupt {
			s.deps.Logger.Error("skipping a corrupt event", "err", corrupt)
		}
		for _, happened := range page.Events {
			event, err := stream.Build(happened)
			if err != nil {
				return cursor, err
			}
			if err := sendLine(conn, event); err != nil {
				return cursor, err
			}
		}
		cursor = page.Next
		if _, complete := page.State.(sqlite.PageComplete); complete {
			return cursor, nil
		}
	}
}

// A reader that takes nothing for the whole deadline is dropped; it resumes
// from its last event id.
func sendLine(conn net.Conn, event stream.Event) error {
	if err := conn.SetWriteDeadline(time.Now().Add(Deadline)); err != nil {
		return err
	}
	return stream.Write(conn, event)
}
