package serve

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
)

type subscription struct {
	events chan stream.Event
	ended  chan error
	stop   context.CancelFunc
}

// quietStore has no events and never changes.
type quietStore struct {
	Store
	changed chan struct{}
}

func (s quietStore) LatestEvent(context.Context) (sqlite.EventCursor, error) {
	return sqlite.FromStart{}, nil
}

func (s quietStore) StreamAfter(_ context.Context, cursor sqlite.EventCursor, _ sqlite.PageSize) (sqlite.StreamPage, error) {
	return sqlite.StreamPage{Next: cursor, State: sqlite.PageComplete{}}, nil
}

func (s quietStore) Changed() <-chan struct{} {
	return s.changed
}

func TestAReaderThatWasAwayGetsWhatItMissedOnce(t *testing.T) {
	h := newHarness(t, 1)
	socketPath := h.serveSocket(t)
	h.move(t, "a")

	first := subscribe(t, socketPath, "")
	if alive := first.next(t); alive.Kind != stream.KindAlive || alive.ID == "" {
		t.Fatalf("a stream opens with an alive line that says where it starts: %+v", alive)
	}
	h.move(t, "b")
	seen := first.next(t)
	if seen.Kind != stream.KindPush || seen.Repo != "api" || seen.Branch != "main" || seen.From != strings.Repeat("a", 40) || seen.To != strings.Repeat("b", 40) {
		t.Fatalf("got %+v", seen)
	}
	first.stop()
	if err := <-first.ended; !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}

	h.move(t, "c")
	h.addMission(t, "digest")
	h.move(t, "d")

	second := subscribe(t, socketPath, seen.ID)
	var got []string
	for range 4 {
		event := second.next(t)
		got = append(got, event.Kind+" "+event.Mission+event.To)
	}
	want := []string{"alive ", "push " + strings.Repeat("c", 40), "mission digestqueued", "push " + strings.Repeat("d", 40)}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestStreamsLeaveTheRequestSlotsFree(t *testing.T) {
	h := newHarness(t, 1)
	socketPath := h.serveSocket(t)
	open := make([]subscription, 0, maxStreams)
	for range maxStreams {
		reader := subscribe(t, socketPath, "")
		reader.next(t)
		open = append(open, reader)
	}
	if _, err := Send(t.Context(), socketPath, Request{Kind: KindStart, Slug: "digest", File: missionText(t)}); err != nil {
		t.Fatalf("open streams must not block a request: %v", err)
	}
	refused := subscribe(t, socketPath, "")
	if _, remote := errors.AsType[*RemoteError](<-refused.ended); !remote {
		t.Fatal("one stream too many must be refused")
	}
	open[0].stop()
	<-open[0].ended
	h.move(t, "a")
	for len(h.server.streams) == maxStreams {
		if t.Context().Err() != nil {
			t.Fatal("a reader that left still holds its stream")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestStoppingServeEndsItsStreams(t *testing.T) {
	h := newHarness(t, 1)
	h.server.deps.SocketPath = t.TempDir() + "/beyond.sock"
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- h.server.ServeSocket(ctx) }()
	waitForSocket(t, h.server.deps.SocketPath)
	reader := subscribe(t, h.server.deps.SocketPath, "")
	reader.next(t)
	stop()
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	if err := <-reader.ended; !errors.Is(err, ErrStreamEnded) {
		t.Fatalf("got %v", err)
	}
}

func TestPlayersCannotReadTheStreamOrReportPushes(t *testing.T) {
	h := newHarness(t, 1)
	socketPath := h.serveSocket(t)
	for want, request := range map[string]Request{
		"players cannot read the event stream": {Kind: KindSubscribe},
		"players cannot report pushes":         {Kind: KindPushed, Repo: "base", Branch: "main", Commit: strings.Repeat("a", 40)},
	} {
		if got := startSandboxedClient(t, socketPath, request).send(t); !strings.Contains(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if len(h.server.streams) != 0 {
		t.Error("a refused player holds a stream")
	}
}

func TestAQuietStreamSendsAliveLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, near, done := pipeStream(t)
		lines := bufio.NewScanner(near)
		began := time.Now()
		for beat := range 3 {
			if !lines.Scan() {
				t.Fatal(lines.Err())
			}
			event, err := stream.Parse(lines.Bytes())
			if err != nil || event.Kind != stream.KindAlive || time.Since(began) != time.Duration(beat)*aliveEvery {
				t.Fatalf("beat %d after %s: %+v, %v", beat, time.Since(began), event, err)
			}
		}
		_ = near.Close()
		<-done
		if len(server.streams) != 0 {
			t.Error("the stream was not given back")
		}
	})
}

func TestAStuckReaderIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server, near, done := pipeStream(t)
		began := time.Now()
		<-done
		if waited := time.Since(began); waited != Deadline || len(server.streams) != 0 {
			t.Fatalf("dropped after %s, %d streams held", waited, len(server.streams))
		}
		_ = near.Close()
	})
}

func pipeStream(t *testing.T) (*Server, net.Conn, chan struct{}) {
	t.Helper()
	server := New(Dependencies{Store: quietStore{changed: make(chan struct{})}, Logger: quietLogger()})
	near, far := net.Pipe()
	if server.admitStream().Status != StatusOK {
		t.Fatal("no stream free")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		server.stream(t.Context(), far, startNow{})
		_ = far.Close()
	}()
	return server, near, done
}

func subscribe(t *testing.T, socketPath, after string) subscription {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	reader := subscription{events: make(chan stream.Event, streamPage), ended: make(chan error, 1), stop: cancel}
	t.Cleanup(cancel)
	go func() {
		reader.ended <- Subscribe(ctx, SubscribeOptions{SocketPath: socketPath, After: after}, func(event stream.Event) error {
			reader.events <- event
			return nil
		})
	}()
	return reader
}

func (s subscription) next(t *testing.T) stream.Event {
	t.Helper()
	select {
	case event := <-s.events:
		return event
	case err := <-s.ended:
		t.Fatalf("the stream ended: %v", err)
	case <-time.After(Deadline):
		t.Fatal("no event came")
	}
	return stream.Event{}
}

func (h *harness) move(t *testing.T, digit string) {
	t.Helper()
	h.server.deps.Branches = &fakeBranches{heads: []github.BranchHead{pushedHead(t, digit)}}
	h.server.checkBranches(t.Context(), h.server.newFollower())
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
