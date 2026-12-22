package github

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

func (e *MultiplePullRequestsError) Error() string {
	return fmt.Sprintf("github: %s has more than one open pull request from %s", e.Repo, e.Branch)
}

func NewClient(binary string, env []string) *Client {
	return &Client{binary: binary, env: env}
}

func (c *Client) PullRequest(ctx context.Context, fullName repo.FullName, branch repo.Branch) (engine.PullRequest, error) {
	raw, err := c.gh(ctx, "pr", "list", "--repo", fullName.String(), "--head", branch.String(),
		"--state", "open", "--limit", "2", "--json", "number,headRefOid")
	if err != nil {
		return nil, err
	}
	return ParsePullRequests(raw, fullName, branch)
}

func (c *Client) Checks(ctx context.Context, fullName repo.FullName, pr repo.PRNumber) (CIStatus, error) {
	raw, err := c.gh(ctx, "pr", "view", pr.String(), "--repo", fullName.String(), "--json", "headRefOid,statusCheckRollup")
	if err != nil {
		return nil, err
	}
	return ParseChecks(raw)
}

func (c *Client) PRState(ctx context.Context, fullName repo.FullName, pr repo.PRNumber) (PRState, error) {
	raw, err := c.gh(ctx, "pr", "view", pr.String(), "--repo", fullName.String(), "--json", "state,headRefName,headRefOid")
	if err != nil {
		return nil, err
	}
	return ParsePRState(raw)
}

// Base is the branch a pull request merges into.
func (c *Client) Base(ctx context.Context, fullName repo.FullName, pr repo.PRNumber) (repo.Branch, error) {
	raw, err := c.gh(ctx, "pr", "view", pr.String(), "--repo", fullName.String(), "--json", "baseRefName")
	if err != nil {
		return repo.Branch{}, err
	}
	return ParseBase(raw)
}

func ParseBase(raw []byte) (repo.Branch, error) {
	var view struct {
		BaseRefName string `json:"baseRefName"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		return repo.Branch{}, fmt.Errorf("github: read pull request base: %w", err)
	}
	return repo.ParseBranch(view.BaseRefName)
}

func ParsePRState(raw []byte) (PRState, error) {
	var view struct {
		State       string `json:"state"`
		HeadRefName string `json:"headRefName"`
		HeadRefOid  string `json:"headRefOid"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		return nil, fmt.Errorf("github: read pull request: %w", err)
	}
	if view.State != "MERGED" {
		return PRNotMerged{State: strings.ToLower(view.State)}, nil
	}
	branch, err := repo.ParseBranch(view.HeadRefName)
	if err != nil {
		return nil, err
	}
	head, err := repo.ParseCommitSHA(view.HeadRefOid)
	if err != nil {
		return nil, err
	}
	return PRMerged{Branch: branch, Head: head}, nil
}

func (c *Client) FailedLog(ctx context.Context, fullName repo.FullName, run ActionsRun) (string, error) {
	raw, err := c.gh(ctx, "run", "view", run.Number, "--repo", fullName.String(), "--log-failed")
	return string(raw), err
}

func (c *Client) DefaultBranch(ctx context.Context, fullName repo.FullName) (repo.Branch, error) {
	raw, err := c.gh(ctx, "repo", "view", fullName.String(), "--json", "defaultBranchRef")
	if err != nil {
		return repo.Branch{}, err
	}
	var view struct {
		DefaultBranchRef struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		return repo.Branch{}, fmt.Errorf("github: read default branch: %w", err)
	}
	return repo.ParseBranch(view.DefaultBranchRef.Name)
}

func ParsePullRequests(raw []byte, fullName repo.FullName, branch repo.Branch) (engine.PullRequest, error) {
	var listed []struct {
		Number     int64  `json:"number"`
		HeadRefOid string `json:"headRefOid"`
	}
	if err := json.Unmarshal(raw, &listed); err != nil {
		return nil, fmt.Errorf("github: read pull requests: %w", err)
	}
	switch len(listed) {
	case 0:
		return engine.NoPullRequest{}, nil
	case 1:
		number, err := repo.ParsePRNumber(listed[0].Number)
		if err != nil {
			return nil, err
		}
		head, err := repo.ParseCommitSHA(listed[0].HeadRefOid)
		if err != nil {
			return nil, err
		}
		return engine.PullRequestOpened{PR: number, Head: head}, nil
	}
	return nil, &MultiplePullRequestsError{Repo: fullName, Branch: branch}
}

func (c *Client) gh(ctx context.Context, args ...string) ([]byte, error) {
	return proc.Output(ctx, proc.Request{Binary: c.binary, Args: args, Env: c.env})
}
