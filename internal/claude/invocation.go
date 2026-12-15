package claude

import (
	"errors"

	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

var checkpointBash = []string{
	"Bash(gh pr view *)", "Bash(gh pr diff *)", "Bash(gh pr checks *)", "Bash(gh run view *)", "Bash(gh run list *)",
	"Bash(git log *)", "Bash(git diff *)", "Bash(git show *)",
}

func (NewSession) isSessionStart()    {}
func (ResumeSession) isSessionStart() {}

func (NoGuidance) isGuidance()   {}
func (GuidanceFile) isGuidance() {}

func PlayInvocation(request PlayRequest) (Invocation, error) {
	flag, err := sessionFlag(request.Start)
	if err != nil {
		return Invocation{}, err
	}
	args := []string{"--print", flag, request.Session.String()}
	args = append(args, commonFlags(request.Budget)...)
	args = append(args, "--permission-mode", "bypassPermissions", "--permission-prompts", "none")
	args = append(args, packFlags(request.Packs)...)
	return Invocation{Dir: request.Dir, Args: args, Prompt: request.Prompt, Env: request.Env, Mirror: NoMirror{}}, nil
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
	return Invocation{Dir: request.Dir, Args: args, Prompt: request.Prompt, Env: request.Env, Mirror: NoMirror{}}
}

func packFlags(packs Packs) []string {
	var args []string
	for _, dir := range packs.PluginDirs {
		args = append(args, "--plugin-dir", dir)
	}
	switch guidance := packs.Guidance.(type) {
	case GuidanceFile:
		args = append(args, "--append-system-prompt-file", guidance.Path)
	case NoGuidance, nil:
	}
	return args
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
