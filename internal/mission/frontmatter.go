package mission

import (
	"fmt"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/boss"
	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/money"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/yamlnode"
)

type settings struct {
	repo     repo.Name
	base     Base
	deadline Deadline
	budget   money.USD
	pace     Pace
	lives    Lives
	bosses   []boss.ID
}

var frontMatterKeys = []string{"repo", "base", "by", "max_budget_usd", "pace", "lives", "boss"}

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
	lives, err := readLives(fields.Field("lives"), request.Defaults.Lives)
	if err != nil {
		return settings{}, err
	}
	bosses, err := readBosses(fields.Field("boss"))
	if err != nil {
		return settings{}, err
	}
	return settings{repo: repoName, base: base, deadline: deadline, budget: budget, pace: pace, lives: lives, bosses: bosses}, nil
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
		return parseText(value.Node, func(text string) (Deadline, error) { return resolveBy(text, request) })
	}
	return Deadline{}, fieldError("by", fmt.Errorf("unreadable"))
}

const MaxHorizon = 30 * 24 * time.Hour

func resolveBy(text string, request ParseRequest) (Deadline, error) {
	if timeOfDay, err := clock.ParseTimeOfDay(text); err == nil {
		return NewDeadline(timeOfDay.Next(request.Now, request.Zone)), nil
	}
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return Deadline{}, fmt.Errorf("%q: use HH:MM or an RFC 3339 time", text)
	}
	if !at.After(request.Now) {
		return Deadline{}, fmt.Errorf("%q is in the past", text)
	}
	if at.After(request.Now.Add(MaxHorizon)) {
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

func readLives(field yamlnode.Field, fallback Lives) (Lives, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return fallback, nil
	case yamlnode.Present:
		return parseText(value.Node, ParseLivesText)
	}
	return Lives{}, fieldError("lives", fmt.Errorf("unreadable"))
}

func readBosses(field yamlnode.Field) ([]boss.ID, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return nil, nil
	case yamlnode.Present:
		return parseBossList(value.Node)
	}
	return nil, fieldError("boss", fmt.Errorf("unreadable"))
}

func parseBossList(node yamlnode.Node) ([]boss.ID, error) {
	items, err := node.List()
	if err != nil {
		return nil, fieldError("boss", err)
	}
	bosses := make([]boss.ID, 0, len(items))
	for _, item := range items {
		id, err := parseText(item, boss.ParseID)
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
