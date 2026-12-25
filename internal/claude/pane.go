package claude

import (
	"encoding/json/v2"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

const (
	turnEndedCommand   = "turn-ended"
	turnStartedCommand = "turn-started"
	statusLineCommand  = "status-line"
)

func (ClosedByOwner) isTabEnd() {}
func (QuitByItself) isTabEnd()  {}

// PaneInvocation is PlayInvocation for Claude Code in a terminal. Interactive
// Claude takes no --max-budget-usd, so its status line reports the cost to
// serve, which stops it. Its hooks tell serve when a turn ends and when one
// starts: Claude starts a turn by itself when background work ends.
func PaneInvocation(request PaneRequest) (Invocation, error) {
	flag, err := sessionFlag(request.Start)
	if err != nil {
		return Invocation{}, err
	}
	if !shellSafePath.MatchString(request.Beyond) {
		return Invocation{}, &RunError{Stage: "build arguments", Err: fmt.Errorf("unsafe beyond path %q", request.Beyond)}
	}
	settings, err := json.Marshal(paneSettings{
		StatusLine: paneCommand{Type: "command", Command: request.Beyond + " " + statusLineCommand},
		Hooks: paneHooks{
			Stop:             hookFor(request.Beyond, turnEndedCommand),
			UserPromptSubmit: hookFor(request.Beyond, turnStartedCommand),
		},
	})
	if err != nil {
		return Invocation{}, &RunError{Stage: "build arguments", Err: err}
	}
	args := []string{flag, request.Session.String()}
	args = append(args, "--permission-mode", "bypassPermissions", "--permission-prompts", "none")
	args = append(args, packFlags(request.Packs)...)
	args = append(args, "--settings", string(settings), "--", request.Prompt)
	return Invocation{Dir: request.Dir, Args: args, Env: request.Env, Mirror: NoMirror{}}, nil
}

func hookFor(beyond, command string) []paneHookGroup {
	return []paneHookGroup{{Hooks: []paneCommand{{Type: "command", Command: beyond + " " + command}}}}
}

// StatusCost reads the session cost from the JSON Claude Code gives a status line command.
func StatusCost(raw []byte) (money.USD, error) {
	if len(raw) > statusLineBytes {
		return money.USD{}, ErrNoCost
	}
	var parsed statusLine
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return money.USD{}, fmt.Errorf("%w: %w", ErrNoCost, err)
	}
	known, isKnown := costFor(parsed.Cost.Total).(KnownCost)
	if !isKnown {
		return money.USD{}, ErrNoCost
	}
	return known.Total, nil
}
