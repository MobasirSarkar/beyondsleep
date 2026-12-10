package github

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

//sumtype:decl
type CIStatus interface{ isCIStatus() }

type CIPending struct{ Head repo.CommitSHA }

type CIFailed struct {
	Head   repo.CommitSHA
	Checks []FailedCheck
}

type CIPassed struct{ Head repo.CommitSHA }

func (CIPending) isCIStatus() {}
func (CIFailed) isCIStatus()  {}
func (CIPassed) isCIStatus()  {}

type FailedCheck struct {
	Name  string
	RunID RunID
}

//sumtype:decl
type RunID interface{ isRunID() }

type ActionsRun struct{ Number string }

type NoActionsRun struct{}

func (ActionsRun) isRunID()   {}
func (NoActionsRun) isRunID() {}

type UnknownCheckStateError struct {
	Check string
	State string
}

func (e *UnknownCheckStateError) Error() string {
	return fmt.Sprintf("github: check %q has unknown state %q", e.Check, e.State)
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

func (checkRunning) isCheckOutcome() {}
func (checkPassed) isCheckOutcome()  {}
func (checkFailed) isCheckOutcome()  {}

var actionsRunURL = regexp.MustCompile(`^https://github\.com/[^/]+/[^/]+/actions/runs/([0-9]{1,20})(/|$)`)

func ParseChecks(raw []byte) (CIStatus, error) {
	var view checksView
	if err := json.Unmarshal(raw, &view); err != nil {
		return nil, fmt.Errorf("github: read checks: %w", err)
	}
	head, err := repo.ParseCommitSHA(view.HeadRefOid)
	if err != nil {
		return nil, err
	}
	var counted tally
	if len(view.StatusCheckRollup) == 0 {
		counted.running++
	}
	for _, entry := range view.StatusCheckRollup {
		outcome, err := classify(entry)
		if err != nil {
			return nil, err
		}
		counted.add(entry, outcome)
	}
	return counted.status(head), nil
}

type tally struct {
	running int
	failed  []FailedCheck
}

func (t *tally) add(entry rollupEntry, outcome checkOutcome) {
	switch outcome.(type) {
	case checkRunning:
		t.running++
	case checkFailed:
		t.failed = append(t.failed, FailedCheck{Name: entry.displayName(), RunID: runIDFrom(entry.DetailsURL)})
	case checkPassed:
	}
}

func (t tally) status(head repo.CommitSHA) CIStatus {
	switch {
	case len(t.failed) > 0:
		return CIFailed{Head: head, Checks: t.failed}
	case t.running > 0:
		return CIPending{Head: head}
	}
	return CIPassed{Head: head}
}

func classify(entry rollupEntry) (checkOutcome, error) {
	switch entry.TypeName {
	case "CheckRun":
		return classifyCheckRun(entry)
	case "StatusContext":
		return classifyStatus(entry)
	}
	return nil, &UnknownCheckStateError{Check: entry.displayName(), State: "type " + entry.TypeName}
}

func classifyCheckRun(entry rollupEntry) (checkOutcome, error) {
	if entry.Status != "COMPLETED" {
		switch entry.Status {
		case "QUEUED", "IN_PROGRESS", "WAITING", "PENDING", "REQUESTED":
			return checkRunning{}, nil
		}
		return nil, &UnknownCheckStateError{Check: entry.displayName(), State: entry.Status}
	}
	switch entry.Conclusion {
	case "SUCCESS", "NEUTRAL", "SKIPPED":
		return checkPassed{}, nil
	case "FAILURE", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE", "STALE":
		return checkFailed{}, nil
	}
	return nil, &UnknownCheckStateError{Check: entry.displayName(), State: entry.Conclusion}
}

func classifyStatus(entry rollupEntry) (checkOutcome, error) {
	switch entry.State {
	case "SUCCESS":
		return checkPassed{}, nil
	case "PENDING", "EXPECTED":
		return checkRunning{}, nil
	case "FAILURE", "ERROR":
		return checkFailed{}, nil
	}
	return nil, &UnknownCheckStateError{Check: entry.displayName(), State: entry.State}
}

func (e rollupEntry) displayName() string {
	if e.Name != "" {
		return e.Name
	}
	return strings.TrimSpace(e.Context)
}

func runIDFrom(url string) RunID {
	match := actionsRunURL.FindStringSubmatch(url)
	if match == nil {
		return NoActionsRun{}
	}
	return ActionsRun{Number: match[1]}
}
