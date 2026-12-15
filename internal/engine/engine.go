package engine

import (
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

func Decide(in Input) (Decision, error) {
	if asked, isAsked := in.Observation.(ResumeAsked); isAsked {
		return resume(asked, in)
	}
	if asked, isAsked := in.Observation.(DoneAsked); isAsked {
		return done(asked, in)
	}
	if asked, isAsked := in.Observation.(CloseAsked); isAsked {
		return closeMission(asked, in)
	}
	switch in.Deadline.Check(in.Now).(type) {
	case mission.DeadlineMissing:
		return Decision{}, &MissingDeadlineError{State: in.State}
	case mission.DeadlinePassed:
		return stopAtDeadline(in)
	case mission.DeadlineAhead:
		return decideByState(in)
	}
	return Decision{}, &UnknownStateError{State: in.State}
}

func stopAtDeadline(in Input) (Decision, error) {
	stuck := Stuck{Reason: StuckDeadline{At: in.Now}}
	switch state := in.State.(type) {
	case Queued, WaitingCI, Resting:
		return move(in, stuck), nil
	case Playing:
		return move(in, stuck, StopPlayer{Session: state.Session}), nil
	case Checkpoint:
		return move(in, stuck, StopCheckpoint{}), nil
	case Won, Failed, Stuck, Closed:
		return stay(in), nil
	}
	return Decision{}, &UnknownStateError{State: in.State}
}

func decideByState(in Input) (Decision, error) {
	decision, err := decideState(in)
	if err != nil || !startsRun(decision) || !budgetSpent(in) {
		return decision, err
	}
	return move(in, Stuck{Reason: StuckBudgetSpent{}}), nil
}

func startsRun(decision Decision) bool {
	for _, action := range decision.Actions {
		switch action.(type) {
		case StartPlayer, ResumePlayer, StartCheckpoint:
			return true
		case StopPlayer, StopCheckpoint:
		}
	}
	return false
}

func budgetSpent(in Input) bool {
	return in.Left.Cents() < minRunCents
}

func decideState(in Input) (Decision, error) {
	switch state := in.State.(type) {
	case Queued:
		return decideQueued(in)
	case Playing:
		return decidePlaying(state, in)
	case WaitingCI:
		return decideWaitingCI(state, in)
	case Checkpoint:
		return decideCheckpoint(state, in)
	case Resting:
		return decideResting(state, in)
	case Won, Failed, Stuck, Closed:
		return Decision{}, unexpected(in)
	}
	return Decision{}, &UnknownStateError{State: in.State}
}

func decideQueued(in Input) (Decision, error) {
	switch observed := in.Observation.(type) {
	case SlotOpen:
		playing := Playing{Session: observed.Session, Since: in.Now}
		return move(in, playing, StartPlayer{Session: observed.Session}), nil
	case SlotsFull:
		return stay(in), nil
	case PlayerActive, PlayerExited, PlayerLost, CIPending, CIRed, CIGreen, CheckpointActive, CheckpointPassed, CheckpointFailed, CheckpointLost, ResumeAsked, DoneAsked, CloseAsked, RestOver, StillResting:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

func decidePlaying(state Playing, in Input) (Decision, error) {
	switch observed := in.Observation.(type) {
	case PlayerActive:
		return stay(in), nil
	case PlayerExited:
		return afterPlayerExited(state, observed, in)
	case PlayerLost:
		resume := ResumePlayer{Session: state.Session, Message: EngineRestarted{}}
		return move(in, Playing{Session: state.Session, Since: in.Now}, resume), nil
	case SlotOpen, SlotsFull, CIPending, CIRed, CIGreen, CheckpointActive, CheckpointPassed, CheckpointFailed, CheckpointLost, ResumeAsked, DoneAsked, CloseAsked, RestOver, StillResting:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

func afterPlayerExited(state Playing, exited PlayerExited, in Input) (Decision, error) {
	switch outcome := exited.Outcome.(type) {
	case Finished:
		return afterPlayerFinished(state, exited.PullRequest, in)
	case Crashed:
		return move(in, Stuck{Reason: StuckCrashed{}}), nil
	case BudgetSpent:
		return move(in, Stuck{Reason: StuckBudgetSpent{}}), nil
	case BugReported:
		return move(in, Stuck{Reason: StuckBugReported{Request: outcome.Request}}), nil
	case UsageLimited:
		return move(in, Resting{Session: state.Session, Until: outcome.Until}, StopPlayer{Session: state.Session}), nil
	}
	return Decision{}, unexpected(in)
}

func afterPlayerFinished(state Playing, pullRequest PullRequest, in Input) (Decision, error) {
	switch opened := pullRequest.(type) {
	case PullRequestOpened:
		return move(in, WaitingCI{Session: state.Session, PR: opened.PR, Head: opened.Head}), nil
	case NoPullRequest:
		return move(in, Stuck{Reason: StuckNoPullRequest{}}), nil
	}
	return Decision{}, unexpected(in)
}

func decideWaitingCI(state WaitingCI, in Input) (Decision, error) {
	switch observed := in.Observation.(type) {
	case CIPending:
		return stay(in), nil
	case CIRed:
		resume := ResumePlayer{Session: state.Session, Message: CIFailed{Log: observed.Log}}
		return move(in, Playing{Session: state.Session, Since: in.Now}, resume), nil
	case CIGreen:
		checkpoint := Checkpoint{Session: state.Session, PR: state.PR, Head: observed.Head}
		return move(in, checkpoint, StartCheckpoint{PR: state.PR, Head: observed.Head}), nil
	case SlotOpen, SlotsFull, PlayerActive, PlayerExited, PlayerLost, CheckpointActive, CheckpointPassed, CheckpointFailed, CheckpointLost, ResumeAsked, DoneAsked, CloseAsked, RestOver, StillResting:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

func decideCheckpoint(state Checkpoint, in Input) (Decision, error) {
	switch observed := in.Observation.(type) {
	case CheckpointActive:
		return stay(in), nil
	case CheckpointPassed:
		return move(in, Won{PR: state.PR, Head: state.Head}), nil
	case CheckpointFailed:
		return afterCheckpointFailed(state, observed, in)
	case CheckpointLost:
		return move(in, state, StartCheckpoint{PR: state.PR, Head: state.Head}), nil
	case CIPending:
		return backToCI(state, state.Head, in), nil
	case CIRed:
		return backToCI(state, observed.Head, in), nil
	case CIGreen:
		if observed.Head == state.Head {
			return stay(in), nil
		}
		return backToCI(state, observed.Head, in), nil
	case SlotOpen, SlotsFull, PlayerActive, PlayerExited, PlayerLost, ResumeAsked, DoneAsked, CloseAsked, RestOver, StillResting:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

// Waiting for usage costs nothing and is nobody's fault, so it uses no life.
func decideResting(state Resting, in Input) (Decision, error) {
	switch in.Observation.(type) {
	case RestOver:
		resume := ResumePlayer{Session: state.Session, Message: UsageRestored{}}
		return move(in, Playing{Session: state.Session, Since: in.Now}, resume), nil
	case StillResting:
		return stay(in), nil
	case SlotOpen, SlotsFull, PlayerActive, PlayerExited, PlayerLost, CIPending, CIRed, CIGreen, CheckpointActive, CheckpointPassed, CheckpointFailed, CheckpointLost, ResumeAsked, DoneAsked, CloseAsked:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

// A verdict counts only for a head that is green, so a push or a late CI run
// during the check sends the mission back to wait for CI, without using a life.
func backToCI(state Checkpoint, head repo.CommitSHA, in Input) Decision {
	return move(in, WaitingCI{Session: state.Session, PR: state.PR, Head: head}, StopCheckpoint{})
}

func afterCheckpointFailed(state Checkpoint, failed CheckpointFailed, in Input) (Decision, error) {
	switch use := in.Lives.Use().(type) {
	case mission.LivesLeft:
		resume := ResumePlayer{Session: state.Session, Message: CheckpointUnmet{Unmet: failed.Goals.Unmet()}}
		decision := move(in, Playing{Session: state.Session, Since: in.Now}, resume)
		decision.Lives = use.Lives
		return decision, nil
	case mission.OutOfLives:
		return move(in, Failed{PR: state.PR, Unmet: failed.Goals.Unmet()}), nil
	}
	return Decision{}, unexpected(in)
}

// The owner's resume is a decision, not a retry, so it spends no life. Lives
// count only the checkpoint's own retries. A passed deadline needs a new one.
func resume(asked ResumeAsked, in Input) (Decision, error) {
	message, err := resumeMessage(asked, in.State)
	if err != nil {
		return Decision{}, err
	}
	switch in.Deadline.Check(in.Now).(type) {
	case mission.DeadlineMissing:
		return Decision{}, &MissingDeadlineError{State: in.State}
	case mission.DeadlinePassed:
		return Decision{}, &NotResumableError{Why: "the deadline has passed; set a new one with --by"}
	case mission.DeadlineAhead:
	}
	if budgetSpent(in) {
		return Decision{}, &NotResumableError{Why: "the mission's budget is spent; raise it with --budget"}
	}
	return move(in, Playing{Session: asked.Session, Since: in.Now}, ResumePlayer{Session: asked.Session, Message: message}), nil
}

func resumeMessage(asked ResumeAsked, state State) (ResumeMessage, error) {
	switch s := state.(type) {
	case Stuck, Resting:
		return SetupFixed{Note: asked.Note}, nil
	case Failed:
		return RetryUnmet{Note: asked.Note, Unmet: s.Unmet}, nil
	case Queued, Playing, WaitingCI, Checkpoint, Won, Closed:
	}
	return nil, &NotResumableError{Why: "only a stuck, resting or failed mission can resume"}
}

// The owner's word ends the mission whatever its deadline, lives or budget.
func done(asked DoneAsked, in Input) (Decision, error) {
	won := Won{PR: asked.PR, Head: asked.Head}
	switch in.State.(type) {
	case Won, Closed:
		return Decision{}, &NotDoneError{Why: "the mission has already ended"}
	case Queued, Playing, WaitingCI, Checkpoint, Resting, Stuck, Failed:
	}
	return end(in, won)
}

// The owner closes a mission at any point before it ends, with or without a
// pull request. A won mission closes too: its pull request may never merge.
func closeMission(asked CloseAsked, in Input) (Decision, error) {
	if _, closed := in.State.(Closed); closed {
		return Decision{}, &NotDoneError{Why: "the mission is already closed"}
	}
	return end(in, Closed{Note: asked.Note})
}

func end(in Input, final State) (Decision, error) {
	switch state := in.State.(type) {
	case Queued, WaitingCI, Resting, Stuck, Failed, Won, Closed:
		return move(in, final), nil
	case Playing:
		return move(in, final, StopPlayer{Session: state.Session}), nil
	case Checkpoint:
		return move(in, final, StopCheckpoint{}), nil
	}
	return Decision{}, &UnknownStateError{State: in.State}
}

func move(in Input, next State, actions ...Action) Decision {
	return Decision{State: next, Lives: in.Lives, Actions: actions}
}

func stay(in Input) Decision {
	return Decision{State: in.State, Lives: in.Lives}
}

func unexpected(in Input) error {
	return &UnexpectedObservationError{State: in.State, Observation: in.Observation}
}
