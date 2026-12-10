package config

import (
	"fmt"
	"unicode/utf8"

	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/theme"
	"github.com/MobasirSarkar/beyondsleep/internal/yamlnode"
)

type Config struct {
	Zone       clock.Zone
	Players    Slots
	NightStart clock.TimeOfDay
	RecapAt    clock.TimeOfDay
	RecapFile  FileName
	RecapSend  RecapSend
	Defaults   mission.Defaults
	Repos      Repos
	Packs      []PackDir
	Theme      theme.Theme
}

type FileError struct {
	Part string
	Err  error
}

func (e *FileError) Error() string {
	return fmt.Sprintf("beyond.yaml: %s: %v", e.Part, e.Err)
}

func (e *FileError) Unwrap() error {
	return e.Err
}

const MaxFileSize = 64 << 10

var topLevelKeys = []string{"timezone", "players", "night", "recap", "defaults", "repos", "packs", "theme"}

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
	packs, err := readPacks(fields.Field("packs"))
	if err != nil {
		return Config{}, err
	}
	chosenTheme, err := readTheme(fields.Field("theme"))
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
		Packs:      packs,
		Theme:      chosenTheme,
	}, nil
}
