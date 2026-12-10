package engine

func (StuckNoPullRequest) isStuckReason() {}
func (StuckCrashed) isStuckReason()       {}
func (StuckBudgetSpent) isStuckReason()   {}
func (StuckBugReported) isStuckReason()   {}
func (StuckDeadline) isStuckReason()      {}
