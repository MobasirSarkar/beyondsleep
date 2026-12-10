package serve

import (
	"context"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sandbox"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

type Store interface {
	ActiveMissions(ctx context.Context) (sqlite.MissionList, error)
	BugReportForRun(ctx context.Context, run id.Run) (sqlite.BugReportLookup, error)
	Commit(ctx context.Context, batch sqlite.Batch) error
}

type Players interface {
	Run(ctx context.Context, invocation claude.Invocation, started func(sandbox.Namespace)) (claude.Result, error)
}

type CI interface {
	PullRequest(ctx context.Context, fullName repo.FullName, branch repo.Branch) (engine.PullRequest, error)
	Checks(ctx context.Context, fullName repo.FullName, pr repo.PRNumber) (github.CIStatus, error)
	FailedLog(ctx context.Context, fullName repo.FullName, run github.ActionsRun) (string, error)
	DefaultBranch(ctx context.Context, fullName repo.FullName) (repo.Branch, error)
}

type Worktrees interface {
	Prepare(ctx context.Context, request gitwork.WorktreeRequest) (gitwork.Worktree, error)
}
