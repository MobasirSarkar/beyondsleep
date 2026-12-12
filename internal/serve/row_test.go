package serve

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

func TestEachStateGetsItsRow(t *testing.T) {
	pr := mustPR(t, 7)
	lives, err := mission.ParseLives(2)
	if err != nil {
		t.Fatal(err)
	}
	unmet := mission.DoneWhen{doneWhenLine(t, "mail sent"), doneWhenLine(t, "CI green")}
	at := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	session := id.New[id.Session]()
	linked, kept := orca.PRLink(orca.LinkPR{PR: pr}), orca.PRLink(orca.KeepPR{})
	needs, none := orca.Attention(orca.NeedsOwner{}), orca.Attention(orca.NoAttention{})
	cases := map[string]struct {
		state     engine.State
		status    orca.Status
		note      string
		pr        orca.PRLink
		attention orca.Attention
	}{
		"queued":     {engine.Queued{Since: at}, orca.Todo, "Queued, starts when a player slot is free", kept, none},
		"playing":    {engine.Playing{Session: session, Since: at}, orca.InProgress, "Playing · $1.25 spent", kept, none},
		"waiting":    {engine.WaitingCI{Session: session, PR: pr, Head: sha("a")}, orca.InProgress, "Waiting for CI", linked, none},
		"checkpoint": {engine.Checkpoint{Session: session, PR: pr, Head: sha("a")}, orca.InReview, "Final check · 2 lives left", linked, none},
		"won":        {engine.Won{PR: pr, Head: sha("a")}, orca.InReview, "Won · PR green", linked, needs},
		"failed":     {engine.Failed{PR: pr, Unmet: unmet}, orca.InReview, "Failed · unmet: mail sent; CI green", linked, needs},
		"stuck":      {engine.Stuck{Reason: engine.StuckDeadline{At: at}}, orca.Todo, "Stuck · not done by Mon 06:00", kept, needs},
	}
	spent, err := money.ParseUSD("1.25")
	if err != nil {
		t.Fatal(err)
	}
	current := sqlite.Mission{File: mission.File{Slug: mustSlug(t, "digest")}}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			row, err := rowOf(rowSource{mission: current, state: c.state, lives: lives}, rowPaths{clone: "/c", worktree: "/w"}, rowFacts{spent: spent, zone: time.UTC})
			if err != nil {
				t.Fatal(err)
			}
			want := orca.RowRequest{Clone: "/c", Worktree: "/w", Name: "Mission: digest", Note: c.note, Status: c.status, PR: c.pr, Attention: c.attention}
			if row != want {
				t.Errorf("got %#v\nwant %#v", row, want)
			}
		})
	}
}

func TestALifecycleShowsEachStateOnTheRow(t *testing.T) {
	viewer := &fakeViewer{}
	h, _ := watchedHarness(t, viewer)
	h.addMission(t, "digest")
	h.players.next = []func(claude.Invocation) claude.Result{finished, verdict(`[{"index":0,"verdict":"met","evidence":"sent"},{"index":1,"verdict":"met","evidence":"green"}]`)}
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}

	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIPassed{Head: sha("a")}
	h.step(t, "Checkpoint")
	h.step(t, "Won")

	var seen []string
	for _, row := range viewer.rows() {
		if row.Name != "Mission: digest" || row.Worktree != h.server.deps.Worktrees.Dir(mustSlug(t, "digest")) || row.Clone != "/state/repos/api" {
			t.Errorf("row: %#v", row)
		}
		seen = append(seen, row.Status.String()+" "+strings.SplitN(row.Note, " ", 2)[0])
	}
	want := []string{"in-progress Playing", "in-progress Playing", "in-progress Waiting", "in-review Final", "in-review Won"}
	if strings.Join(seen, ", ") != strings.Join(want, ", ") {
		t.Errorf("rows: %q\nwant %q", seen, want)
	}
	won := viewer.rows()[len(viewer.rows())-1]
	if won.PR != orca.PRLink(orca.LinkPR{PR: mustPR(t, 5)}) || won.Attention != orca.Attention(orca.NeedsOwner{}) {
		t.Errorf("won row: %#v; want PR #5, marked unread", won)
	}
}

func TestARowOrcaRefusesIsLoggedAndTheMissionGoesOn(t *testing.T) {
	viewer := &fakeViewer{failRows: errors.New("selector_not_found")}
	h, _ := watchedHarness(t, viewer)
	h.addMission(t, "digest")
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	if !strings.Contains(h.logs.String(), "orca row") || !strings.Contains(h.logs.String(), "selector_not_found") {
		t.Errorf("log: %q; want the refusal", h.logs.String())
	}
}

func doneWhenLine(t *testing.T, raw string) mission.DoneWhenLine {
	t.Helper()
	line, err := mission.ParseDoneWhenLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	return line
}

func mustSlug(t *testing.T, raw string) mission.Slug {
	t.Helper()
	slug, err := mission.ParseSlug(raw)
	if err != nil {
		t.Fatal(err)
	}
	return slug
}
