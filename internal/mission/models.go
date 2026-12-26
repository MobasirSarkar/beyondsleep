package mission

import (
	"errors"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

const maxDoneWhenLineLength = 500

const MaxFileSize = 64 << 10

const MaxHorizon = 30 * 24 * time.Hour

const (
	maxDoneWhenLines = 50
	codeFence        = "```"
)

const (
	maxTitleLength = 200
	maxTextLength  = 16 << 10
)

const maxEvidenceLength = 1000

// ErrBossesNotBuilt refuses boss levels, because a mission that names one would
// otherwise look guarded while nothing guards it.
var ErrBossesNotBuilt = errors.New("boss levels are not built yet; remove this line and block the step with a hook in a pack")

//sumtype:decl
type Base interface{ isBase() }

type UseRepoBase struct{}

type UseBranch struct{ Branch repo.Branch }

type BossID struct{ name string }

type BossError struct{ Err error }

type Deadline struct{ at time.Time }

//sumtype:decl
type DeadlineCheck interface{ isDeadlineCheck() }

type DeadlineAhead struct{ Left time.Duration }

type DeadlinePassed struct{ By time.Duration }

type DeadlineMissing struct{}

type Defaults struct {
	By     clock.TimeOfDay
	Budget money.USD
	Pace   Pace
}

type DoneWhenLine struct{ text string }

type DoneWhen []DoneWhenLine

type ParseError struct {
	Input  string
	Reason string
}

type File struct {
	Slug     Slug
	Title    Title
	Why      Text
	DoneWhen DoneWhen
	Context  Text
	Extra    Text
	Repo     repo.Name
	Base     Base
	Deadline Deadline
	Budget   money.USD
	Pace     Pace
	Bosses   []BossID
	After    []Slug
}

type ParseRequest struct {
	Raw      []byte
	Slug     Slug
	Defaults Defaults
	Now      time.Time
	Zone     clock.Zone
}

type FileError struct {
	Part string
	Err  error
}

type settings struct {
	repo     repo.Name
	base     Base
	deadline Deadline
	budget   money.USD
	pace     Pace
	after    []Slug
}

//sumtype:decl
type Pace interface{ isPace() }

type UseTheTime struct{}

type FinishFast struct{}

type sections struct {
	title    Title
	why      Text
	doneWhen DoneWhen
	context  Text
	extra    Text
}

type section struct {
	heading string
	lines   []string
}

type Slug struct{ text string }

type Title struct{ text string }

type Text struct{ text string }

type Goals []GoalVerdict

type GoalVerdict struct {
	Goal     DoneWhenLine
	Result   GoalResult
	Evidence Evidence
}

//sumtype:decl
type GoalResult interface{ isGoalResult() }

type GoalMet struct{}

type GoalUnmet struct{}

type Evidence struct{ text string }
