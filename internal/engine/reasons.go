package engine

func (StuckNoPullRequest) isStuckReason() {}
func (StuckCrashed) isStuckReason()       {}
func (StuckBudgetSpent) isStuckReason()   {}
func (StuckBugReported) isStuckReason()   {}
func (StuckDeadline) isStuckReason()      {}
func (StuckStillRed) isStuckReason()      {}

func (NeverRed) isLastRed() {}
func (RedAt) isLastRed()    {}
