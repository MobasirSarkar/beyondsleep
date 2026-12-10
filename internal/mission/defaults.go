package mission

import (
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

type Defaults struct {
	By     clock.TimeOfDay
	Budget money.USD
	Pace   Pace
	Lives  Lives
}
