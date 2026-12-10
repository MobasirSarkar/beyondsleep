package sqlite

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/boss"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/money"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

type missionColumns struct {
	slug     string
	repo     string
	base     string
	title    string
	why      string
	doneWhen string
	context  string
	extra    string
	deadline string
	budget   string
	pace     string
	bosses   string
}

const repoBase = "repo:"
const branchBase = "branch:"

func encodeMission(file mission.File) (missionColumns, error) {
	doneWhen, err := json.Marshal(doneWhenTexts(file.DoneWhen))
	if err != nil {
		return missionColumns{}, &StoreError{Operation: "encode done when", Err: err}
	}
	bosses, err := json.Marshal(bossTexts(file.Bosses))
	if err != nil {
		return missionColumns{}, &StoreError{Operation: "encode bosses", Err: err}
	}
	base, err := encodeBase(file.Base)
	if err != nil {
		return missionColumns{}, err
	}
	pace, err := encodePace(file.Pace)
	if err != nil {
		return missionColumns{}, err
	}
	return missionColumns{
		slug:     file.Slug.String(),
		repo:     file.Repo.String(),
		base:     base,
		title:    file.Title.String(),
		why:      file.Why.String(),
		doneWhen: string(doneWhen),
		context:  file.Context.String(),
		extra:    file.Extra.String(),
		deadline: formatTime(file.Deadline.Time()),
		budget:   file.Budget.String(),
		pace:     pace,
		bosses:   string(bosses),
	}, nil
}

func decodeMission(columns missionColumns, lives mission.Lives) (mission.File, error) {
	var file mission.File
	var err error
	if file.Slug, err = mission.ParseSlug(columns.slug); err != nil {
		return mission.File{}, err
	}
	if file.Repo, err = repo.ParseName(columns.repo); err != nil {
		return mission.File{}, err
	}
	if file.Base, err = decodeBase(columns.base); err != nil {
		return mission.File{}, err
	}
	if file.Title, err = mission.ParseTitle(columns.title); err != nil {
		return mission.File{}, err
	}
	if err := decodeTexts(&file, columns); err != nil {
		return mission.File{}, err
	}
	if err := decodeLists(&file, columns); err != nil {
		return mission.File{}, err
	}
	deadline, err := parseTime(columns.deadline)
	if err != nil {
		return mission.File{}, err
	}
	file.Deadline = mission.NewDeadline(deadline)
	if file.Budget, err = money.ParseUSD(columns.budget); err != nil {
		return mission.File{}, err
	}
	if file.Pace, err = mission.ParsePace(columns.pace); err != nil {
		return mission.File{}, err
	}
	file.Lives = lives
	return file, nil
}

func decodeTexts(file *mission.File, columns missionColumns) error {
	var err error
	if file.Why, err = mission.ParseText(columns.why); err != nil {
		return err
	}
	if file.Context, err = mission.ParseText(columns.context); err != nil {
		return err
	}
	file.Extra, err = mission.ParseText(columns.extra)
	return err
}

func decodeLists(file *mission.File, columns missionColumns) error {
	var doneWhen, bosses []string
	if err := json.Unmarshal([]byte(columns.doneWhen), &doneWhen); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(columns.bosses), &bosses); err != nil {
		return err
	}
	parsedDoneWhen, err := parseDoneWhen(doneWhen)
	if err != nil {
		return err
	}
	file.DoneWhen = parsedDoneWhen
	file.Bosses = make([]boss.ID, 0, len(bosses))
	for _, raw := range bosses {
		bossID, err := boss.ParseID(raw)
		if err != nil {
			return err
		}
		file.Bosses = append(file.Bosses, bossID)
	}
	return nil
}

func encodeBase(base mission.Base) (string, error) {
	switch b := base.(type) {
	case mission.UseRepoBase:
		return repoBase, nil
	case mission.UseBranch:
		return branchBase + b.Branch.String(), nil
	}
	return "", &StoreError{Operation: "encode base", Err: fmt.Errorf("unknown base %T", base)}
}

func decodeBase(raw string) (mission.Base, error) {
	if raw == repoBase {
		return mission.UseRepoBase{}, nil
	}
	name, isBranch := strings.CutPrefix(raw, branchBase)
	if !isBranch {
		return nil, fmt.Errorf("unknown base %q", raw)
	}
	branch, err := repo.ParseBranch(name)
	if err != nil {
		return nil, err
	}
	return mission.UseBranch{Branch: branch}, nil
}

func encodePace(pace mission.Pace) (string, error) {
	switch pace.(type) {
	case mission.UseTheTime:
		return "use the time", nil
	case mission.FinishFast:
		return "finish fast", nil
	}
	return "", &StoreError{Operation: "encode pace", Err: fmt.Errorf("unknown pace %T", pace)}
}

func bossTexts(bosses []boss.ID) []string {
	texts := make([]string, 0, len(bosses))
	for _, bossID := range bosses {
		texts = append(texts, bossID.String())
	}
	return texts
}
