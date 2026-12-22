package github

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

const headFragment = `fragment head on Ref{name target{oid ... on Commit{associatedPullRequests(first:5){nodes{number mergeCommit{oid}}}}}}`

func (HeadPushed) isBranchHead()     {}
func (HeadMerged) isBranchHead()     {}
func (HeadUnreadable) isBranchHead() {}

func (e *BranchHeadsError) Error() string {
	return "github: read branch heads: " + e.Reason
}

func (e *BranchHeadsError) Unwrap() error {
	return e.Err
}

// BranchHeads reads every repo's branch in one call, which costs one point of
// GitHub's hourly limit however many repos there are.
func (c *Client) BranchHeads(ctx context.Context, requests []BranchRequest) ([]BranchHead, error) {
	raw, err := c.gh(ctx, headsArgs(requests)...)
	if err == nil {
		return ParseBranchHeads(raw, requests)
	}
	failed, isExit := errors.AsType[*proc.ExitError](err)
	if !isExit {
		return nil, &BranchHeadsError{Reason: err.Error(), Err: err}
	}
	// gh exits 1 when any repo is missing, and still prints the others.
	if heads, parseErr := ParseBranchHeads(failed.Stdout, requests); parseErr == nil {
		return heads, nil
	}
	reason := failed.Stderr
	if reason == "" {
		reason = failed.Err.Error()
	}
	return nil, &BranchHeadsError{Reason: reason, Err: err}
}

func ParseBranchHeads(raw []byte, requests []BranchRequest) ([]BranchHead, error) {
	var view headsView
	if err := json.Unmarshal(raw, &view); err != nil {
		return nil, &BranchHeadsError{Reason: "unreadable answer", Err: err}
	}
	if view.Data == nil {
		return nil, &BranchHeadsError{Reason: "the answer has no data"}
	}
	heads := make([]BranchHead, 0, len(requests))
	for index, request := range requests {
		head, err := parseHead(view.Data[repoAlias(index)], request)
		if err != nil {
			head = HeadUnreadable{FullName: request.FullName, Reason: err.Error()}
		}
		heads = append(heads, head)
	}
	return heads, nil
}

func headsArgs(requests []BranchRequest) []string {
	var variables, fields []string
	var values []string
	for index, request := range requests {
		owner, name, ref := fmt.Sprintf("o%d", index), fmt.Sprintf("n%d", index), fmt.Sprintf("b%d", index)
		variables = append(variables, "$"+owner+":String!", "$"+name+":String!")
		values = append(values, "-f", owner+"="+request.FullName.Owner(), "-f", name+"="+request.FullName.Name())
		selected := "ref:defaultBranchRef"
		if named, isNamed := request.Base.(repo.NamedBranch); isNamed {
			variables = append(variables, "$"+ref+":String!")
			values = append(values, "-f", ref+"=refs/heads/"+named.Branch.String())
			selected = "ref(qualifiedName:$" + ref + ")"
		}
		fields = append(fields, repoAlias(index)+":repository(owner:$"+owner+",name:$"+name+"){"+selected+"{...head}}")
	}
	query := "query(" + strings.Join(variables, ",") + "){" + strings.Join(fields, " ") + "} " + headFragment
	return append([]string{"api", "graphql", "-f", "query=" + query}, values...)
}

func repoAlias(index int) string {
	return fmt.Sprintf("r%d", index)
}

func parseHead(found headRepo, request BranchRequest) (BranchHead, error) {
	if found.Ref.Name == "" {
		return nil, errors.New("GitHub shows no such repo or branch to this login")
	}
	branch, err := repo.ParseBranch(found.Ref.Name)
	if err != nil {
		return nil, err
	}
	commit, err := repo.ParseCommitSHA(found.Ref.Target.Oid)
	if err != nil {
		return nil, err
	}
	for _, pull := range found.Ref.Target.AssociatedPullRequests.Nodes {
		if pull.MergeCommit.Oid != commit.String() {
			continue
		}
		number, err := repo.ParsePRNumber(pull.Number)
		if err != nil {
			return nil, err
		}
		return HeadMerged{Repo: request.Repo, Branch: branch, Commit: commit, PR: number}, nil
	}
	return HeadPushed{Repo: request.Repo, Branch: branch, Commit: commit}, nil
}
