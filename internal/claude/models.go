package claude

import (
	"encoding/json/jsontext"
	"errors"
	"io"
	"os"
	"regexp"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

const checkpointSchema = `{"type":"object","properties":{"lines":{"type":"array","items":{"type":"object","properties":{"index":{"type":"integer"},"verdict":{"type":"string","enum":["met","unmet","unverified"]},"evidence":{"type":"string"}},"required":["index","verdict","evidence"]}}},"required":["lines"]}`

const (
	stopGrace = 30 * time.Second
	// A closed tab has no screen left to save, so Claude gets a short grace.
	tabStopGrace    = 5 * time.Second
	maxLineBytes    = 4 << 20
	readBufferBytes = 64 << 10
	resultType      = "result"
	stderrTailBytes = 8 << 10
	toolDetailBytes = 160
)

const statusLineBytes = 64 << 10

var ErrNoCost = errors.New("claude: the status line carries no cost")

// Claude Code runs hook and status line commands in a shell, so the beyond path
// must need no quoting.
var shellSafePath = regexp.MustCompile(`^/[A-Za-z0-9/._-]+$`)

//sumtype:decl
type SessionStart interface{ isSessionStart() }

type NewSession struct{}

type ResumeSession struct{}

//sumtype:decl
type Guidance interface{ isGuidance() }

type NoGuidance struct{}

type GuidanceFile struct{ Path string }

type Packs struct {
	PluginDirs []string
	Guidance   Guidance
}

type PlayRequest struct {
	Session id.Session
	Start   SessionStart
	Dir     string
	Prompt  string
	Budget  money.USD
	Env     []string
	Packs   Packs
}

// PaneRequest is a PlayRequest for Claude Code running in a terminal tab.
// Beyond is the absolute path of the beyond binary, which its hooks run.
type PaneRequest struct {
	Session id.Session
	Start   SessionStart
	Dir     string
	Prompt  string
	Env     []string
	Packs   Packs
	Beyond  string
}

type paneSettings struct {
	StatusLine paneCommand `json:"statusLine"`
	Hooks      paneHooks   `json:"hooks"`
}

type paneHooks struct {
	Stop []paneHookGroup `json:"Stop"`
}

type paneHookGroup struct {
	Hooks []paneCommand `json:"hooks"`
}

type paneCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

type statusLine struct {
	Cost statusCost `json:"cost"`
}

type statusCost struct {
	Total jsontext.Value `json:"total_cost_usd"`
}

// TabRequest runs Claude Code on the terminal beyond player was given.
// Started gets Claude's process id; an error from it stops Claude.
type TabRequest struct {
	Binary  string
	Dir     string
	Args    []string
	Env     []string
	Stdin   *os.File
	Stdout  *os.File
	Stderr  *os.File
	Started func(pid int) error
}

//sumtype:decl
type TabEnd interface{ isTabEnd() }

// ClosedByOwner means the tab was closed while Claude ran in it.
type ClosedByOwner struct{}

// QuitByItself means Claude ended on its own: /exit, or a crash.
type QuitByItself struct{ Detail string }

type CheckpointRequest struct {
	Session id.Session
	Dir     string
	Prompt  string
	Budget  money.USD
	Env     []string
}

type Runner struct {
	binary string
	env    []string
}

type Invocation struct {
	Dir    string
	Args   []string
	Prompt string
	Env    []string
	Mirror Mirror
}

//sumtype:decl
type Mirror interface{ isMirror() }

type NoMirror struct{}

type MirrorTo struct{ Writer io.Writer }

type mirrorWriter struct {
	target io.Writer
	broken bool
}

type RunError struct {
	Stage string
	Err   error
}

type tail struct {
	ring []byte
	next int
	full bool
}

//sumtype:decl
type Exit interface{ isExit() }

type Finished struct{}

type BudgetSpent struct{}

type Crashed struct{ Detail string }

type Stopped struct{}

// TabClosed means the owner closed the Orca tab the player ran in.
type TabClosed struct{}

//sumtype:decl
type Cost interface{ isCost() }

type KnownCost struct{ Total money.USD }

type UnknownCost struct{}

//sumtype:decl
type Output interface{ isOutput() }

type NoOutput struct{}

type StructuredOutput struct{ JSON []byte }

type Result struct {
	Exit   Exit
	Cost   Cost
	Output Output
}

type resultLine struct {
	Type       string         `json:"type"`
	Subtype    string         `json:"subtype"`
	IsError    bool           `json:"is_error"`
	TotalCost  jsontext.Value `json:"total_cost_usd"`
	Structured jsontext.Value `json:"structured_output,omitzero"`
}

//sumtype:decl
type Verdict interface{ isVerdict() }

type VerdictPassed struct{ Goals mission.Goals }

type VerdictFailed struct{ Goals mission.Goals }

type VerdictError struct{ Reason string }

type verdictLine struct {
	Index    int    `json:"index"`
	Verdict  string `json:"verdict"`
	Evidence string `json:"evidence"`
}

//sumtype:decl
type Event interface{ isEvent() }

type SaidText struct{ Text string }

type UsedTool struct {
	Name   string
	Detail string
}

type Ended struct{ Result Result }

type OtherEvent struct{}

type eventLine struct {
	Type    string         `json:"type"`
	Message jsontext.Value `json:"message"`
}

type messageBody struct {
	Content jsontext.Value `json:"content"`
}

type contentBlock struct {
	Type  string    `json:"type"`
	Text  string    `json:"text"`
	Name  string    `json:"name"`
	Input toolInput `json:"input"`
}

type toolInput struct {
	Command     string `json:"command"`
	FilePath    string `json:"file_path"`
	Path        string `json:"path"`
	Pattern     string `json:"pattern"`
	URL         string `json:"url"`
	Description string `json:"description"`
}
