package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func applyBatch(ctx context.Context, tx *sql.Tx, batch Batch) error {
	for _, item := range batch.NewMissions {
		if err := insertMission(ctx, tx, item); err != nil {
			return err
		}
	}
	for _, item := range batch.Changes {
		if err := changeState(ctx, tx, item); err != nil {
			return err
		}
	}
	for _, item := range batch.RunEnds {
		if err := endRun(ctx, tx, item); err != nil {
			return err
		}
	}
	for _, item := range batch.RunStarts {
		if err := startRun(ctx, tx, item); err != nil {
			return err
		}
	}
	for _, item := range batch.BugReports {
		if err := insertBugReport(ctx, tx, item); err != nil {
			return err
		}
	}
	for _, item := range batch.NewBudgets {
		if err := setBudget(ctx, tx, item); err != nil {
			return err
		}
	}
	for _, item := range batch.Deadlines {
		if err := setDeadline(ctx, tx, item); err != nil {
			return err
		}
	}
	for _, item := range batch.Rests {
		if err := restAccount(ctx, tx, item); err != nil {
			return err
		}
	}
	return nil
}

func setDeadline(ctx context.Context, tx *sql.Tx, item NewDeadline) error {
	result, err := tx.ExecContext(ctx, "UPDATE missions SET deadline = ? WHERE id = ?", formatTime(item.Deadline.Time()), item.Mission.String())
	if err != nil {
		return &StoreError{Operation: "set deadline", Err: err}
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &StoreError{Operation: "set deadline", Err: errors.Join(err, &NotFoundError{What: "mission " + item.Mission.String()})}
	}
	return nil
}

// A later rest wins, so two runs that hit one limit keep its real end.
func restAccount(ctx context.Context, tx *sql.Tx, item account.Rest) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO account_rests (account, until) VALUES (?, ?)
		ON CONFLICT (account) DO UPDATE SET until = MAX(until, excluded.until)`, item.Account.String(), formatTime(item.Until))
	if err != nil {
		return &StoreError{Operation: "rest account", Err: err}
	}
	return nil
}

func setBudget(ctx context.Context, tx *sql.Tx, item NewBudget) error {
	result, err := tx.ExecContext(ctx, "UPDATE missions SET budget = ? WHERE id = ?", item.Budget.String(), item.Mission.String())
	if err != nil {
		return &StoreError{Operation: "set budget", Err: err}
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &StoreError{Operation: "set budget", Err: errors.Join(err, &NotFoundError{What: "mission " + item.Mission.String()})}
	}
	return nil
}

func insertMission(ctx context.Context, tx *sql.Tx, item NewMission) error {
	columns, err := encodeMission(item.File)
	if err != nil {
		return err
	}
	tag, data, err := encodeState(engine.Queued{Since: item.At})
	if err != nil {
		return err
	}
	at := formatTime(item.At)
	_, err = tx.ExecContext(ctx, `INSERT INTO missions
		(id, slug, repo, base, title, why, done_when, context, extra, deadline, budget, pace, bosses, lives_start, lives_left, state, state_data, version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		item.ID.String(), columns.slug, columns.repo, columns.base, columns.title, columns.why, columns.doneWhen,
		columns.context, columns.extra, columns.deadline, columns.budget, columns.pace, columns.bosses,
		item.File.Lives.Int64(), item.File.Lives.Int64(), tag, data, at, at)
	if err != nil {
		return &StoreError{Operation: "insert mission " + columns.slug, Err: err}
	}
	return insertEvent(ctx, tx, eventRow{mission: item.ID, at: item.At, from: "new", to: tag, lives: item.File.Lives.Int64(), stateData: data, cause: causeQueued, causeData: "{}"})
}

func changeState(ctx context.Context, tx *sql.Tx, item Change) error {
	var from string
	err := tx.QueryRowContext(ctx, "SELECT state FROM missions WHERE id = ?", item.Mission.String()).Scan(&from)
	if err != nil {
		return &StoreError{Operation: "read state", Err: err}
	}
	tag, data, err := encodeState(item.State)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE missions
		SET state = ?, state_data = ?, lives_left = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND version = ?`,
		tag, data, item.LivesLeft.Int64(), formatTime(item.At), item.Mission.String(), item.Expected.number)
	if err != nil {
		return &StoreError{Operation: "change state", Err: err}
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return &StoreError{Operation: "change state", Err: err}
	}
	if changed != 1 {
		return &VersionConflictError{Mission: item.Mission, Expected: item.Expected}
	}
	cause, causeJSON, err := encodeCause(item.Cause)
	if err != nil {
		return err
	}
	return insertEvent(ctx, tx, eventRow{mission: item.Mission, at: item.At, from: from, to: tag, lives: item.LivesLeft.Int64(), stateData: data, cause: cause, causeData: causeJSON})
}

func startRun(ctx context.Context, tx *sql.Tx, item RunStart) error {
	kind, err := encodeRunKind(item.Kind)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO open_runs (mission_id, run_id, session_id, kind, started_at, slot) VALUES (?, ?, ?, ?, ?, ?)`,
		item.Mission.String(), item.Run.String(), item.Session.String(), kind, formatTime(item.At), item.Slot.Int64())
	if err != nil {
		return &StoreError{Operation: "start run", Err: err}
	}
	return nil
}

func endRun(ctx context.Context, tx *sql.Tx, item RunEnd) error {
	exit, err := encodeExit(item.Exit)
	if err != nil {
		return err
	}
	cost, err := encodeCost(item.Cost)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO finished_runs (run_id, mission_id, session_id, kind, started_at, ended_at, exit, cost, slot)
		SELECT run_id, mission_id, session_id, kind, started_at, ?, ?, ?, slot FROM open_runs WHERE mission_id = ?`,
		formatTime(item.At), exit, cost, item.Mission.String())
	if err != nil {
		return &StoreError{Operation: "end run", Err: err}
	}
	moved, err := result.RowsAffected()
	if err != nil {
		return &StoreError{Operation: "end run", Err: err}
	}
	if moved != 1 {
		return &NotFoundError{What: "open run for mission " + item.Mission.String()}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM open_runs WHERE mission_id = ?", item.Mission.String()); err != nil {
		return &StoreError{Operation: "end run", Err: err}
	}
	return nil
}

func insertBugReport(ctx context.Context, tx *sql.Tx, item BugReport) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO bug_reports (id, mission_id, run_id, body, at) VALUES (?, ?, ?, ?, ?) ON CONFLICT (run_id) DO NOTHING`,
		item.ID.String(), item.Mission.String(), item.Run.String(), item.Body.String(), formatTime(item.At))
	if err != nil {
		return &StoreError{Operation: "insert bug report", Err: err}
	}
	return nil
}

func insertEvent(ctx context.Context, tx *sql.Tx, row eventRow) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO events (id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id.New[id.Event]().String(), row.mission.String(), formatTime(row.at), row.from, row.to, row.lives, row.stateData, row.cause, row.causeData)
	if err != nil {
		return &StoreError{Operation: "insert event", Err: fmt.Errorf("%s to %s: %w", row.from, row.to, err)}
	}
	return nil
}
