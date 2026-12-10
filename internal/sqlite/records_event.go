package sqlite

func (t StateTag) String() string {
	return t.name
}

func (StateWithData) isEventState() {}
func (StateTagOnly) isEventState()  {}

func (KnownLives) isLivesAfter()   {}
func (UnknownLives) isLivesAfter() {}

func (Observed) isCause()      {}
func (MissionQueued) isCause() {}
func (UnknownCause) isCause()  {}
