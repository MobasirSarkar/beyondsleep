package engine

import (
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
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
	case Waiting:
		return move(in, stuck, StopPlayer{Session: state.Session}), nil
	case Won, Stuck, Closed:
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
		case StartPlayer, ResumePlayer:
			return true
		case StopPlayer:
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
	case Waiting:
		return decideWaiting(state, in)
	case WaitingCI:
		return decideWaitingCI(state, in)
	case Resting:
		return decideResting(state, in)
	case Won, Stuck, Closed:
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
	case PlayerActive, PlayerWaiting, PlayerExited, PlayerLost, CIPending, CIRed, CIGreen, ResumeAsked, DoneAsked, CloseAsked, RestOver, StillResting, ParentOpen, ParentMerged:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

func decidePlaying(state Playing, in Input) (Decision, error) {
	switch observed := in.Observation.(type) {
	case PlayerActive:
		return stay(in), nil
	case PlayerWaiting:
		return move(in, Waiting{Session: state.Session, Since: in.Now, Work: observed.Work}), nil
	case PlayerExited:
		return afterPlayerExited(state.Session, observed, in)
	case PlayerLost:
		return resumeLost(state.Session, in), nil
	case SlotOpen, SlotsFull, CIPending, CIRed, CIGreen, ResumeAsked, DoneAsked, CloseAsked, RestOver, StillResting, ParentOpen, ParentMerged:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

// Claude wakes the player by itself, so waking starts no run.
func decideWaiting(state Waiting, in Input) (Decision, error) {
	switch observed := in.Observation.(type) {
	case PlayerWaiting:
		return stay(in), nil
	case PlayerActive:
		return move(in, Playing{Session: state.Session, Since: in.Now}), nil
	case PlayerExited:
		return afterPlayerExited(state.Session, observed, in)
	case PlayerLost:
		return resumeLost(state.Session, in), nil
	case SlotOpen, SlotsFull, CIPending, CIRed, CIGreen, ResumeAsked, DoneAsked, CloseAsked, RestOver, StillResting, ParentOpen, ParentMerged:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

func resumeLost(session id.Session, in Input) Decision {
	return move(in, Playing{Session: session, Since: in.Now}, ResumePlayer{Session: session, Message: EngineRestarted{}})
}

func afterPlayerExited(session id.Session, exited PlayerExited, in Input) (Decision, error) {
	switch outcome := exited.Outcome.(type) {
	case Finished:
		return afterPlayerFinished(session, exited.PullRequest, in)
	case Crashed:
		return move(in, Stuck{Reason: StuckCrashed{}}), nil
	case BudgetSpent:
		return move(in, Stuck{Reason: StuckBudgetSpent{}}), nil
	case BugReported:
		return move(in, Stuck{Reason: StuckBugReported{Request: outcome.Request}}), nil
	case UsageLimited:
		return move(in, Resting{Session: session, Until: outcome.Until}, StopPlayer{Session: session}), nil
	}
	return Decision{}, unexpected(in)
}

func afterPlayerFinished(session id.Session, pullRequest PullRequest, in Input) (Decision, error) {
	switch opened := pullRequest.(type) {
	case PullRequestOpened:
		return move(in, WaitingCI{Session: session, PR: opened.PR, Head: opened.Head}), nil
	case NoPullRequest:
		if alreadyAsked(in.Starts) {
			return move(in, Stuck{Reason: StuckNoPullRequest{}}), nil
		}
		return move(in, Playing{Session: session, Since: in.Now}, ResumePlayer{Session: session, Message: PullRequestMissing{}}), nil
	}
	return Decision{}, unexpected(in)
}

// alreadyAsked says the run that just ended was itself started by a turn that
// ended without a pull request.
func alreadyAsked(starts RunStarts) bool {
	if len(starts) == 0 {
		return false
	}
	_, asked := starts[0].Cause.(PlayerExited)
	return asked
}

func decideWaitingCI(state WaitingCI, in Input) (Decision, error) {
	switch observed := in.Observation.(type) {
	case CIPending:
		return stay(in), nil
	case CIRed:
		if leftRed(state, observed, in.LastRed) {
			return move(in, Stuck{Reason: StuckStillRed{Head: observed.Head}}), nil
		}
		resume := ResumePlayer{Session: state.Session, Message: CIFailed{Log: observed.Log}}
		return move(in, Playing{Session: state.Session, Since: in.Now}, resume), nil
	case CIGreen:
		return move(in, Won{PR: state.PR, Head: observed.Head}), nil
	case ParentOpen:
		return stay(in), nil
	case ParentMerged:
		resume := ResumePlayer{Session: state.Session, Message: Restack{PR: state.PR, Parent: observed.Parent, Head: observed.Head, Onto: observed.Onto}}
		return move(in, Playing{Session: state.Session, Since: in.Now}, resume), nil
	case SlotOpen, SlotsFull, PlayerActive, PlayerWaiting, PlayerExited, PlayerLost, ResumeAsked, DoneAsked, CloseAsked, RestOver, StillResting:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

// leftRed says the player already had this red commit and pushed nothing since.
// GitHub can show the old head for a moment after a push, so the head the
// player left has to match too.
func leftRed(state WaitingCI, red CIRed, last LastRed) bool {
	switch seen := last.(type) {
	case RedAt:
		return seen.Head == red.Head && state.Head == red.Head
	case NeverRed:
	}
	return false
}

func decideResting(state Resting, in Input) (Decision, error) {
	switch in.Observation.(type) {
	case RestOver:
		resume := ResumePlayer{Session: state.Session, Message: UsageRestored{}}
		return move(in, Playing{Session: state.Session, Since: in.Now}, resume), nil
	case StillResting:
		return stay(in), nil
	case SlotOpen, SlotsFull, PlayerActive, PlayerWaiting, PlayerExited, PlayerLost, CIPending, CIRed, CIGreen, ResumeAsked, DoneAsked, CloseAsked, ParentOpen, ParentMerged:
		return Decision{}, unexpected(in)
	}
	return Decision{}, unexpected(in)
}

// A passed deadline needs a new one before the owner's resume.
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
	switch state.(type) {
	case Stuck, Resting:
		return SetupFixed{Note: asked.Note}, nil
	case Queued, Playing, Waiting, WaitingCI, Won, Closed:
	}
	return nil, &NotResumableError{Why: "only a stuck or resting mission can resume"}
}

// The owner's word ends the mission whatever its deadline or budget.
func done(asked DoneAsked, in Input) (Decision, error) {
	won := Won{PR: asked.PR, Head: asked.Head}
	switch in.State.(type) {
	case Won, Closed:
		return Decision{}, &NotDoneError{Why: "the mission has already ended"}
	case Queued, Playing, Waiting, WaitingCI, Resting, Stuck:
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
	case Queued, WaitingCI, Resting, Stuck, Won, Closed:
		return move(in, final), nil
	case Playing:
		return move(in, final, StopPlayer{Session: state.Session}), nil
	case Waiting:
		return move(in, final, StopPlayer{Session: state.Session}), nil
	}
	return Decision{}, &UnknownStateError{State: in.State}
}

func move(in Input, next State, actions ...Action) Decision {
	return Decision{State: next, Actions: actions}
}

func stay(in Input) Decision {
	return Decision{State: in.State}
}

func unexpected(in Input) error {
	return &UnexpectedObservationError{State: in.State, Observation: in.Observation}
}
