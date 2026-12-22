package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func (ByPush) isArrival()  {}
func (ByMerge) isArrival() {}

func moveBranch(ctx context.Context, tx *sql.Tx, head BranchHead) error {
	last := ""
	err := tx.QueryRowContext(ctx, "SELECT to_commit FROM branch_moves WHERE repo = ? AND branch = ? ORDER BY id DESC LIMIT 1",
		head.Repo.String(), head.Branch.String()).Scan(&last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return &StoreError{Operation: "read branch", Err: err}
	}
	if last == head.Commit.String() {
		return nil
	}
	cause, pr := kindFound, int64(0)
	if last != "" {
		switch arrival := head.Arrival.(type) {
		case ByPush:
			cause = kindPush
		case ByMerge:
			cause, pr = kindMerge, arrival.PR.Int64()
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO branch_moves (id, repo, branch, at, cause, from_commit, to_commit, pr) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id.New[id.Event]().String(), head.Repo.String(), head.Branch.String(), formatTime(head.At), cause, last, head.Commit.String(), pr)
	if err != nil {
		return &StoreError{Operation: "move branch", Err: fmt.Errorf("%s %s: %w", head.Repo, head.Branch, err)}
	}
	return nil
}

func decodeBranchMove(row streamRow) (StreamFact, error) {
	name, err := repo.ParseName(row.subject)
	if err != nil {
		return nil, err
	}
	branch, err := repo.ParseBranch(row.branch)
	if err != nil {
		return nil, err
	}
	to, err := repo.ParseCommitSHA(row.to)
	if err != nil {
		return nil, err
	}
	if row.kind == kindFound {
		return BranchFound{Repo: name, Branch: branch, To: to}, nil
	}
	from, err := repo.ParseCommitSHA(row.from)
	if err != nil {
		return nil, err
	}
	if row.kind == kindPush {
		return BranchPushed{Repo: name, Branch: branch, From: from, To: to}, nil
	}
	pr, err := repo.ParsePRNumber(row.pr)
	if err != nil {
		return nil, err
	}
	return BranchMerged{Repo: name, Branch: branch, From: from, To: to, PR: pr}, nil
}
