package recap

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/safetext"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/theme"
)

type Request struct {
	Missions []sqlite.Mission
	Repos    map[repo.Name]repo.FullName
	Bugs     map[id.Request]mission.Text
	Theme    theme.Theme
	Zone     clock.Zone
	Now      time.Time
}

type group struct {
	heading string
	lines   []string
}

func Write(out io.Writer, request Request) error {
	groups := []*group{
		{heading: request.Theme.Word(theme.Win).String()},
		{heading: "Needs you"},
		{heading: "Still going"},
	}
	won, needsYou, going := groups[0], groups[1], groups[2]
	for _, current := range request.Missions {
		line, err := describe(current, request)
		if err != nil {
			return err
		}
		switch current.State.(type) {
		case engine.Won:
			won.lines = append(won.lines, line)
		case engine.Failed, engine.Stuck:
			needsYou.lines = append(needsYou.lines, line)
		case engine.Queued, engine.Playing, engine.WaitingCI, engine.Checkpoint:
			going.lines = append(going.lines, line)
		}
	}
	var text strings.Builder
	fmt.Fprintf(&text, "# %s %s\n", request.Theme.Word(theme.Recap), request.Now.In(request.Zone.Location()).Format("Mon 2 Jan 2006"))
	for _, section := range groups {
		if len(section.lines) == 0 {
			continue
		}
		fmt.Fprintf(&text, "\n## %s\n\n", section.heading)
		for _, line := range section.lines {
			fmt.Fprintf(&text, "- %s\n", line)
		}
	}
	_, err := io.WriteString(out, safetext.Printable(text.String()))
	return err
}

func describe(current sqlite.Mission, request Request) (string, error) {
	name := fmt.Sprintf("**%s** (%s)", current.File.Title, current.File.Slug)
	link := func(pr repo.PRNumber) string {
		return fmt.Sprintf("https://github.com/%s/pull/%s", request.Repos[current.File.Repo], pr)
	}
	switch state := current.State.(type) {
	case engine.Won:
		return name + ": " + link(state.PR), nil
	case engine.Failed:
		unmet := make([]string, 0, len(state.Unmet))
		for _, line := range state.Unmet {
			unmet = append(unmet, line.String())
		}
		return fmt.Sprintf("%s: out of lives at %s; not met: %s", name, link(state.PR), strings.Join(unmet, "; ")), nil
	case engine.Stuck:
		reason, err := stuckText(state.Reason, request)
		return name + ": " + reason, err
	case engine.Queued:
		return name + ": waiting for a free player", nil
	case engine.Playing:
		return name + ": " + request.Theme.Word(theme.Player).String() + " at work", nil
	case engine.WaitingCI:
		return name + ": waiting for CI on " + link(state.PR), nil
	case engine.Checkpoint:
		return name + ": final check on " + link(state.PR), nil
	}
	return "", fmt.Errorf("recap: unknown state %T", current.State)
}

func stuckText(reason engine.StuckReason, request Request) (string, error) {
	switch r := reason.(type) {
	case engine.StuckNoPullRequest:
		return "ended without a pull request", nil
	case engine.StuckCrashed:
		return "the player crashed", nil
	case engine.StuckBudgetSpent:
		return "the budget ran out", nil
	case engine.StuckBugReported:
		return "the player reported a setup problem: " + request.Bugs[r.Request].String(), nil
	case engine.StuckDeadline:
		return "not done by " + r.At.In(request.Zone.Location()).Format("Mon 15:04"), nil
	}
	return "", fmt.Errorf("recap: unknown stuck reason %T", reason)
}
