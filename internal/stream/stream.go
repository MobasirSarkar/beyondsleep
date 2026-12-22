package stream

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

func Alive(cursor sqlite.EventCursor, at time.Time) Event {
	alive := Event{Kind: KindAlive, At: stamp(at)}
	if after, isAfter := cursor.(sqlite.AfterEvent); isAfter {
		alive.ID = after.Event.String()
	}
	return alive
}

func Build(happened sqlite.StreamEvent) (Event, error) {
	event := Event{ID: happened.ID.String(), At: stamp(happened.At)}
	switch fact := happened.Fact.(type) {
	case sqlite.MissionMoved:
		event.Kind, event.Mission = KindMission, fact.Slug.String()
		event.From, event.To = fact.From.String(), fact.To.String()
	case sqlite.BranchFound:
		event.Kind, event.Repo, event.Branch = KindFound, fact.Repo.String(), fact.Branch.String()
		event.To = fact.To.String()
	case sqlite.BranchPushed:
		event.Kind, event.Repo, event.Branch = KindPush, fact.Repo.String(), fact.Branch.String()
		event.From, event.To = fact.From.String(), fact.To.String()
	case sqlite.BranchMerged:
		event.Kind, event.Repo, event.Branch = KindMerge, fact.Repo.String(), fact.Branch.String()
		event.From, event.To, event.PR = fact.From.String(), fact.To.String(), fact.PR.Int64()
	default:
		return Event{}, fmt.Errorf("stream: unknown fact %T", happened.Fact)
	}
	return event, nil
}

func Write(out io.Writer, event Event) error {
	line, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = out.Write(append(line, '\n'))
	return err
}

func Parse(line []byte) (Event, error) {
	var event Event
	if err := json.Unmarshal(line, &event, json.RejectUnknownMembers(true)); err != nil {
		return Event{}, fmt.Errorf("stream: unreadable event: %w", err)
	}
	switch event.Kind {
	case KindAlive, KindMission, KindFound, KindPush, KindMerge:
		return event, nil
	}
	return Event{}, fmt.Errorf("stream: unknown kind %q", event.Kind)
}

func stamp(at time.Time) string {
	return at.UTC().Format(time.RFC3339)
}
