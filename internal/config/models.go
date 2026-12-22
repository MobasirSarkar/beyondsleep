package config

import (
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/theme"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
)

const MaxFileSize = 64 << 10

const (
	defaultPlayers    = "2"
	defaultNightStart = "23:00"
	defaultRecapAt    = "08:30"
	defaultRecapFile  = "recap.md"
	defaultBy         = "07:00"
	defaultBudget     = "20"
	defaultPace       = "use the time"
	defaultPlayerView = "tab"
)

const (
	maxSlots            = 16
	maxFileNameLength   = 100
	maxCommandArgs      = 32
	maxCommandArgLength = 1024
	maxProgramLength    = 4096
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
	// Follow holds repos whose branch moves are events but that no mission can use.
	Follow Repos
	Packs  []PackDir
	Theme  theme.Theme
	Watch  Watch
	Notify Notify
}

type FileError struct {
	Part string
	Err  error
}

type night struct {
	start clock.TimeOfDay
	recap clock.TimeOfDay
}

type recapSettings struct {
	file FileName
	send RecapSend
}

type Repo struct {
	Name     repo.Name
	FullName repo.FullName
	Base     repo.BaseBranch
}

type Repos map[repo.Name]Repo

type UnknownRepoError struct{ Name repo.Name }

type Slots struct{ count int }

type FileName struct{ name string }

type PackDir struct{ path string }

type Command struct {
	program string
	args    []string
}

//sumtype:decl
type RecapSend interface{ isRecapSend() }

type KeepRecapLocal struct{}

type SendRecap struct{ Command Command }

//sumtype:decl
type Notify interface{ isNotify() }

type NoNotify struct{}

// NotifyWith runs Command on each mission state change.
type NotifyWith struct{ Command Command }

//sumtype:decl
type Watch interface{ isWatch() }

type NoWatch struct{}

type WatchInOrca struct {
	CLI     Program
	Players PlayerView
}

// PlayerView says what an Orca tab shows for a player.
//
//sumtype:decl
type PlayerView interface{ isPlayerView() }

// PlayersInLog runs Claude headless and shows its run log in the tab.
type PlayersInLog struct{}

// PlayersInTab runs Claude Code itself in the tab.
type PlayersInTab struct{}

type Program struct{ path string }

type ParseError struct {
	Input  string
	Reason string
}
