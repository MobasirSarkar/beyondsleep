package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

type Reader struct{ db *sql.DB }

const missionColumnsSQL = `m.id, m.slug, m.repo, m.base, m.title, m.why, m.done_when, m.context, m.extra,
	m.deadline, m.budget, m.pace, m.bosses, m.lives_start, m.lives_left, m.state, m.state_data, m.version,
	COALESCE(r.run_id, ''), COALESCE(r.session_id, ''), COALESCE(r.kind, ''), COALESCE(r.started_at, '')`

const missionFromSQL = ` FROM missions m LEFT JOIN open_runs r ON r.mission_id = m.id`

func (r *Reader) ActiveMissions(ctx context.Context) (missions []Mission, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+missionColumnsSQL+missionFromSQL+
		" WHERE m.state IN ('queued', 'playing', 'waiting_ci', 'checkpoint') ORDER BY m.id")
	if err != nil {
		return nil, &StoreError{Operation: "list active missions", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		found, err := scanMission(rows)
		if err != nil {
			return nil, err
		}
		missions = append(missions, found)
	}
	if err := rows.Err(); err != nil {
		return nil, &StoreError{Operation: "list active missions", Err: err}
	}
	return missions, nil
}

func (r *Reader) MissionBySlug(ctx context.Context, slug mission.Slug) (Mission, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+missionColumnsSQL+missionFromSQL+" WHERE m.slug = ?", slug.String())
	found, err := scanMission(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Mission{}, &NotFoundError{What: "mission " + slug.String()}
	}
	return found, err
}

type scanner interface {
	Scan(dest ...any) error
}

type missionRow struct {
	id, stateTag, stateData                 string
	runID, sessionID, runKind, runStartedAt string
	livesStart, livesLeft, version          int64
	columns                                 missionColumns
}

func scanMission(source scanner) (Mission, error) {
	var row missionRow
	c := &row.columns
	err := source.Scan(&row.id, &c.slug, &c.repo, &c.base, &c.title, &c.why, &c.doneWhen, &c.context, &c.extra,
		&c.deadline, &c.budget, &c.pace, &c.bosses, &row.livesStart, &row.livesLeft, &row.stateTag, &row.stateData, &row.version,
		&row.runID, &row.sessionID, &row.runKind, &row.runStartedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Mission{}, err
	}
	if err != nil {
		return Mission{}, &StoreError{Operation: "read mission", Err: err}
	}
	found, err := decodeMissionRow(row)
	if err != nil {
		return Mission{}, &CorruptRowError{Table: "missions", Err: err}
	}
	return found, nil
}

func decodeMissionRow(row missionRow) (Mission, error) {
	missionID, err := id.Parse[id.Mission](row.id)
	if err != nil {
		return Mission{}, err
	}
	livesStart, err := mission.ParseLives(row.livesStart)
	if err != nil {
		return Mission{}, err
	}
	livesLeft, err := mission.ParseLives(row.livesLeft)
	if err != nil {
		return Mission{}, err
	}
	file, err := decodeMission(row.columns, livesStart)
	if err != nil {
		return Mission{}, err
	}
	state, err := decodeState(row.stateTag, row.stateData)
	if err != nil {
		return Mission{}, err
	}
	run, err := decodeOpenRun(row)
	if err != nil {
		return Mission{}, err
	}
	return Mission{ID: missionID, File: file, State: state, LivesLeft: livesLeft, Version: Version{number: row.version}, Run: run}, nil
}

func decodeOpenRun(row missionRow) (Run, error) {
	if row.runID == "" {
		return NoOpenRun{}, nil
	}
	run, err := id.Parse[id.Run](row.runID)
	if err != nil {
		return nil, err
	}
	session, err := id.Parse[id.Session](row.sessionID)
	if err != nil {
		return nil, err
	}
	kind, err := decodeRunKind(row.runKind)
	if err != nil {
		return nil, err
	}
	started, err := parseTime(row.runStartedAt)
	if err != nil {
		return nil, err
	}
	return OpenRun{Run: run, Session: session, Kind: kind, Started: started}, nil
}
