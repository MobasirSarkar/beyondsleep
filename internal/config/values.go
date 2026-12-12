package config

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

func (NoWatch) isWatch()     {}
func (WatchInOrca) isWatch() {}

func (PlayersInLog) isPlayerView() {}
func (PlayersInTab) isPlayerView() {}

func (KeepRecapLocal) isRecapSend() {}
func (SendRecap) isRecapSend()      {}

func (NoNotify) isNotify()   {}
func (NotifyWith) isNotify() {}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%q: %s", e.Input, e.Reason)
}

func ParseSlots(raw string) (Slots, error) {
	count, err := strconv.Atoi(raw)
	if err != nil || count < 1 || count > maxSlots {
		return Slots{}, &ParseError{Input: raw, Reason: "players is a whole number from 1 to 16"}
	}
	return Slots{count: count}, nil
}

func (s Slots) Count() int {
	return s.count
}

func ParseFileName(raw string) (FileName, error) {
	if raw == "" || len(raw) > maxFileNameLength || raw[0] == '.' || raw[0] == '-' ||
		strings.IndexFunc(raw, func(char rune) bool { return !isFileNameChar(char) }) >= 0 {
		return FileName{}, &ParseError{Input: raw, Reason: "use a file name of a-z, A-Z, 0-9, . _ - with no folders"}
	}
	return FileName{name: raw}, nil
}

func (f FileName) String() string {
	return f.name
}

func ParsePackDir(raw string) (PackDir, error) {
	cleaned := filepath.Clean(raw)
	if !filepath.IsLocal(cleaned) || strings.HasPrefix(cleaned, "-") || strings.IndexFunc(cleaned, unicode.IsControl) >= 0 {
		return PackDir{}, &ParseError{Input: raw, Reason: "use a folder inside the base repo"}
	}
	return PackDir{path: cleaned}, nil
}

func (p PackDir) String() string {
	return p.path
}

func ParseCommand(raw []string) (Command, error) {
	if len(raw) == 0 || len(raw) > maxCommandArgs {
		return Command{}, &ParseError{Input: strings.Join(raw, " "), Reason: "use a list of 1 to 32 arguments"}
	}
	for _, arg := range raw {
		if arg == "" || len(arg) > maxCommandArgLength || strings.IndexFunc(arg, unicode.IsControl) >= 0 {
			return Command{}, &ParseError{Input: arg, Reason: "each argument has 1 to 1024 characters and no control characters"}
		}
	}
	if strings.HasPrefix(raw[0], "-") {
		return Command{}, &ParseError{Input: raw[0], Reason: "the program cannot start with -"}
	}
	return Command{program: raw[0], args: append([]string(nil), raw[1:]...)}, nil
}

func (c Command) Program() string {
	return c.program
}

func (c Command) Args() []string {
	return append([]string(nil), c.args...)
}

func ParseProgram(raw string) (Program, error) {
	if !filepath.IsAbs(raw) || filepath.Clean(raw) != raw || len(raw) > maxProgramLength || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return Program{}, &ParseError{Input: raw, Reason: "use the absolute path of a program"}
	}
	return Program{path: raw}, nil
}

func (p Program) String() string {
	return p.path
}

func ParsePlayerView(raw string) (PlayerView, error) {
	switch raw {
	case "log":
		return PlayersInLog{}, nil
	case "tab":
		return PlayersInTab{}, nil
	}
	return nil, &ParseError{Input: raw, Reason: "orca.players is tab or log"}
}

func isFileNameChar(char rune) bool {
	return ('a' <= char && char <= 'z') || ('A' <= char && char <= 'Z') || ('0' <= char && char <= '9') || strings.ContainsRune("._-", char)
}
