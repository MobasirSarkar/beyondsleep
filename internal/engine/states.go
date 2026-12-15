package engine

func (Queued) isState()     {}
func (Playing) isState()    {}
func (WaitingCI) isState()  {}
func (Checkpoint) isState() {}
func (Won) isState()        {}
func (Failed) isState()     {}
func (Stuck) isState()      {}
func (Resting) isState()    {}
func (Closed) isState()     {}
