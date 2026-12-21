package mission

import (
	"fmt"
	"slices"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
	"github.com/MobasirSarkar/beyondsleep/pkg/yamlnode"
)

var frontMatterKeys = []string{"repo", "base", "by", "max_budget_usd", "pace", "boss", "after"}

func parseFrontMatter(head string, request ParseRequest) (settings, error) {
	fields, err := yamlnode.ParseDocument(head, frontMatterKeys)
	if err != nil {
		return settings{}, &FileError{Part: "front matter", Err: err}
	}
	repoName, err := readRepo(fields.Field("repo"))
	if err != nil {
		return settings{}, err
	}
	base, err := readBase(fields.Field("base"))
	if err != nil {
		return settings{}, err
	}
	deadline, err := readDeadline(fields.Field("by"), request)
	if err != nil {
		return settings{}, err
	}
	budget, err := readBudget(fields.Field("max_budget_usd"), request.Defaults.Budget)
	if err != nil {
		return settings{}, err
	}
	pace, err := readPace(fields.Field("pace"), request.Defaults.Pace)
	if err != nil {
		return settings{}, err
	}
	bosses, err := readBosses(fields.Field("boss"))
	if err != nil {
		return settings{}, err
	}
	after, err := readAfter(fields.Field("after"), request.Slug)
	if err != nil {
		return settings{}, err
	}
	return settings{repo: repoName, base: base, deadline: deadline, budget: budget, pace: pace, bosses: bosses, after: after}, nil
}

func readRepo(field yamlnode.Field) (repo.Name, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return repo.Name{}, fieldError("repo", fmt.Errorf("required"))
	case yamlnode.Present:
		return parseText(value.Node, repo.ParseName)
	}
	return repo.Name{}, fieldError("repo", fmt.Errorf("unreadable"))
}

func readBase(field yamlnode.Field) (Base, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return UseRepoBase{}, nil
	case yamlnode.Present:
		branch, err := parseText(value.Node, repo.ParseBranch)
		if err != nil {
			return nil, err
		}
		return UseBranch{Branch: branch}, nil
	}
	return nil, fieldError("base", fmt.Errorf("unreadable"))
}

func readDeadline(field yamlnode.Field, request ParseRequest) (Deadline, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return NewDeadline(request.Defaults.By.Next(request.Now, request.Zone)), nil
	case yamlnode.Present:
		return parseText(value.Node, func(text string) (Deadline, error) { return ResolveBy(text, request.Now, request.Zone) })
	}
	return Deadline{}, fieldError("by", fmt.Errorf("unreadable"))
}

// ResolveBy reads a deadline as a mission's by: field gives it: HH:MM, the
// next such time, or an RFC 3339 time within MaxHorizon.
func ResolveBy(text string, now time.Time, zone clock.Zone) (Deadline, error) {
	if timeOfDay, err := clock.ParseTimeOfDay(text); err == nil {
		return NewDeadline(timeOfDay.Next(now, zone)), nil
	}
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return Deadline{}, fmt.Errorf("%q: use HH:MM or an RFC 3339 time", text)
	}
	if !at.After(now) {
		return Deadline{}, fmt.Errorf("%q is in the past", text)
	}
	if at.After(now.Add(MaxHorizon)) {
		return Deadline{}, fmt.Errorf("%q is more than %d days away", text, int(MaxHorizon.Hours()/24))
	}
	return NewDeadline(at), nil
}

func readBudget(field yamlnode.Field, fallback money.USD) (money.USD, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return fallback, nil
	case yamlnode.Present:
		return parseText(value.Node, money.ParseUSD)
	}
	return money.USD{}, fieldError("max_budget_usd", fmt.Errorf("unreadable"))
}

func readPace(field yamlnode.Field, fallback Pace) (Pace, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return fallback, nil
	case yamlnode.Present:
		return parseText(value.Node, ParsePace)
	}
	return nil, fieldError("pace", fmt.Errorf("unreadable"))
}

func readBosses(field yamlnode.Field) ([]BossID, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return nil, nil
	case yamlnode.Present:
		return parseBossList(value.Node)
	}
	return nil, fieldError("boss", fmt.Errorf("unreadable"))
}

// maxAfter keeps a mission's wait list short enough to read; a longer chain
// is a plan that wants splitting into stages.
const maxAfter = 8

func readAfter(field yamlnode.Field, self Slug) ([]Slug, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return nil, nil
	case yamlnode.Present:
		return parseAfterList(value.Node, self)
	}
	return nil, fieldError("after", fmt.Errorf("unreadable"))
}

func parseAfterList(node yamlnode.Node, self Slug) ([]Slug, error) {
	items, err := node.List()
	if err != nil {
		return nil, fieldError("after", err)
	}
	if len(items) > maxAfter {
		return nil, fieldError("after", fmt.Errorf("%d missions; at most %d", len(items), maxAfter))
	}
	after := make([]Slug, 0, len(items))
	for _, item := range items {
		slug, err := parseText(item, ParseSlug)
		if err != nil {
			return nil, err
		}
		if slug == self {
			return nil, fieldError("after", fmt.Errorf("a mission cannot wait for itself"))
		}
		if slices.Contains(after, slug) {
			return nil, fieldError("after", fmt.Errorf("%s is listed twice", slug))
		}
		after = append(after, slug)
	}
	return after, nil
}

func parseBossList(node yamlnode.Node) ([]BossID, error) {
	items, err := node.List()
	if err != nil {
		return nil, fieldError("boss", err)
	}
	bosses := make([]BossID, 0, len(items))
	for _, item := range items {
		id, err := parseText(item, ParseBossID)
		if err != nil {
			return nil, err
		}
		bosses = append(bosses, id)
	}
	return bosses, nil
}

func parseText[T any](node yamlnode.Node, parse func(string) (T, error)) (T, error) {
	value, err := yamlnode.ParseText(node, parse)
	if err != nil {
		return value, fieldError(node.Path(), err)
	}
	return value, nil
}

func fieldError(field string, err error) error {
	return &FileError{Part: "front matter: " + field, Err: err}
}
