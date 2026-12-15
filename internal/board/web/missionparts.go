package web

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

func needCard(need board.Need, now time.Time, host string) ui.NeedCard {
	m := need.Mission
	badge := needBadge(need.Kind)
	card := ui.NeedCard{Kind: board.NeedName(need.Kind), Icon: badge.Icon, Tone: badge.Tone, Age: ago(now, need.Since), Title: m.Title, Meta: []ui.Component{ui.Pill{Text: m.Repo}, ui.Text{Sub: m.Slug}},
		Actions: []ui.Component{ui.HandToAgent{Label: "Hand to agent", Prompt: needPrompt(need, host)}}}
	open := ui.StepItem{Text: "Read the walkthrough", Action: ui.OpenLink{Link: ui.Link{Label: "Open mission", Href: "/missions/" + m.ID}}}
	switch kind := need.Kind.(type) {
	case board.BugReport:
		card.Said = ui.Said{Label: "The player said", Text: kind.Request, Quote: ui.Quoted{}}
		card.Steps = ui.Steps{Items: []ui.StepItem{open, {Text: "Fix the setup on the Arena", Action: ui.JustDo{}}, {Text: "Queue the mission again", Action: ui.RunCommand{Command: "beyond start missions/" + m.Slug + ".md"}}}}
	case board.OutOfLives:
		card.Said = ui.Said{Label: "Unmet goals", Text: strings.Join(kind.Unmet, "; "), Quote: ui.Plain{}}
		card.Steps = ui.Steps{Items: []ui.StepItem{open, {Text: "Split or reword the goals, then queue it again", Action: ui.RunCommand{Command: "beyond start missions/" + m.Slug + ".md"}}}}
	case board.Stuck:
		card.Said = ui.Said{Label: "Why it stopped", Text: board.StuckReason(kind.Reason), Quote: ui.Plain{}}
		card.Steps = ui.Steps{Items: []ui.StepItem{open, {Text: "Queue the mission again", Action: ui.RunCommand{Command: "beyond start missions/" + m.Slug + ".md"}}}}
	}
	return card
}

func stateTag(state status.State) ui.Tag {
	switch state.Name {
	case "queued":
		return ui.Tag{Text: "queued", Tone: ui.Neutral{}}
	case "playing":
		return ui.Tag{Text: "playing", Tone: ui.Violet{}}
	case "waiting_ci":
		return ui.Tag{Text: "waiting CI", Tone: ui.Amber{}}
	case "checkpoint":
		return ui.Tag{Text: "checkpoint", Tone: ui.Violet{}}
	case "won":
		return ui.Tag{Text: "won", Tone: ui.Green{}}
	case "failed":
		return ui.Tag{Text: "out of lives", Tone: ui.Amber{}}
	case "stuck":
		return ui.Tag{Text: "stuck", Tone: ui.Red{}}
	case "resting":
		return ui.Tag{Text: "resting", Tone: ui.Amber{}}
	case "closed":
		return ui.Tag{Text: "closed", Tone: ui.Neutral{}}
	}
	return ui.Tag{Text: state.Name, Tone: ui.Neutral{}}
}

func stateNote(state status.State) string {
	if state.Name == "stuck" {
		return ". " + board.StuckReason(state.Reason)
	}
	return "."
}

func stepBar(m status.Mission, events []status.Event) ui.StepBar {
	reached := m.State.Name
	failed := m.State.Name == "stuck" || m.State.Name == "failed"
	if failed {
		reached = "playing"
		if len(events) > 0 && slices.ContainsFunc(stages, func(s struct{ label, state string }) bool { return s.state == events[len(events)-1].From }) {
			reached = events[len(events)-1].From
		}
	}
	at := slices.IndexFunc(stages, func(s struct{ label, state string }) bool { return s.state == reached })
	bar := ui.StepBar{}
	for index, stage := range stages {
		mark := ui.Mark(ui.Todo{})
		switch {
		case index < at || (index == at && reached == "won"):
			mark = ui.Done{}
		case index == at && failed:
			mark = ui.Failed{}
		case index == at:
			mark = ui.Now{}
		}
		bar.Steps = append(bar.Steps, ui.Step{Label: stage.label, Mark: mark})
	}
	return bar
}

func eventsOf(events []status.Event, mission string) []status.Event {
	var mine []status.Event
	for _, event := range events {
		if event.Mission == mission {
			mine = append(mine, event)
		}
	}
	slices.SortFunc(mine, func(a, b status.Event) int { return strings.Compare(a.ID, b.ID) })
	return mine
}

func walkthrough(events []status.Event, c clockView) ui.Component {
	if len(events) == 0 {
		return ui.EmptyState{Icon: ui.IconHourglass, Title: "Nothing has happened yet", Action: ui.NoLink{}}
	}
	timeline := ui.Timeline{}
	for index, event := range events {
		mark := ui.Mark(ui.Done{})
		switch {
		case event.To.Name == "stuck" || event.To.Name == "failed" || event.Cause.Kind == "ci_red" || event.Cause.Kind == "checkpoint_failed":
			mark = ui.Failed{}
		case index == len(events)-1 && event.To.Name != "won":
			mark = ui.Now{}
		}
		timeline.Items = append(timeline.Items, ui.TimelineItem{Title: stateTag(event.To).Text, Detail: causeText(event), At: c.stamp(event.At), Mark: mark})
	}
	return timeline
}

func causeText(event status.Event) string {
	cause := event.Cause
	lives := ""
	if event.LivesLeft != nil {
		lives = " · " + plural(*event.LivesLeft, "life", "lives") + " left"
	}
	switch cause.Kind {
	case "queued":
		return "queued from the mission file" + lives
	case "slot_open":
		return "a player slot opened" + lives
	case "slots_full":
		return "every player slot is busy" + lives
	case "player_active":
		return "the player is working" + lives
	case "player_lost":
		return "the player process was lost" + lives
	case "player_exited":
		text := "the player finished"
		if cause.Outcome != "finished" {
			text = "the player stopped: " + strings.ReplaceAll(cause.Outcome, "_", " ")
		}
		if cause.PR != 0 {
			text += fmt.Sprintf(", PR #%d", cause.PR)
		}
		return text + lives
	case "ci_pending":
		return "CI is running" + lives
	case "ci_red":
		return "CI red: " + strings.Join(cause.Checks, ", ") + lives
	case "ci_green":
		return "CI green on " + shortHead(cause.Head) + lives
	case "checkpoint_active":
		return "the checkpoint is checking the goals" + lives
	case "checkpoint_passed":
		return "every goal met" + lives
	case "checkpoint_failed":
		return plural(int64(countGoals(cause.Goals, "unmet")), "goal", "goals") + " unmet" + lives
	case "checkpoint_lost":
		return "the checkpoint process was lost" + lives
	case "resume_asked":
		return "resumed by hand after the setup was fixed" + lives
	case "done_asked":
		return fmt.Sprintf("marked done by hand: PR #%d merged", cause.PR) + lives
	}
	return strings.ReplaceAll(cause.Kind, "_", " ") + lives
}

func goals(m status.Mission, events []status.Event) ui.Component {
	verdicts := map[string]status.Goal{}
	for _, event := range events {
		if event.Cause.Kind == "checkpoint_passed" || event.Cause.Kind == "checkpoint_failed" {
			for _, goal := range event.Cause.Goals {
				verdicts[goal.Goal] = goal
			}
		}
	}
	list := ui.GoalList{}
	for _, line := range m.DoneWhen {
		goal := ui.Goal{Text: line, Result: ui.Unchecked{}}
		if verdict, checked := verdicts[line]; checked {
			goal.Evidence = verdict.Evidence
			goal.Result = ui.Unmet{}
			if verdict.Result == "met" {
				goal.Result = ui.Met{}
			}
		}
		list.Goals = append(list.Goals, goal)
	}
	return list
}

func countGoals(goals []status.Goal, result string) int {
	count := 0
	for _, goal := range goals {
		if goal.Result == result {
			count++
		}
	}
	return count
}

func plural(count int64, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}

func shortHead(head string) string {
	return head[:min(len(head), 7)]
}
