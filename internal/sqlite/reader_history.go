package sqlite

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

//sumtype:decl
type EventCursor interface{ isEventCursor() }

type FromStart struct{}

type AfterEvent struct{ Event id.Event }

func (FromStart) isEventCursor()  {}
func (AfterEvent) isEventCursor() {}

type PageSize struct{ count int }

const maxPageSize = 1000

func ParsePageSize(count int) (PageSize, error) {
	if count < 1 || count > maxPageSize {
		return PageSize{}, &StoreError{Operation: "page size", Err: fmt.Errorf("must be 1 to %d", maxPageSize)}
	}
	return PageSize{count: count}, nil
}

type EventPage struct {
	Events  []Event
	Corrupt []*CorruptRowError
	Next    EventCursor
	State   PageState
}

//sumtype:decl
type PageState interface{ isPageState() }

type PageComplete struct{}

type PagePartial struct{}

func (PageComplete) isPageState() {}
func (PagePartial) isPageState()  {}

type StateFact struct {
	Mission id.Mission
	At      time.Time
	To      StateTag
	Lives   LivesAfter
	Before  LivesAfter
}

type RunSpan struct {
	Mission id.Mission
	Run     id.Run
	Kind    RunKind
	Slot    Slot
	Started time.Time
	Ending  RunEnding
}

//sumtype:decl
type RunEnding interface{ isRunEnding() }

type EndedAt struct{ At time.Time }

type StillOpen struct{}

func (EndedAt) isRunEnding()   {}
func (StillOpen) isRunEnding() {}

const eventColumnsSQL = `id, mission_id, at, from_state, to_state, COALESCE(lives_left, -1), state_data, cause, cause_data`

func (r *Reader) EventsAfter(ctx context.Context, cursor EventCursor, size PageSize) (page EventPage, err error) {
	after := ""
	switch c := cursor.(type) {
	case AfterEvent:
		after = c.Event.String()
	case FromStart:
	default:
		return EventPage{}, &StoreError{Operation: "list events", Err: fmt.Errorf("unknown cursor %T", cursor)}
	}
	rows, err := r.db.QueryContext(ctx, "SELECT "+eventColumnsSQL+" FROM events WHERE id > ? ORDER BY id LIMIT ?", after, size.count)
	if err != nil {
		return EventPage{}, &StoreError{Operation: "list events", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	page.Next, page.State = cursor, PageComplete{}
	scanned := 0
	for rows.Next() {
		scanned++
		var row eventScan
		if err := rows.Scan(&row.id, &row.mission, &row.at, &row.from, &row.to, &row.lives, &row.stateData, &row.cause, &row.causeData); err != nil {
			return EventPage{}, &StoreError{Operation: "read event", Err: err}
		}
		if parsed, err := id.Parse[id.Event](row.id); err == nil {
			page.Next = AfterEvent{Event: parsed}
		}
		event, err := decodeEvent(row)
		if err != nil {
			page.Corrupt = append(page.Corrupt, &CorruptRowError{Table: "events", Row: row.id, Err: err})
			continue
		}
		page.Events = append(page.Events, event)
	}
	if err := rows.Err(); err != nil {
		return EventPage{}, &StoreError{Operation: "list events", Err: err}
	}
	if scanned == size.count {
		page.State = PagePartial{}
	}
	return page, nil
}

type StateFacts struct {
	Facts   []StateFact
	Corrupt []*CorruptRowError
}

type RunSpans struct {
	Spans   []RunSpan
	Corrupt []*CorruptRowError
}

func (r *Reader) StateFactsSince(ctx context.Context, since time.Time) (list StateFacts, err error) {
	rows, err := r.db.QueryContext(ctx, `SELECT mission_id, at, to_state, lives, before FROM (
		SELECT mission_id, at, id, to_state, COALESCE(lives_left, -1) AS lives,
			COALESCE(LAG(lives_left) OVER (PARTITION BY mission_id ORDER BY id), -1) AS before FROM events)
		WHERE at >= ? ORDER BY at, id`, formatTime(since))
	if err != nil {
		return StateFacts{}, &StoreError{Operation: "list state facts", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var missionID, at, to string
		var lives, before int64
		if err := rows.Scan(&missionID, &at, &to, &lives, &before); err != nil {
			return StateFacts{}, &StoreError{Operation: "read state fact", Err: err}
		}
		fact, err := decodeStateFact(missionID, at, to, lives)
		if err == nil {
			fact.Before, err = decodeLivesAfter(before)
		}
		if err != nil {
			list.Corrupt = append(list.Corrupt, &CorruptRowError{Table: "events", Row: missionID + " " + at, Err: err})
			continue
		}
		list.Facts = append(list.Facts, fact)
	}
	if err := rows.Err(); err != nil {
		return StateFacts{}, &StoreError{Operation: "list state facts", Err: err}
	}
	return list, nil
}

func (r *Reader) RunsSince(ctx context.Context, since time.Time) (list RunSpans, err error) {
	rows, err := r.db.QueryContext(ctx, `SELECT mission_id, run_id, kind, COALESCE(slot, 0), started_at, ended_at FROM finished_runs WHERE ended_at >= ?
		UNION ALL SELECT mission_id, run_id, kind, COALESCE(slot, 0), started_at, '' FROM open_runs ORDER BY 5, 2`, formatTime(since))
	if err != nil {
		return RunSpans{}, &StoreError{Operation: "list runs", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var row runScan
		if err := rows.Scan(&row.mission, &row.run, &row.kind, &row.slot, &row.started, &row.ended); err != nil {
			return RunSpans{}, &StoreError{Operation: "read run", Err: err}
		}
		span, err := decodeRunSpan(row)
		if err != nil {
			list.Corrupt = append(list.Corrupt, &CorruptRowError{Table: "runs", Row: row.run, Err: err})
			continue
		}
		list.Spans = append(list.Spans, span)
	}
	if err := rows.Err(); err != nil {
		return RunSpans{}, &StoreError{Operation: "list runs", Err: err}
	}
	return list, nil
}

type eventScan struct {
	id, mission, at, from, to, stateData, cause, causeData string
	lives                                                  int64
}

type runScan struct {
	mission, run, kind, started, ended string
	slot                               int64
}

func decodeEvent(row eventScan) (Event, error) {
	eventID, err := id.Parse[id.Event](row.id)
	if err != nil {
		return Event{}, err
	}
	fact, err := decodeStateFact(row.mission, row.at, row.to, row.lives)
	if err != nil {
		return Event{}, err
	}
	cause, err := decodeCause(row.cause, row.causeData)
	if err != nil {
		return Event{}, err
	}
	return Event{
		ID: eventID, Mission: fact.Mission, At: fact.At, From: StateTag{name: row.from},
		To: decodeEventState(fact.To, row.stateData), Lives: fact.Lives, Cause: cause,
	}, nil
}

func decodeEventState(tag StateTag, raw string) EventState {
	state, err := decodeState(tag.name, raw)
	if err != nil {
		return StateTagOnly{Tag: tag}
	}
	return StateWithData{State: state}
}

func decodeStateFact(missionID, at, to string, lives int64) (StateFact, error) {
	parsed, err := id.Parse[id.Mission](missionID)
	if err != nil {
		return StateFact{}, err
	}
	when, err := parseTime(at)
	if err != nil {
		return StateFact{}, err
	}
	after, err := decodeLivesAfter(lives)
	if err != nil {
		return StateFact{}, err
	}
	return StateFact{Mission: parsed, At: when, To: StateTag{name: to}, Lives: after}, nil
}

func decodeLivesAfter(raw int64) (LivesAfter, error) {
	if raw < 0 {
		return UnknownLives{}, nil
	}
	lives, err := mission.ParseLives(raw)
	if err != nil {
		return nil, err
	}
	return KnownLives{Lives: lives}, nil
}

func decodeRunSpan(row runScan) (RunSpan, error) {
	missionID, err := id.Parse[id.Mission](row.mission)
	if err != nil {
		return RunSpan{}, err
	}
	run, err := id.Parse[id.Run](row.run)
	if err != nil {
		return RunSpan{}, err
	}
	kind, err := decodeRunKind(row.kind)
	if err != nil {
		return RunSpan{}, err
	}
	slot, err := decodeSlot(row.slot)
	if err != nil {
		return RunSpan{}, err
	}
	started, err := parseTime(row.started)
	if err != nil {
		return RunSpan{}, err
	}
	var ending RunEnding = StillOpen{}
	if row.ended != "" {
		ended, err := parseTime(row.ended)
		if err != nil {
			return RunSpan{}, err
		}
		ending = EndedAt{At: ended}
	}
	return RunSpan{Mission: missionID, Run: run, Kind: kind, Slot: slot, Started: started, Ending: ending}, nil
}
