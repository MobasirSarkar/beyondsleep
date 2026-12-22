package sqlite_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func TestStreamMixesMissionsAndBranchesInCommitOrder(t *testing.T) {
	store := openStore(t)
	if latest, err := store.LatestEvent(t.Context()); err != nil || latest != sqlite.EventCursor(sqlite.FromStart{}) {
		t.Fatalf("empty store: got %#v, %v", latest, err)
	}
	pr := mustPR(t, 12)
	store.commit(t, moved(t, "a", sqlite.ByMerge{PR: pr}))
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: id.New[id.Mission](), File: sampleFile(t, "nightly-sync"), At: now}}})
	store.commit(t, moved(t, "a", sqlite.ByPush{}))
	store.commit(t, moved(t, "b", sqlite.ByPush{}))
	store.commit(t, moved(t, "c", sqlite.ByMerge{PR: pr}))

	want := []string{"found a", "mission nightly-sync new>queued", "push a>b", "merge b>c #12"}
	var got []string
	var cursor sqlite.EventCursor = sqlite.FromStart{}
	for {
		page, err := store.StreamAfter(t.Context(), cursor, mustPage(t, 1))
		if err != nil || len(page.Corrupt) != 0 {
			t.Fatalf("%v, %v", err, page.Corrupt)
		}
		for _, event := range page.Events {
			got = append(got, describe(event.Fact))
		}
		cursor = page.Next
		if _, complete := page.State.(sqlite.PageComplete); complete {
			break
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if latest, err := store.LatestEvent(t.Context()); err != nil || latest != cursor {
		t.Fatalf("latest: got %#v, %v; want %#v", latest, err, cursor)
	}
}

func TestChangedWakesAReaderThatTookItBeforeTheCommit(t *testing.T) {
	store := openStore(t)
	before := store.Changed()
	store.commit(t, moved(t, "a", sqlite.ByPush{}))
	select {
	case <-before:
	case <-t.Context().Done():
		t.Fatal("the commit did not wake the reader")
	}
	select {
	case <-store.Changed():
		t.Fatal("the next channel must wait for the next commit")
	default:
	}
}

func TestACorruptStreamEventIsSkippedAndReported(t *testing.T) {
	store := openStore(t)
	store.commit(t, moved(t, "a", sqlite.ByPush{}))
	store.commit(t, moved(t, "b", sqlite.ByPush{}))
	store.raw(t, "UPDATE branch_moves SET branch = '--force' WHERE cause = 'found'")
	page, err := store.StreamAfter(t.Context(), sqlite.FromStart{}, mustPage(t, 10))
	if err != nil || len(page.Events) != 1 || len(page.Corrupt) != 1 {
		t.Fatalf("got %d events, %v corrupt, %v", len(page.Events), page.Corrupt, err)
	}
}

func moved(t *testing.T, digit string, arrival sqlite.Arrival) sqlite.Batch {
	t.Helper()
	name, err := repo.ParseName("api")
	if err != nil {
		t.Fatal(err)
	}
	branch, err := repo.ParseBranch("main")
	if err != nil {
		t.Fatal(err)
	}
	commit, err := repo.ParseCommitSHA(strings.Repeat(digit, 40))
	if err != nil {
		t.Fatal(err)
	}
	return sqlite.Batch{Heads: []sqlite.BranchHead{{Repo: name, Branch: branch, Commit: commit, Arrival: arrival, At: now}}}
}

func describe(fact sqlite.StreamFact) string {
	switch f := fact.(type) {
	case sqlite.MissionMoved:
		return fmt.Sprintf("mission %s %s>%s", f.Slug, f.From, f.To)
	case sqlite.BranchFound:
		return "found " + f.To.String()[:1]
	case sqlite.BranchPushed:
		return "push " + f.From.String()[:1] + ">" + f.To.String()[:1]
	case sqlite.BranchMerged:
		return "merge " + f.From.String()[:1] + ">" + f.To.String()[:1] + " #" + f.PR.String()
	}
	return "unknown"
}
