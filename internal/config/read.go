package config

import (
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/theme"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
	"github.com/MobasirSarkar/beyondsleep/pkg/yamlnode"
)

var (
	nightKeys    = []string{"start", "recap"}
	recapKeys    = []string{"file", "command"}
	orcaKeys     = []string{"cli", "players"}
	defaultsKeys = []string{"by", "max_budget_usd", "pace"}
	repoKeys     = []string{"name", "github", "base"}
)

func readZone(field yamlnode.Field, systemZone clock.Zone) (clock.Zone, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return systemZone, nil
	case yamlnode.Present:
		return text(value.Node, clock.ParseZone)
	}
	return clock.Zone{}, unreadable("timezone")
}

func readPlayers(field yamlnode.Field) (Slots, error) {
	return textOr(field, defaultPlayers, "players", ParseSlots)
}

func readNight(field yamlnode.Field) (night, error) {
	fields, err := subMap(field, "night", nightKeys)
	if err != nil {
		return night{}, err
	}
	start, err := textOr(fields.Field("start"), defaultNightStart, "night.start", clock.ParseTimeOfDay)
	if err != nil {
		return night{}, err
	}
	recapAt, err := textOr(fields.Field("recap"), defaultRecapAt, "night.recap", clock.ParseTimeOfDay)
	if err != nil {
		return night{}, err
	}
	return night{start: start, recap: recapAt}, nil
}

func readRecap(field yamlnode.Field) (recapSettings, error) {
	fields, err := subMap(field, "recap", recapKeys)
	if err != nil {
		return recapSettings{}, err
	}
	file, err := textOr(fields.Field("file"), defaultRecapFile, "recap.file", ParseFileName)
	if err != nil {
		return recapSettings{}, err
	}
	send, err := readRecapCommand(fields.Field("command"))
	if err != nil {
		return recapSettings{}, err
	}
	return recapSettings{file: file, send: send}, nil
}

func readRecapCommand(field yamlnode.Field) (RecapSend, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return KeepRecapLocal{}, nil
	case yamlnode.Present:
		args, err := textList(value.Node)
		if err != nil {
			return nil, err
		}
		command, err := ParseCommand(args)
		if err != nil {
			return nil, &FileError{Part: value.Node.Path(), Err: err}
		}
		return SendRecap{Command: command}, nil
	}
	return nil, unreadable("recap.command")
}

func readNotify(field yamlnode.Field) (Notify, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return NoNotify{}, nil
	case yamlnode.Present:
		args, err := textList(value.Node)
		if err != nil {
			return nil, err
		}
		command, err := ParseCommand(args)
		if err != nil {
			return nil, &FileError{Part: value.Node.Path(), Err: err}
		}
		return NotifyWith{Command: command}, nil
	}
	return nil, unreadable("notify")
}

func MissionDefaults() (mission.Defaults, error) {
	return readDefaults(yamlnode.Missing{})
}

func readDefaults(field yamlnode.Field) (mission.Defaults, error) {
	fields, err := subMap(field, "defaults", defaultsKeys)
	if err != nil {
		return mission.Defaults{}, err
	}
	by, err := textOr(fields.Field("by"), defaultBy, "defaults.by", clock.ParseTimeOfDay)
	if err != nil {
		return mission.Defaults{}, err
	}
	budget, err := textOr(fields.Field("max_budget_usd"), defaultBudget, "defaults.max_budget_usd", money.ParseUSD)
	if err != nil {
		return mission.Defaults{}, err
	}
	pace, err := textOr(fields.Field("pace"), defaultPace, "defaults.pace", mission.ParsePace)
	if err != nil {
		return mission.Defaults{}, err
	}
	return mission.Defaults{By: by, Budget: budget, Pace: pace}, nil
}

func readRepos(field yamlnode.Field) (Repos, error) {
	present, err := required(field, "repos")
	if err != nil {
		return nil, err
	}
	items, err := present.List()
	if err != nil {
		return nil, &FileError{Part: "repos", Err: err}
	}
	if len(items) == 0 {
		return nil, &FileError{Part: "repos", Err: fmt.Errorf("list at least one repo")}
	}
	return readRepoList(items)
}

func readFollow(field yamlnode.Field, missions Repos) (Repos, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return Repos{}, nil
	case yamlnode.Present:
		items, err := value.Node.List()
		if err != nil {
			return nil, &FileError{Part: "follow", Err: err}
		}
		follow, err := readRepoList(items)
		if err != nil {
			return nil, err
		}
		for name := range follow {
			if _, taken := missions[name]; taken {
				return nil, &FileError{Part: "follow", Err: fmt.Errorf("repo %q is already in repos, which is followed too", name)}
			}
		}
		return follow, nil
	}
	return nil, unreadable("follow")
}

func readRepoList(items []yamlnode.Node) (Repos, error) {
	repos := make(Repos, len(items))
	for _, item := range items {
		entry, err := readRepo(item)
		if err != nil {
			return nil, err
		}
		if _, duplicate := repos[entry.Name]; duplicate {
			return nil, &FileError{Part: item.Path(), Err: fmt.Errorf("repo %q appears twice", entry.Name)}
		}
		repos[entry.Name] = entry
	}
	return repos, nil
}

func readRepo(item yamlnode.Node) (Repo, error) {
	fields, err := item.Map(repoKeys)
	if err != nil {
		return Repo{}, &FileError{Part: item.Path(), Err: err}
	}
	nameNode, err := required(fields.Field("name"), item.Path()+".name")
	if err != nil {
		return Repo{}, err
	}
	name, err := text(nameNode, repo.ParseName)
	if err != nil {
		return Repo{}, err
	}
	githubNode, err := required(fields.Field("github"), item.Path()+".github")
	if err != nil {
		return Repo{}, err
	}
	fullName, err := text(githubNode, repo.ParseFullName)
	if err != nil {
		return Repo{}, err
	}
	base, err := readRepoBase(fields.Field("base"))
	if err != nil {
		return Repo{}, err
	}
	return Repo{Name: name, FullName: fullName, Base: base}, nil
}

func readRepoBase(field yamlnode.Field) (repo.BaseBranch, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return repo.DefaultBranch{}, nil
	case yamlnode.Present:
		branch, err := text(value.Node, repo.ParseBranch)
		if err != nil {
			return nil, err
		}
		return repo.NamedBranch{Branch: branch}, nil
	}
	return nil, unreadable("repos.base")
}

func readPacks(field yamlnode.Field) ([]PackDir, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return nil, nil
	case yamlnode.Present:
		items, err := value.Node.List()
		if err != nil {
			return nil, &FileError{Part: "packs", Err: err}
		}
		packs := make([]PackDir, 0, len(items))
		for _, item := range items {
			pack, err := text(item, ParsePackDir)
			if err != nil {
				return nil, err
			}
			packs = append(packs, pack)
		}
		return packs, nil
	}
	return nil, unreadable("packs")
}

func readWatch(field yamlnode.Field) (Watch, error) {
	if _, missing := field.(yamlnode.Missing); missing {
		return NoWatch{}, nil
	}
	fields, err := subMap(field, "orca", orcaKeys)
	if err != nil {
		return nil, err
	}
	node, err := required(fields.Field("cli"), "orca.cli")
	if err != nil {
		return nil, err
	}
	cli, err := text(node, ParseProgram)
	if err != nil {
		return nil, err
	}
	players, err := textOr(fields.Field("players"), defaultPlayerView, "orca.players", ParsePlayerView)
	if err != nil {
		return nil, err
	}
	return WatchInOrca{CLI: cli, Players: players}, nil
}

func readTheme(field yamlnode.Field) (theme.Theme, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return theme.Missions(), nil
	case yamlnode.Present:
		if name, err := value.Node.Text(); err == nil {
			chosen, err := theme.Named(name)
			if err != nil {
				return theme.Theme{}, &FileError{Part: "theme", Err: err}
			}
			return chosen, nil
		}
		return readCustomTheme(value.Node)
	}
	return theme.Theme{}, unreadable("theme")
}

func readCustomTheme(node yamlnode.Node) (theme.Theme, error) {
	fields, err := node.Map(theme.KeyNames())
	if err != nil {
		return theme.Theme{}, &FileError{Part: "theme", Err: err}
	}
	custom := theme.Missions()
	for _, name := range theme.KeyNames() {
		present, isPresent := fields.Field(name).(yamlnode.Present)
		if !isPresent {
			continue
		}
		word, err := text(present.Node, theme.ParseWord)
		if err != nil {
			return theme.Theme{}, err
		}
		key, err := theme.ParseKey(name)
		if err != nil {
			return theme.Theme{}, &FileError{Part: "theme", Err: err}
		}
		custom = custom.With(key, word)
	}
	return custom, nil
}

func subMap(field yamlnode.Field, part string, keys []string) (yamlnode.Map, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return yamlnode.Map{}, nil
	case yamlnode.Present:
		fields, err := value.Node.Map(keys)
		if err != nil {
			return yamlnode.Map{}, &FileError{Part: part, Err: err}
		}
		return fields, nil
	}
	return yamlnode.Map{}, unreadable(part)
}

func required(field yamlnode.Field, part string) (yamlnode.Node, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		return yamlnode.Node{}, &FileError{Part: part, Err: fmt.Errorf("required")}
	case yamlnode.Present:
		return value.Node, nil
	}
	return yamlnode.Node{}, unreadable(part)
}

func textOr[T any](field yamlnode.Field, fallback, part string, parse func(string) (T, error)) (T, error) {
	switch value := field.(type) {
	case yamlnode.Missing:
		parsed, err := parse(fallback)
		if err != nil {
			return parsed, &FileError{Part: part + " default", Err: err}
		}
		return parsed, nil
	case yamlnode.Present:
		return text(value.Node, parse)
	}
	var zero T
	return zero, unreadable(part)
}

func text[T any](node yamlnode.Node, parse func(string) (T, error)) (T, error) {
	value, err := yamlnode.ParseText(node, parse)
	if err != nil {
		return value, &FileError{Part: node.Path(), Err: err}
	}
	return value, nil
}

func textList(node yamlnode.Node) ([]string, error) {
	items, err := node.List()
	if err != nil {
		return nil, &FileError{Part: node.Path(), Err: err}
	}
	texts := make([]string, 0, len(items))
	for _, item := range items {
		value, err := item.Text()
		if err != nil {
			return nil, &FileError{Part: item.Path(), Err: err}
		}
		texts = append(texts, value)
	}
	return texts, nil
}

func unreadable(part string) error {
	return &FileError{Part: part, Err: fmt.Errorf("unreadable")}
}
