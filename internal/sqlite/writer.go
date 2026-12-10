package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type Writer struct {
	db       *sql.DB
	requests chan commitRequest
}

type commitRequest struct {
	batch Batch
	reply chan error
}

const (
	pendingCommits = 64
	maxGroupSize   = 32
)

func newWriter(db *sql.DB) *Writer {
	return &Writer{db: db, requests: make(chan commitRequest, pendingCommits)}
}

func (w *Writer) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return w.drain(context.WithoutCancel(ctx))
		case first := <-w.requests:
			w.commitGroup(ctx, w.gather(first))
		}
	}
}

func (w *Writer) Commit(ctx context.Context, batch Batch) error {
	request := commitRequest{batch: batch, reply: make(chan error, 1)}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case w.requests <- request:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-request.reply:
		return err
	}
}

func (w *Writer) gather(first commitRequest) []commitRequest {
	group := []commitRequest{first}
	for len(group) < maxGroupSize {
		select {
		case next := <-w.requests:
			group = append(group, next)
		default:
			return group
		}
	}
	return group
}

func (w *Writer) drain(ctx context.Context) error {
	for {
		select {
		case next := <-w.requests:
			w.commitGroup(ctx, w.gather(next))
		default:
			return nil
		}
	}
}

func (w *Writer) commitGroup(ctx context.Context, group []commitRequest) {
	results, err := w.applyGroup(ctx, group)
	for index, request := range group {
		request.reply <- errors.Join(err, results[index])
	}
}

func (w *Writer) applyGroup(ctx context.Context, group []commitRequest) ([]error, error) {
	results := make([]error, len(group))
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return results, &StoreError{Operation: "begin", Err: err}
	}
	for index, request := range group {
		results[index] = applyInSavepoint(ctx, tx, index, request.batch)
	}
	if err := tx.Commit(); err != nil {
		return results, &StoreError{Operation: "commit", Err: err}
	}
	return results, nil
}

func applyInSavepoint(ctx context.Context, tx *sql.Tx, index int, batch Batch) error {
	name := fmt.Sprintf("batch_%d", index)
	if _, err := tx.ExecContext(ctx, "SAVEPOINT "+name); err != nil {
		return &StoreError{Operation: "savepoint", Err: err}
	}
	if err := applyBatch(ctx, tx, batch); err != nil {
		_, rollbackErr := tx.ExecContext(ctx, "ROLLBACK TO "+name)
		_, releaseErr := tx.ExecContext(ctx, "RELEASE "+name)
		return errors.Join(err, rollbackErr, releaseErr)
	}
	if _, err := tx.ExecContext(ctx, "RELEASE "+name); err != nil {
		return &StoreError{Operation: "release savepoint", Err: err}
	}
	return nil
}
