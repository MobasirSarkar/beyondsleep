package sqlite

import (
	"context"
	"errors"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func (MissionMoved) isStreamFact() {}
func (BranchFound) isStreamFact()  {}
func (BranchPushed) isStreamFact() {}
func (BranchMerged) isStreamFact() {}

// StreamAfter reads mission changes and branch moves in one order. The writer
// makes every event id, so a later commit always has a later id.
func (r *Reader) StreamAfter(ctx context.Context, cursor EventCursor, size PageSize) (page StreamPage, err error) {
	after := ""
	switch c := cursor.(type) {
	case AfterEvent:
		after = c.Event.String()
	case FromStart:
	}
	rows, err := r.db.QueryContext(ctx, streamAfterSQL, after, size.count)
	if err != nil {
		return StreamPage{}, &StoreError{Operation: "read stream", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	page.Next, page.State = cursor, PageComplete{}
	scanned := 0
	for rows.Next() {
		scanned++
		var row streamRow
		if err := rows.Scan(&row.id, &row.at, &row.kind, &row.subject, &row.branch, &row.from, &row.to, &row.pr); err != nil {
			return StreamPage{}, &StoreError{Operation: "read stream event", Err: err}
		}
		if parsed, err := id.Parse[id.Event](row.id); err == nil {
			page.Next = AfterEvent{Event: parsed}
		}
		event, err := decodeStreamEvent(row)
		if err != nil {
			page.Corrupt = append(page.Corrupt, &CorruptRowError{Table: "stream", Row: row.id, Err: err})
			continue
		}
		page.Events = append(page.Events, event)
	}
	if err := rows.Err(); err != nil {
		return StreamPage{}, &StoreError{Operation: "read stream", Err: err}
	}
	if scanned == size.count {
		page.State = PagePartial{}
	}
	return page, nil
}

func (r *Reader) LatestEvent(ctx context.Context) (EventCursor, error) {
	var raw string
	if err := r.db.QueryRowContext(ctx, latestEventSQL).Scan(&raw); err != nil {
		return nil, &StoreError{Operation: "read latest event", Err: err}
	}
	if raw == "" {
		return FromStart{}, nil
	}
	latest, err := id.Parse[id.Event](raw)
	if err != nil {
		return nil, &CorruptRowError{Table: "stream", Row: raw, Err: err}
	}
	return AfterEvent{Event: latest}, nil
}

func decodeStreamEvent(row streamRow) (StreamEvent, error) {
	eventID, err := id.Parse[id.Event](row.id)
	if err != nil {
		return StreamEvent{}, err
	}
	at, err := parseTime(row.at)
	if err != nil {
		return StreamEvent{}, err
	}
	fact, err := decodeStreamFact(row)
	if err != nil {
		return StreamEvent{}, err
	}
	return StreamEvent{ID: eventID, At: at, Fact: fact}, nil
}

func decodeStreamFact(row streamRow) (StreamFact, error) {
	switch row.kind {
	case kindMission:
		slug, err := mission.ParseSlug(row.subject)
		if err != nil {
			return nil, err
		}
		return MissionMoved{Slug: slug, From: StateTag{name: row.from}, To: StateTag{name: row.to}}, nil
	case kindFound, kindPush, kindMerge:
		return decodeBranchMove(row)
	}
	return nil, fmt.Errorf("unknown kind %q", row.kind)
}
