package claude

import (
	"errors"

	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/money"
)

//sumtype:decl
type SessionStart interface{ isSessionStart() }

type NewSession struct{}

type ResumeSession struct{}

func (NewSession) isSessionStart()    {}
func (ResumeSession) isSessionStart() {}

//sumtype:decl
type Guidance interface{ isGuidance() }

type NoGuidance struct{}

type GuidanceFile struct{ Path string }

func (NoGuidance) isGuidance()   {}
func (GuidanceFile) isGuidance() {}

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

type CheckpointRequest struct {
	Session id.Session
	Dir     string
	Prompt  string
	Budget  money.USD
}

const checkpointSchema = `{"type":"object","properties":{"lines":{"type":"array","items":{"type":"object","properties":{"index":{"type":"integer"},"verdict":{"type":"string","enum":["met","unmet"]},"evidence":{"type":"string"}},"required":["index","verdict","evidence"]}}},"required":["lines"]}`

var checkpointBash = []string{
	"Bash(gh pr view *)", "Bash(gh pr diff *)", "Bash(gh pr checks *)",
	"Bash(git log *)", "Bash(git diff *)", "Bash(git show *)",
}

func PlayInvocation(request PlayRequest) (Invocation, error) {
	flag, err := sessionFlag(request.Start)
	if err != nil {
		return Invocation{}, err
	}
	args := []string{"--print", flag, request.Session.String()}
	args = append(args, commonFlags(request.Budget)...)
	args = append(args, "--permission-mode", "bypassPermissions", "--permission-prompts", "none")
	for _, dir := range request.Packs.PluginDirs {
		args = append(args, "--plugin-dir", dir)
	}
	switch guidance := request.Packs.Guidance.(type) {
	case GuidanceFile:
		args = append(args, "--append-system-prompt-file", guidance.Path)
	case NoGuidance, nil:
	}
	return Invocation{Dir: request.Dir, Args: args, Prompt: request.Prompt, Env: request.Env}, nil
}

func CheckpointInvocation(request CheckpointRequest) Invocation {
	args := []string{"--print", "--session-id", request.Session.String()}
	args = append(args, commonFlags(request.Budget)...)
	args = append(args,
		"--permission-mode", "dontAsk", "--permission-prompts", "none",
		"--tools", "Read,Grep,Glob,Bash",
		"--json-schema", checkpointSchema,
	)
	for _, rule := range checkpointBash {
		args = append(args, "--allowedTools", rule)
	}
	return Invocation{Dir: request.Dir, Args: args, Prompt: request.Prompt}
}

func sessionFlag(start SessionStart) (string, error) {
	switch start.(type) {
	case NewSession:
		return "--session-id", nil
	case ResumeSession:
		return "--resume", nil
	}
	return "", &RunError{Stage: "build arguments", Err: errors.New("session start is not set")}
}

func commonFlags(budget money.USD) []string {
	return []string{"--output-format", "stream-json", "--verbose", "--max-budget-usd", budget.String()}
}
