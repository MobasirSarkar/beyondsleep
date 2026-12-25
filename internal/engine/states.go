package engine

func (Queued) isState()    {}
func (Playing) isState()   {}
func (Waiting) isState()   {}
func (WaitingCI) isState() {}
func (Won) isState()       {}
func (Stuck) isState()     {}
func (Resting) isState()   {}
func (Closed) isState()    {}
