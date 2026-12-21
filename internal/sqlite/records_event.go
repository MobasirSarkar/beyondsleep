package sqlite

func (t StateTag) String() string {
	return t.name
}

func (StateWithData) isEventState() {}
func (StateTagOnly) isEventState()  {}

func (Observed) isCause()       {}
func (MissionQueued) isCause()  {}
func (UnknownCause) isCause()   {}
func (PastCheckpoint) isCause() {}

func (k CheckpointKind) String() string {
	return k.name
}
