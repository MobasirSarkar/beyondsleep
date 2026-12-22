package board_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
)

const thirdEvent = "019b0a00-0000-7000-8000-000000000003"

// liveArena answers each Follow with the next script, then stays silent.
type liveArena struct {
	began   time.Time
	latest  string
	syncErr error
	syncs   []time.Duration
	follows []time.Duration
	scripts []func(say func(stream.Event) error) error
}

func (a *liveArena) Host() string { return "arena" }

func (a *liveArena) Sync(context.Context, source.Cursor) (status.Snapshot, error) {
	a.syncs = append(a.syncs, time.Since(a.began))
	return status.Snapshot{Missions: []status.Mission{{ID: a.latest}}, Page: status.Page{Next: a.latest, State: "complete"}}, a.syncErr
}

func (a *liveArena) Follow(ctx context.Context, handle func(stream.Event) error) error {
	a.follows = append(a.follows, time.Since(a.began))
	if len(a.scripts) > 0 {
		script := a.scripts[0]
		a.scripts = a.scripts[1:]
		if err := script(handle); err != nil {
			return err
		}
	}
	<-ctx.Done()
	return ctx.Err()
}

func alive() stream.Event { return stream.Event{Kind: stream.KindAlive} }

func watchFor(t *testing.T, arena *liveArena, howLong time.Duration) *board.Feed {
	t.Helper()
	arena.began = time.Now()
	feed := board.NewFeed(arena, time.Now)
	ctx, stop := context.WithTimeout(t.Context(), howLong)
	defer stop()
	feed.Run(ctx)
	return feed
}

func TestTheBoardReadsMissionsOnlyWhenOneChanged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		arena := &liveArena{latest: firstEvent}
		arena.scripts = append(arena.scripts, func(say func(stream.Event) error) error {
			for _, event := range []stream.Event{alive(), {Kind: stream.KindMission, ID: firstEvent}, {Kind: stream.KindPush, ID: secondEvent}} {
				if err := say(event); err != nil {
					return err
				}
			}
			time.Sleep(10 * time.Second)
			arena.latest = thirdEvent
			for _, id := range []string{secondEvent, thirdEvent} {
				if err := say(stream.Event{Kind: stream.KindMission, ID: id}); err != nil {
					return err
				}
			}
			time.Sleep(15 * time.Second)
			return say(alive())
		})
		feed := watchFor(t, arena, 30*time.Second)
		if want := []time.Duration{0, 10 * time.Second}; !slices.Equal(arena.syncs, want) {
			t.Fatalf("read at %v, want %v: a burst is one read, and a push is none", arena.syncs, want)
		}
		view := feed.View()
		if fresh, isFresh := view.Health.(board.Fresh); !isFresh || fresh.At.Sub(arena.began) != 25*time.Second || view.Snapshot.Missions[0].ID != thirdEvent {
			t.Fatalf("an alive line keeps the board fresh: %#v", view)
		}
	})
}

func TestNumbersThatMoveWithTheClockAreReadAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		arena := &liveArena{latest: firstEvent}
		arena.scripts = append(arena.scripts, func(say func(stream.Event) error) error {
			for {
				if err := say(alive()); err != nil {
					return err
				}
				time.Sleep(15 * time.Second)
				if time.Since(arena.began) > 21*time.Minute {
					return nil
				}
			}
		})
		watchFor(t, arena, 21*time.Minute)
		if want := []time.Duration{0, 10 * time.Minute, 20 * time.Minute}; !slices.Equal(arena.syncs, want) {
			t.Fatalf("read at %v, want %v", arena.syncs, want)
		}
	})
}

func TestASilentStreamGoesStaleAndCatchesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		arena := &liveArena{latest: firstEvent}
		var during board.Health
		var feed *board.Feed
		arena.began = time.Now()
		arena.scripts = append(arena.scripts,
			func(say func(stream.Event) error) error { return say(alive()) },
			func(say func(stream.Event) error) error {
				during = feed.View().Health
				arena.latest = secondEvent
				return say(alive())
			})
		feed = board.NewFeed(arena, time.Now)
		ctx, stop := context.WithTimeout(t.Context(), 50*time.Second)
		defer stop()
		feed.Run(ctx)
		if stale, isStale := during.(board.Stale); !isStale || !strings.Contains(stale.Problem, "no word from the arena for 45s") {
			t.Fatalf("while silent: %#v", during)
		}
		if want := []time.Duration{0, 46 * time.Second}; !slices.Equal(arena.follows, want) || !slices.Equal(arena.syncs, want) {
			t.Fatalf("connected at %v, read at %v, want both %v", arena.follows, arena.syncs, want)
		}
		if _, fresh := feed.View().Health.(board.Fresh); !fresh || feed.View().Snapshot.Missions[0].ID != secondEvent {
			t.Fatalf("after: %#v", feed.View())
		}
	})
}

func TestAStoppedEngineStillShowsMissionsAndRetriesSlower(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		arena := &liveArena{latest: firstEvent}
		refuse := func(func(stream.Event) error) error { return errors.New("beyond serve is not running") }
		for range 20 {
			arena.scripts = append(arena.scripts, refuse)
		}
		feed := watchFor(t, arena, 100*time.Second)
		var want []time.Duration
		for _, second := range []int{0, 1, 3, 7, 15, 31, 61, 91} {
			want = append(want, time.Duration(second)*time.Second)
		}
		if !slices.Equal(arena.follows, want) {
			t.Errorf("tried at %v, want %v", arena.follows, want)
		}
		if stale, isStale := feed.View().Health.(board.Stale); !isStale || stale.Problem != "beyond serve is not running" || len(feed.View().Snapshot.Missions) != 1 || len(arena.syncs) != 1 {
			t.Errorf("%d reads, %#v", len(arena.syncs), feed.View())
		}
	})
}

func TestAnUnreadableSnapshotIsNotRetriedInATightLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		arena := &liveArena{syncErr: errors.New("arena sends version 1, board reads 2")}
		for range 20 {
			arena.scripts = append(arena.scripts, func(say func(stream.Event) error) error { return say(alive()) })
		}
		feed := watchFor(t, arena, 60*time.Second)
		if len(arena.follows) != 6 {
			t.Errorf("tried at %v", arena.follows)
		}
		if down, isDown := feed.View().Health.(board.Down); !isDown || down.Problem != arena.syncErr.Error() {
			t.Errorf("got %#v", feed.View().Health)
		}
	})
}
