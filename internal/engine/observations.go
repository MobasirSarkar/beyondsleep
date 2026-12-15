package engine

func (SlotOpen) isObservation()         {}
func (SlotsFull) isObservation()        {}
func (PlayerActive) isObservation()     {}
func (PlayerExited) isObservation()     {}
func (CIPending) isObservation()        {}
func (CIRed) isObservation()            {}
func (CIGreen) isObservation()          {}
func (CheckpointActive) isObservation() {}
func (CheckpointPassed) isObservation() {}
func (CheckpointFailed) isObservation() {}
func (PlayerLost) isObservation()       {}
func (CheckpointLost) isObservation()   {}
func (ResumeAsked) isObservation()      {}
func (DoneAsked) isObservation()        {}
func (CloseAsked) isObservation()       {}
func (RestOver) isObservation()         {}
func (StillResting) isObservation()     {}

func (Finished) isOutcome()     {}
func (Crashed) isOutcome()      {}
func (BudgetSpent) isOutcome()  {}
func (BugReported) isOutcome()  {}
func (UsageLimited) isOutcome() {}

func (PullRequestOpened) isPullRequest() {}
func (NoPullRequest) isPullRequest()     {}
