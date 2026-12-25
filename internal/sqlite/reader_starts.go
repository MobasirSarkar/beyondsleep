package sqlite

import (
	"context"
	"errors"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

// RunStarts reads why the mission's runs started, newest first, back to the
// owner's last resume. Claude waking by itself is no run start.
func (r *Reader) RunStarts(ctx context.Context, missionID id.Mission) (starts engine.RunStarts, err error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, at, cause, cause_data FROM events
		WHERE mission_id = ?1 AND to_state = 'playing' AND cause != 'player_active'
		AND id > COALESCE((SELECT MAX(id) FROM events WHERE mission_id = ?1 AND cause = 'resume_asked'), '')
		ORDER BY id DESC LIMIT ?2`, missionID.String(), maxRunStarts)
	if err != nil {
		return nil, &StoreError{Operation: "read run starts", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var event, at, tag, raw string
		if err := rows.Scan(&event, &at, &tag, &raw); err != nil {
			return nil, &StoreError{Operation: "read run starts", Err: err}
		}
		cause, err := decodeCause(tag, raw)
		if err != nil {
			return nil, &CorruptRowError{Table: "events", Row: event, Err: err}
		}
		observed, isObserved := cause.(Observed)
		if !isObserved {
			continue
		}
		when, err := parseTime(at)
		if err != nil {
			return nil, &CorruptRowError{Table: "events", Row: event, Err: err}
		}
		starts = append(starts, engine.RunStart{At: when, Cause: observed.Observation})
	}
	if err := rows.Err(); err != nil {
		return nil, &StoreError{Operation: "read run starts", Err: err}
	}
	return starts, nil
}
