package engine

func (StartPlayer) isAction()  {}
func (ResumePlayer) isAction() {}
func (StopPlayer) isAction()   {}

func (CIFailed) isResumeMessage()        {}
func (EngineRestarted) isResumeMessage() {}
func (SetupFixed) isResumeMessage()      {}
func (UsageRestored) isResumeMessage()   {}
func (Restack) isResumeMessage()         {}
