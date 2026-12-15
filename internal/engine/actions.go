package engine

func (StartPlayer) isAction()     {}
func (ResumePlayer) isAction()    {}
func (StopPlayer) isAction()      {}
func (StartCheckpoint) isAction() {}
func (StopCheckpoint) isAction()  {}

func (CIFailed) isResumeMessage()        {}
func (CheckpointUnmet) isResumeMessage() {}
func (EngineRestarted) isResumeMessage() {}
func (SetupFixed) isResumeMessage()      {}
func (RetryUnmet) isResumeMessage()      {}
func (UsageRestored) isResumeMessage()   {}
