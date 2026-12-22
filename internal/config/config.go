package config

import (
	"fmt"
	"unicode/utf8"

	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/yamlnode"
)

var topLevelKeys = []string{"timezone", "players", "night", "recap", "defaults", "repos", "follow", "packs", "theme", "orca", "notify"}

func (e *FileError) Error() string {
	return fmt.Sprintf("beyond.yaml: %s: %v", e.Part, e.Err)
}

func (e *FileError) Unwrap() error {
	return e.Err
}

func Parse(raw []byte, systemZone clock.Zone) (Config, error) {
	if len(raw) > MaxFileSize {
		return Config{}, &FileError{Part: "size", Err: fmt.Errorf("larger than %d bytes", MaxFileSize)}
	}
	if !utf8.Valid(raw) {
		return Config{}, &FileError{Part: "encoding", Err: fmt.Errorf("not valid UTF-8")}
	}
	fields, err := yamlnode.ParseDocument(string(raw), topLevelKeys)
	if err != nil {
		return Config{}, &FileError{Part: "document", Err: err}
	}
	return readConfig(fields, systemZone)
}

func readConfig(fields yamlnode.Map, systemZone clock.Zone) (Config, error) {
	zone, err := readZone(fields.Field("timezone"), systemZone)
	if err != nil {
		return Config{}, err
	}
	players, err := readPlayers(fields.Field("players"))
	if err != nil {
		return Config{}, err
	}
	night, err := readNight(fields.Field("night"))
	if err != nil {
		return Config{}, err
	}
	recap, err := readRecap(fields.Field("recap"))
	if err != nil {
		return Config{}, err
	}
	defaults, err := readDefaults(fields.Field("defaults"))
	if err != nil {
		return Config{}, err
	}
	repos, err := readRepos(fields.Field("repos"))
	if err != nil {
		return Config{}, err
	}
	follow, err := readFollow(fields.Field("follow"), repos)
	if err != nil {
		return Config{}, err
	}
	packs, err := readPacks(fields.Field("packs"))
	if err != nil {
		return Config{}, err
	}
	chosenTheme, err := readTheme(fields.Field("theme"))
	if err != nil {
		return Config{}, err
	}
	watch, err := readWatch(fields.Field("orca"))
	if err != nil {
		return Config{}, err
	}
	notify, err := readNotify(fields.Field("notify"))
	if err != nil {
		return Config{}, err
	}
	return Config{
		Zone:       zone,
		Players:    players,
		NightStart: night.start,
		RecapAt:    night.recap,
		RecapFile:  recap.file,
		RecapSend:  recap.send,
		Defaults:   defaults,
		Repos:      repos,
		Follow:     follow,
		Packs:      packs,
		Theme:      chosenTheme,
		Watch:      watch,
		Notify:     notify,
	}, nil
}
