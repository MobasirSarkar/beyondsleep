package mission

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/MobasirSarkar/beyondsleep/internal/boss"
	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/money"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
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

type frontMatter struct {
	Repo         yaml.Node `yaml:"repo"`
	Base         yaml.Node `yaml:"base"`
	By           yaml.Node `yaml:"by"`
	MaxBudgetUSD yaml.Node `yaml:"max_budget_usd"`
	Pace         yaml.Node `yaml:"pace"`
	Lives        yaml.Node `yaml:"lives"`
	Boss         yaml.Node `yaml:"boss"`
}

func parseFrontMatter(head string, request ParseRequest) (settings, error) {
	var raw frontMatter
	decoder := yaml.NewDecoder(strings.NewReader(head))
	decoder.KnownFields(true)
	if err := decoder.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return settings{}, &FileError{Part: "front matter", Err: err}
	}
	return readSettings(raw, request)
}

func readSettings(raw frontMatter, request ParseRequest) (settings, error) {
	repoName, err := readRepo(raw.Repo)
	if err != nil {
		return settings{}, err
	}
	base, err := readBase(raw.Base)
	if err != nil {
		return settings{}, err
	}
	deadline, err := readDeadline(raw.By, request)
	if err != nil {
		return settings{}, err
	}
	budget, err := readBudget(raw.MaxBudgetUSD, request.Defaults.Budget)
	if err != nil {
		return settings{}, err
	}
	pace, err := readPace(raw.Pace, request.Defaults.Pace)
	if err != nil {
		return settings{}, err
	}
	lives, err := readLives(raw.Lives, request.Defaults.Lives)
	if err != nil {
		return settings{}, err
	}
	bosses, err := readBosses(raw.Boss)
	if err != nil {
		return settings{}, err
	}
	return settings{repo: repoName, base: base, deadline: deadline, budget: budget, pace: pace, lives: lives, bosses: bosses}, nil
}

func readRepo(node yaml.Node) (repo.Name, error) {
	if isAbsent(node) {
		return repo.Name{}, fieldError("repo", fmt.Errorf("required"))
	}
	text, err := scalar("repo", node)
	if err != nil {
		return repo.Name{}, err
	}
	name, err := repo.ParseName(text)
	return name, wrapField("repo", err)
}

func readBase(node yaml.Node) (Base, error) {
	if isAbsent(node) {
		return UseRepoBase{}, nil
	}
	text, err := scalar("base", node)
	if err != nil {
		return nil, err
	}
	branch, err := repo.ParseBranch(text)
	if err != nil {
		return nil, wrapField("base", err)
	}
	return UseBranch{Branch: branch}, nil
}

func readDeadline(node yaml.Node, request ParseRequest) (Deadline, error) {
	if isAbsent(node) {
		return NewDeadline(request.Defaults.By.Next(request.Now, request.Zone)), nil
	}
	text, err := scalar("by", node)
	if err != nil {
		return Deadline{}, err
	}
	return resolveBy(text, request)
}

func resolveBy(text string, request ParseRequest) (Deadline, error) {
	if timeOfDay, err := clock.ParseTimeOfDay(text); err == nil {
		return NewDeadline(timeOfDay.Next(request.Now, request.Zone)), nil
	}
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return Deadline{}, fieldError("by", fmt.Errorf("%q: use HH:MM or an RFC 3339 time", text))
	}
	if !at.After(request.Now) {
		return Deadline{}, fieldError("by", fmt.Errorf("%q is in the past", text))
	}
	return NewDeadline(at), nil
}

func readBudget(node yaml.Node, fallback money.USD) (money.USD, error) {
	if isAbsent(node) {
		return fallback, nil
	}
	text, err := scalar("max_budget_usd", node)
	if err != nil {
		return money.USD{}, err
	}
	budget, err := money.ParseUSD(text)
	return budget, wrapField("max_budget_usd", err)
}

func readPace(node yaml.Node, fallback Pace) (Pace, error) {
	if isAbsent(node) {
		return fallback, nil
	}
	text, err := scalar("pace", node)
	if err != nil {
		return nil, err
	}
	pace, err := ParsePace(text)
	return pace, wrapField("pace", err)
}

func readLives(node yaml.Node, fallback Lives) (Lives, error) {
	if isAbsent(node) {
		return fallback, nil
	}
	text, err := scalar("lives", node)
	if err != nil {
		return Lives{}, err
	}
	count, err := strconv.ParseInt(text, 10, 8)
	if err != nil {
		return Lives{}, fieldError("lives", fmt.Errorf("%q is not a whole number", text))
	}
	lives, err := ParseLives(count)
	return lives, wrapField("lives", err)
}

func readBosses(node yaml.Node) ([]boss.ID, error) {
	if isAbsent(node) {
		return nil, nil
	}
	if node.Kind != yaml.SequenceNode || node.Anchor != "" {
		return nil, fieldError("boss", fmt.Errorf("use a list such as [prod-tag]"))
	}
	bosses := make([]boss.ID, 0, len(node.Content))
	for _, item := range node.Content {
		text, err := scalar("boss", *item)
		if err != nil {
			return nil, err
		}
		id, err := boss.ParseID(text)
		if err != nil {
			return nil, wrapField("boss", err)
		}
		bosses = append(bosses, id)
	}
	return bosses, nil
}

func isAbsent(node yaml.Node) bool {
	return node.Kind == 0
}

func scalar(field string, node yaml.Node) (string, error) {
	if node.Kind != yaml.ScalarNode || node.Anchor != "" || node.Tag == "!!null" {
		return "", fieldError(field, fmt.Errorf("use a single plain value"))
	}
	return node.Value, nil
}

func fieldError(field string, err error) error {
	return &FileError{Part: "front matter: " + field, Err: err}
}

func wrapField(field string, err error) error {
	if err == nil {
		return nil
	}
	return fieldError(field, err)
}
