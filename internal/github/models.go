package github

import "github.com/MobasirSarkar/beyondsleep/internal/repo"

//sumtype:decl
type CIStatus interface{ isCIStatus() }

type CIPending struct{ Head repo.CommitSHA }

type CIFailed struct {
	Head   repo.CommitSHA
	Checks []FailedCheck
}

type CIPassed struct{ Head repo.CommitSHA }

type FailedCheck struct {
	Name  string
	RunID RunID
}

//sumtype:decl
type RunID interface{ isRunID() }

type ActionsRun struct{ Number string }

type NoActionsRun struct{}

type UnknownCheckStateError struct {
	Check string
	State string
}

type checksView struct {
	HeadRefOid        string        `json:"headRefOid"`
	StatusCheckRollup []rollupEntry `json:"statusCheckRollup"`
}

type rollupEntry struct {
	TypeName   string `json:"__typename"`
	Name       string `json:"name"`
	Context    string `json:"context"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
	DetailsURL string `json:"detailsUrl"`
}

//sumtype:decl
type checkOutcome interface{ isCheckOutcome() }

type checkRunning struct{}

type checkPassed struct{}

type checkFailed struct{}

type tally struct {
	running int
	failed  []FailedCheck
}

type Client struct {
	binary string
	env    []string
}

type MultiplePullRequestsError struct {
	Repo   repo.FullName
	Branch repo.Branch
}

//sumtype:decl
type PRState interface{ isPRState() }

type PRMerged struct {
	Branch repo.Branch
	Head   repo.CommitSHA
}

type PRNotMerged struct{ State string }

type BranchRequest struct {
	Repo     repo.Name
	FullName repo.FullName
	Base     repo.BaseBranch
}

//sumtype:decl
type BranchHead interface{ isBranchHead() }

type HeadPushed struct {
	Repo   repo.Name
	Branch repo.Branch
	Commit repo.CommitSHA
}

type HeadMerged struct {
	Repo   repo.Name
	Branch repo.Branch
	Commit repo.CommitSHA
	PR     repo.PRNumber
}

// HeadUnreadable is one repo's failure; the other repos in the same read still count.
type HeadUnreadable struct {
	FullName repo.FullName
	Reason   string
}

type BranchHeadsError struct {
	Reason string
	Err    error
}

type headsView struct {
	Data map[string]headRepo `json:"data"`
}

type headRepo struct {
	Ref struct {
		Name   string     `json:"name"`
		Target headCommit `json:"target"`
	} `json:"ref"`
}

type headCommit struct {
	Oid                    string `json:"oid"`
	AssociatedPullRequests struct {
		Nodes []struct {
			Number      int64 `json:"number"`
			MergeCommit struct {
				Oid string `json:"oid"`
			} `json:"mergeCommit"`
		} `json:"nodes"`
	} `json:"associatedPullRequests"`
}
