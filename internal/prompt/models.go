package prompt

import (
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
)

type PlayRequest struct {
	File   mission.File
	Branch repo.Branch
	Base   repo.Branch
	Zone   clock.Zone
}

type CheckpointRequest struct {
	File     mission.File
	FullName repo.FullName
	PR       repo.PRNumber
	Head     repo.CommitSHA
}

type PromptError struct{ Reason string }
