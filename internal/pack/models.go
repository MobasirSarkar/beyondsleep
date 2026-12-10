package pack

import "github.com/MobasirSarkar/beyondsleep/internal/config"

const (
	guidancePath = "beyond/guidance.md"
	guidanceName = "guidance.md"
	maxGuidance  = 64 << 10
	guidanceMode = 0o600
)

type Error struct {
	Pack string
	Err  error
}

type Loader struct {
	Base  string
	Dirs  []config.PackDir
	State string
}
