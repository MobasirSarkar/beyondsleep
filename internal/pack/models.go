package pack

import (
	"errors"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
)

const (
	guidancePath = "beyond/guidance.md"
	guidanceName = "guidance.md"
	bossesPath   = "beyond/bosses.yaml"
	maxGuidance  = 64 << 10
	guidanceMode = 0o600
)

// ErrBossesNotBuilt refuses a pack whose deny rules would be ignored.
var ErrBossesNotBuilt = errors.New(bossesPath + " is not read yet, so its deny rules would do nothing; remove it and block those commands with a PreToolUse hook")

type Error struct {
	Pack string
	Err  error
}

type Loader struct {
	Base  string
	Dirs  []config.PackDir
	State string
}
