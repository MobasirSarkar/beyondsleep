package serve

import (
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

func doneOf(t *testing.T, slug string, pr int64) doneRequest {
	t.Helper()
	parsed, err := mission.ParseSlug(slug)
	if err != nil {
		t.Fatal(err)
	}
	return doneRequest{slug: parsed, pr: mustPR(t, pr), note: text(t, "merged by hand")}
}

func merged(t *testing.T, branch string) github.PRMerged {
	t.Helper()
	parsed, err := repo.ParseBranch(branch)
	if err != nil {
		t.Fatal(err)
	}
	return github.PRMerged{Branch: parsed, Head: sha("c")}
}

func TestDoneStopsThePlayerAndWinsWithTheMergedPR(t *testing.T) {
	h := newHarness(t, 1)
	h.addMission(t, "digest")
	h.players.block = make(chan struct{})
	h.server.tick(t.Context())
	if _, playing := h.mission(t, "digest").State.(engine.Playing); !playing {
		t.Fatalf("got %#v, want Playing", h.mission(t, "digest").State)
	}
	lives := h.mission(t, "digest").LivesLeft
	h.ci.prState = merged(t, "beyond/digest")
	response := h.server.done(t.Context(), doneOf(t, "digest", 470))
	h.server.players.Wait()
	if response.Status != StatusOK {
		t.Fatalf("got %+v", response)
	}
	current := h.mission(t, "digest")
	if won := current.State.(engine.Won); won.PR != mustPR(t, 470) || won.Head != sha("c") {
		t.Fatalf("got %#v, want Won with PR 470 at its merged head", current.State)
	}
	if current.LivesLeft != lives {
		t.Error("done must not spend a life")
	}
	h.server.tick(t.Context())
	after := h.mission(t, "digest")
	if _, open := after.Run.(sqlite.OpenRun); open {
		t.Error("the stopped player's run must be closed")
	}
	if _, won := after.State.(engine.Won); !won {
		t.Errorf("the stopped player must not change the state: got %#v", after.State)
	}
}

func TestDoneRefusesWhatItCannotProve(t *testing.T) {
	h := newHarness(t, 1)
	h.addMission(t, "digest")
	cases := map[string]struct {
		state github.PRState
		want  string
	}{
		"not merged":   {github.PRNotMerged{State: "open"}, "open, not merged"},
		"other branch": {merged(t, "feature/other"), "not the mission's branch"},
	}
	for name, tc := range cases {
		h.ci.prState = tc.state
		response := h.server.done(t.Context(), doneOf(t, "digest", 470))
		if response.Status != StatusErr || !strings.Contains(response.Message, tc.want) {
			t.Errorf("%s: got %+v, want a refusal with %q", name, response, tc.want)
		}
	}
	if _, queued := h.mission(t, "digest").State.(engine.Queued); !queued {
		t.Fatal("a refusal must leave the mission as it was")
	}
	h.ci.prState = merged(t, "beyond/digest")
	if response := h.server.done(t.Context(), doneOf(t, "digest", 470)); response.Status != StatusOK {
		t.Fatalf("got %+v", response)
	}
	if response := h.server.done(t.Context(), doneOf(t, "digest", 470)); !strings.Contains(response.Message, "already ended") {
		t.Fatalf("got %+v, want already ended", response)
	}
	if response := h.server.done(t.Context(), doneOf(t, "nothing", 470)); !strings.Contains(response.Message, "no mission") {
		t.Fatalf("got %+v", response)
	}
}

func TestDoneWinsAFailedMissionWhoseWorkMerged(t *testing.T) {
	h := newHarness(t, 1)
	failedAtTheCheckpoint(t, h, "digest")
	h.ci.prState = merged(t, "beyond/digest")
	if response := h.server.done(t.Context(), doneOf(t, "digest", 501)); response.Status != StatusOK {
		t.Fatalf("got %+v", response)
	}
	if won, isWon := h.mission(t, "digest").State.(engine.Won); !isWon || won.PR.String() != "501" {
		t.Fatalf("got %#v, want Won with #501", h.mission(t, "digest").State)
	}
}
