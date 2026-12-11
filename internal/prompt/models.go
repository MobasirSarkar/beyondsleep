package prompt

import (
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

type PlayRequest struct {
	File   mission.File
	Branch repo.Branch
	Base   repo.Branch
	Zone   clock.Zone
	Left   money.USD
}

type ResumeRequest struct {
	Message engine.ResumeMessage
	Left    money.USD
}

type CheckpointRequest struct {
	File     mission.File
	FullName repo.FullName
	PR       repo.PRNumber
	Head     repo.CommitSHA
}

type PromptError struct{ Reason string }
