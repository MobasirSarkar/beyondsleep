package recap

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/theme"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

type Request struct {
	Missions []sqlite.Mission
	Repos    map[repo.Name]repo.FullName
	Bugs     map[id.Request]mission.Text
	Theme    theme.Theme
	Zone     clock.Zone
	Now      time.Time
}

type group struct {
	heading string
	lines   []string
}
