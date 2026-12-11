package github_test

import (
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/github"
)

func TestParsePRState(t *testing.T) {
	merged, err := github.ParsePRState([]byte(`{"state":"MERGED","headRefName":"beyond/digest","headRefOid":"` + head + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	got, isMerged := merged.(github.PRMerged)
	if !isMerged || got.Branch.String() != "beyond/digest" || got.Head.String() != head {
		t.Fatalf("got %#v", merged)
	}
	open, err := github.ParsePRState([]byte(`{"state":"OPEN","headRefName":"beyond/digest","headRefOid":"` + head + `"}`))
	if err != nil || open != (github.PRNotMerged{State: "open"}) {
		t.Fatalf("got %#v, %v", open, err)
	}
	for _, raw := range []string{`{"state":"MERGED","headRefName":"-x","headRefOid":"` + head + `"}`, `{"state":"MERGED","headRefName":"a","headRefOid":"short"}`, `[`} {
		if _, err := github.ParsePRState([]byte(raw)); err == nil {
			t.Errorf("%s: want an error", raw)
		}
	}
}

func FuzzParsePRState(f *testing.F) {
	f.Add([]byte(`{"state":"MERGED","headRefName":"beyond/digest","headRefOid":"` + head + `"}`))
	f.Add([]byte(`{"state":"CLOSED"}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		state, err := github.ParsePRState(raw)
		if err != nil {
			return
		}
		switch s := state.(type) {
		case github.PRMerged:
			if s.Branch.String() == "" || len(s.Head.String()) != 40 {
				t.Fatalf("merged without a branch and head: %#v", s)
			}
		case github.PRNotMerged:
		default:
			t.Fatalf("unknown state %T", state)
		}
	})
}
