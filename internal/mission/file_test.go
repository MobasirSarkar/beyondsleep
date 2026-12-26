package mission_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

const goodFile = `---
repo: api
by: "07:00"
max_budget_usd: 12.50
after: [schema-change, mailer-setup]
---
# Daily usage digest for the team

## Why
The team asked for one morning email.

## Done when
- a digest reaches the team address at 00:00
- a broken section shows as unavailable;
  the rest still sends
* CI is green on the pull request

## Context
Jobs run on Oban.
` + "```" + `
## not a heading inside a fence
` + "```" + `

## Notes
Keep it short.
`

func TestParseGoodFile(t *testing.T) {
	file, err := mission.Parse(request(goodFile))
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string][2]string{
		"title":     {file.Title.String(), "Daily usage digest for the team"},
		"repo":      {file.Repo.String(), "api"},
		"budget":    {file.Budget.String(), "12.50"},
		"deadline":  {file.Deadline.Time().Format(time.RFC3339), "2026-12-11T07:00:00Z"},
		"done when": {strings.Join(lines(file.DoneWhen), " | "), "a digest reaches the team address at 00:00 | a broken section shows as unavailable; the rest still sends | CI is green on the pull request"},
		"after":     {file.After[0].String() + " " + file.After[1].String(), "schema-change mailer-setup"},
		"extra":     {file.Extra.String(), "## Notes\nKeep it short."},
	}
	for name, pair := range checks {
		if pair[0] != pair[1] {
			t.Errorf("%s: got %q, want %q", name, pair[0], pair[1])
		}
	}
	if !strings.Contains(file.Context.String(), "## not a heading inside a fence") {
		t.Errorf("fenced heading was split out: %q", file.Context.String())
	}
	if _, usesRepoBase := file.Base.(mission.UseRepoBase); !usesRepoBase {
		t.Errorf("base: got %#v, want UseRepoBase", file.Base)
	}
}

func TestParseUsesDefaults(t *testing.T) {
	file, err := mission.Parse(request("---\nrepo: api\n---\n# T\n## Why\nw\n## Done when\n- d\n"))
	if err != nil {
		t.Fatal(err)
	}
	if file.Budget.String() != "20.00" {
		t.Fatalf("got budget %s, want the default 20.00", file.Budget)
	}
	if _, finishFast := file.Pace.(mission.FinishFast); !finishFast {
		t.Fatalf("pace: got %#v, want the default FinishFast", file.Pace)
	}
	if got := file.Deadline.Time().Format(time.RFC3339); got != "2026-12-11T06:00:00Z" {
		t.Fatalf("deadline: got %s, want the default 06:00", got)
	}
}

func TestParseRejects(t *testing.T) {
	body := "# T\n## Why\nw\n## Done when\n- d\n"
	cases := map[string]string{
		"no front matter":     body,
		"unclosed":            "---\nrepo: api\n" + body,
		"missing repo":        "---\npace: finish fast\n---\n" + body,
		"unknown key":         "---\nrepo: api\nrun: rm -rf /\n---\n" + body,
		"duplicate key":       "---\nrepo: api\nrepo: web\n---\n" + body,
		"alias":               "---\nrepo: &r api\nbase: *r\n---\n" + body,
		"repo flag":           "---\nrepo: --upload-pack\n---\n" + body,
		"base traversal":      "---\nrepo: api\nbase: ../main\n---\n" + body,
		"base flag":           "---\nrepo: api\nbase: -f\n---\n" + body,
		"past deadline":       "---\nrepo: api\nby: 2020-01-01T00:00:00Z\n---\n" + body,
		"far deadline":        "---\nrepo: api\nby: 9999-12-31T23:59:59Z\n---\n" + body,
		"rtl title":           "---\nrepo: api\n---\n# safe\u202egnp.exe\n## Why\nw\n## Done when\n- d\n",
		"bidi in why":         "---\nrepo: api\n---\n# T\n## Why\nw\u2066x\n## Done when\n- d\n",
		"bad deadline":        "---\nrepo: api\nby: tomorrow\n---\n" + body,
		"negative budget":     "---\nrepo: api\nmax_budget_usd: -5\n---\n" + body,
		"float budget":        "---\nrepo: api\nmax_budget_usd: 1e9\n---\n" + body,
		"lives is gone":       "---\nrepo: api\nlives: 2\n---\n" + body,
		"bad pace":            "---\nrepo: api\npace: whenever\n---\n" + body,
		"after not a list":    "---\nrepo: api\nafter: first\n---\n" + body,
		"after itself":        "---\nrepo: api\nafter: [daily-digest]\n---\n" + body,
		"after twice":         "---\nrepo: api\nafter: [first, first]\n---\n" + body,
		"after a bad name":    "---\nrepo: api\nafter: [../first]\n---\n" + body,
		"after too many":      "---\nrepo: api\nafter: [a, b, c, d, e, f, g, h, i]\n---\n" + body,
		"no title":            "---\nrepo: api\n---\n## Why\nw\n## Done when\n- d\n",
		"no why":              "---\nrepo: api\n---\n# T\n## Done when\n- d\n",
		"empty why":           "---\nrepo: api\n---\n# T\n## Why\n\n## Done when\n- d\n",
		"no done when":        "---\nrepo: api\n---\n# T\n## Why\nw\n",
		"done when not list":  "---\nrepo: api\n---\n# T\n## Why\nw\n## Done when\njust text\n",
		"duplicate section":   "---\nrepo: api\n---\n# T\n## Why\nw\n## Why\nx\n## Done when\n- d\n",
		"text before section": "---\nrepo: api\n---\n# T\nstray\n## Why\nw\n## Done when\n- d\n",
		"terminal escape":     "---\nrepo: api\n---\n# T\x1b[2J\n## Why\nw\n## Done when\n- d\n",
		"invalid utf8":        "---\nrepo: api\n---\n# T\xff\n## Why\nw\n## Done when\n- d\n",
		"too large":           "---\nrepo: api\n---\n# T\n## Why\n" + strings.Repeat("x", mission.MaxFileSize) + "\n## Done when\n- d\n",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := mission.Parse(request(raw))
			if _, typed := errors.AsType[*mission.FileError](err); !typed {
				t.Fatalf("got %v, want *mission.FileError", err)
			}
		})
	}
}

func TestParseRefusesBossLevels(t *testing.T) {
	_, err := mission.Parse(request("---\nrepo: api\nboss: [prod-tag]\n---\n# T\n## Why\nw\n## Done when\n- d\n"))
	if !errors.Is(err, mission.ErrBossesNotBuilt) {
		t.Fatalf("got %v, want ErrBossesNotBuilt", err)
	}
}

func TestParseRejectsUnsetDefaults(t *testing.T) {
	unset := request(goodFile)
	unset.Defaults = mission.Defaults{}
	_, err := mission.Parse(unset)
	if _, typed := errors.AsType[*mission.FileError](err); !typed {
		t.Fatalf("got %v, want *mission.FileError", err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(goodFile)
	f.Add("---\nrepo: api\n---\n# T\n## Why\nw\n## Done when\n- d\n")
	f.Fuzz(func(t *testing.T, raw string) {
		file, err := mission.Parse(request(raw))
		if err != nil {
			return
		}
		if len(file.DoneWhen) == 0 || file.Why.String() == "" || file.Pace == nil || file.Base == nil {
			t.Fatalf("accepted an incomplete mission from %q", raw)
		}
	})
}

func request(raw string) mission.ParseRequest {
	zone, err := clock.ParseZone("UTC")
	if err != nil {
		panic(err)
	}
	by, err := clock.ParseTimeOfDay("06:00")
	if err != nil {
		panic(err)
	}
	budget, err := money.ParseUSD("20")
	if err != nil {
		panic(err)
	}
	slug, err := mission.ParseSlug("daily-digest")
	if err != nil {
		panic(err)
	}
	return mission.ParseRequest{
		Raw:      []byte(raw),
		Slug:     slug,
		Defaults: mission.Defaults{By: by, Budget: budget, Pace: mission.FinishFast{}},
		Now:      time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC),
		Zone:     zone,
	}
}

func lines(doneWhen mission.DoneWhen) []string {
	texts := make([]string, 0, len(doneWhen))
	for _, line := range doneWhen {
		texts = append(texts, line.String())
	}
	return texts
}
