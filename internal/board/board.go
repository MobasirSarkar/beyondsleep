package board

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func (Waiting) isHealth() {}
func (Fresh) isHealth()   {}
func (Stale) isHealth()   {}
func (Down) isHealth()    {}

func NewFeed(arena Arena, clock func() time.Time) *Feed {
	return &Feed{arena: arena, clock: clock, events: map[string]status.Event{}, corrupt: map[string]status.CorruptRow{}, cursor: source.FromTheStart{}, health: Waiting{}, changed: make(chan struct{})}
}

// Run follows the Arena's event stream until ctx ends, and reads the missions
// again when an event says they changed.
func (f *Feed) Run(ctx context.Context) {
	wait := retryFirst
	for {
		err := f.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		if f.isFresh() {
			wait = retryFirst
		}
		f.lost(ctx, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(2*wait, retryMost)
	}
}

func (f *Feed) listen(ctx context.Context) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	silence := time.AfterFunc(streamSilence, func() { cancel(errSilent) })
	defer silence.Stop()
	err := f.arena.Follow(ctx, func(event stream.Event) error {
		silence.Stop()
		defer silence.Reset(streamSilence)
		if f.isBehind(event) {
			return f.Refresh(ctx)
		}
		f.heard()
		return nil
	})
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return err
}

func (f *Feed) isBehind(event stream.Event) bool {
	if !f.isFresh() {
		return true
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.clock().Sub(f.synced) >= snapshotAge {
		return true
	}
	after, isAfter := f.cursor.(source.AfterEventID)
	return event.Kind == stream.KindMission && (!isAfter || event.ID > after.Event.String())
}

func (f *Feed) isFresh() bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	_, fresh := f.health.(Fresh)
	return fresh
}

// Refresh reads the missions and the events since the last read.
func (f *Feed) Refresh(ctx context.Context) error {
	f.mu.RLock()
	cursor := f.cursor
	f.mu.RUnlock()
	snapshot, err := f.arena.Sync(ctx, cursor)
	if err != nil {
		f.fail(err)
		return err
	}
	now := f.clock()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.merge(snapshot)
	f.synced, f.health = now, Fresh{At: now}
	f.notify()
	return nil
}

func (f *Feed) heard() {
	now := f.clock()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.health = Fresh{At: now}
	f.notify()
}

// The missions can be read while the engine is stopped, so a board that has
// none yet still shows them.
func (f *Feed) lost(ctx context.Context, problem error) {
	switch f.View().Health.(type) {
	case Waiting, Down:
		_ = f.Refresh(ctx)
	case Fresh, Stale:
	}
	f.fail(problem)
}

func (f *Feed) fail(problem error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.health = failedHealth(f.health, problem.Error())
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
