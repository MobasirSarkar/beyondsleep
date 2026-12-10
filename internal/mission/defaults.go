package mission

import (
	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/money"
)

type Defaults struct {
	By     clock.TimeOfDay
	Budget money.USD
	Pace   Pace
	Lives  Lives
}
