package serve

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

// FollowBranches records each push and merge to the branches in beyond.yaml.
// It runs beside the mission loop, so a slow GitHub never holds up a mission.
func (s *Server) FollowBranches(ctx context.Context) error {
	follower := s.newFollower()
	ticker := time.NewTicker(branchesEvery)
	defer ticker.Stop()
	for {
		s.checkBranches(ctx, follower)
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func parsePushed(raw Request) (socketRequest, error) {
	name, err := repo.ParseName(raw.Repo)
	if err != nil {
		return nil, err
	}
	branch, err := repo.ParseBranch(raw.Branch)
	if err != nil {
		return nil, err
	}
	commit, err := repo.ParseCommitSHA(raw.Commit)
	if err != nil {
		return nil, err
	}
	return pushedRequest{repo: name, branch: branch, commit: commit}, nil
}

// pushed takes a git hook's word for a repo GitHub does not have. Two sources
// for one branch could disagree for a moment and record moves back and forth.
func (s *Server) pushed(ctx context.Context, request pushedRequest) Response {
	_, inRepos := s.deps.Config.Repos[request.repo]
	_, inFollow := s.deps.Config.Follow[request.repo]
	if inRepos || inFollow {
		return failure("beyond serve reads " + request.repo.String() + " from GitHub itself")
	}
	head := sqlite.BranchHead{Repo: request.repo, Branch: request.branch, Commit: request.commit, Arrival: sqlite.ByPush{}, At: time.Now()}
	if err := s.deps.Store.Commit(ctx, sqlite.Batch{Heads: []sqlite.BranchHead{head}}); err != nil {
		s.deps.Logger.Error("record a reported push", "repo", request.repo.String(), "err", err)
		return failure("could not record the push")
	}
	return Response{Status: StatusOK, Message: "recorded " + request.repo.String() + " " + request.branch.String() + " at " + request.commit.String()}
}

func (s *Server) newFollower() *branchFollower {
	follower := &branchFollower{seen: map[repo.Name]sqlite.BranchHead{}}
	for _, target := range append(s.deps.Config.Repos.Sorted(), s.deps.Config.Follow.Sorted()...) {
		follower.requests = append(follower.requests, github.BranchRequest{Repo: target.Name, FullName: target.FullName, Base: target.Base})
	}
	return follower
}

func (s *Server) checkBranches(ctx context.Context, follower *branchFollower) {
	wait, cancel := context.WithTimeout(ctx, branchesWait)
	defer cancel()
	heads, err := s.deps.Branches.BranchHeads(wait, follower.requests)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		s.noteBranchProblem(follower, err.Error())
		return
	}
	now := time.Now()
	var moved []sqlite.BranchHead
	var problems []string
	for _, found := range heads {
		var head sqlite.BranchHead
		switch h := found.(type) {
		case github.HeadPushed:
			head = sqlite.BranchHead{Repo: h.Repo, Branch: h.Branch, Commit: h.Commit, Arrival: sqlite.ByPush{}, At: now}
		case github.HeadMerged:
			head = sqlite.BranchHead{Repo: h.Repo, Branch: h.Branch, Commit: h.Commit, Arrival: sqlite.ByMerge{PR: h.PR}, At: now}
		case github.HeadUnreadable:
			problems = append(problems, h.FullName.String()+": "+h.Reason)
			continue
		}
		if last, known := follower.seen[head.Repo]; !known || last.Branch != head.Branch || last.Commit != head.Commit {
			moved = append(moved, head)
		}
	}
	s.noteBranchProblem(follower, strings.Join(problems, "; "))
	if len(moved) == 0 {
		return
	}
	if err := s.deps.Store.Commit(ctx, sqlite.Batch{Heads: moved}); err != nil {
		if !errors.Is(err, context.Canceled) {
			s.deps.Logger.Error("record branch moves", "err", err)
		}
		return
	}
	for _, head := range moved {
		follower.seen[head.Repo] = head
	}
}

func (s *Server) noteBranchProblem(follower *branchFollower, problem string) {
	if problem == follower.problem {
		return
	}
	if problem == "" {
		s.deps.Logger.Info("reading every branch from GitHub again")
	} else {
		s.deps.Logger.Error("cannot read branches from GitHub", "err", problem)
	}
	follower.problem = problem
}
