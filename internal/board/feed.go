package board

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

type Syncer interface {
	Sync(ctx context.Context, cursor source.Cursor) (status.Snapshot, error)
	Host() string
}

//sumtype:decl
type Health interface{ isHealth() }

type Waiting struct{}

type Fresh struct{ At time.Time }

type Stale struct {
	At      time.Time
	Problem string
}

type Down struct{ Problem string }

func (Waiting) isHealth() {}
func (Fresh) isHealth()   {}
func (Stale) isHealth()   {}
func (Down) isHealth()    {}

type View struct {
	Snapshot status.Snapshot
	Health   Health
	Host     string
	Version  uint64
}

type Feed struct {
	arena Syncer
	clock func() time.Time

	mu       sync.RWMutex
	snapshot status.Snapshot
	events   map[string]status.Event
	corrupt  map[string]status.CorruptRow
	cursor   source.Cursor
	health   Health
	changed  chan struct{}
	version  uint64
}

const keptEvents = 20_000

func NewFeed(arena Syncer, clock func() time.Time) *Feed {
	return &Feed{arena: arena, clock: clock, events: map[string]status.Event{}, corrupt: map[string]status.CorruptRow{}, cursor: source.FromTheStart{}, health: Waiting{}, changed: make(chan struct{})}
}

func (f *Feed) Run(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		f.Poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (f *Feed) Poll(ctx context.Context) {
	f.mu.RLock()
	cursor := f.cursor
	f.mu.RUnlock()
	snapshot, err := f.arena.Sync(ctx, cursor)
	now := f.clock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if err != nil {
		f.health = failedHealth(f.health, err.Error())
		f.notify()
		return
	}
	f.merge(snapshot)
	f.health = Fresh{At: now}
	f.notify()
}

func (f *Feed) View() View {
	f.mu.RLock()
	defer f.mu.RUnlock()
	snapshot := f.snapshot
	snapshot.Events = slices.SortedFunc(maps.Values(f.events), func(a, b status.Event) int { return strings.Compare(b.ID, a.ID) })
	snapshot.Corrupt = slices.SortedFunc(maps.Values(f.corrupt), func(a, b status.CorruptRow) int { return strings.Compare(a.Table+a.Row, b.Table+b.Row) })
	return View{Snapshot: snapshot, Health: f.health, Host: f.arena.Host(), Version: f.version}
}

func (f *Feed) After(version uint64) <-chan struct{} {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.version != version {
		done := make(chan struct{})
		close(done)
		return done
	}
	return f.changed
}

func (f *Feed) merge(snapshot status.Snapshot) {
	for _, event := range snapshot.Events {
		f.events[event.ID] = event
	}
	for _, row := range snapshot.Corrupt {
		f.corrupt[row.Table+"\x00"+row.Row] = row
	}
	if len(f.events) > keptEvents {
		ids := slices.Sorted(maps.Keys(f.events))
		for _, old := range ids[:len(ids)-keptEvents] {
			delete(f.events, old)
		}
	}
	if next, err := id.Parse[id.Event](snapshot.Page.Next); err == nil {
		f.cursor = source.AfterEventID{Event: next}
	}
	snapshot.Events, snapshot.Corrupt = nil, nil
	f.snapshot = snapshot
}

func (f *Feed) notify() {
	f.version++
	close(f.changed)
	f.changed = make(chan struct{})
}

func failedHealth(previous Health, problem string) Health {
	switch last := previous.(type) {
	case Fresh:
		return Stale{At: last.At, Problem: problem}
	case Stale:
		return Stale{At: last.At, Problem: problem}
	case Waiting, Down:
		return Down{Problem: problem}
	}
	return Down{Problem: problem}
}
