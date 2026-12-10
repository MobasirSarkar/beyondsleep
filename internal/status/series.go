package status

import (
	"fmt"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

func nightSeries(req Request) ([]Night, error) {
	latest := req.NightStarts.Latest(req.Now, req.Zone)
	starts := make([]time.Time, Nights)
	nights := make([]Night, Nights)
	for k := range Nights {
		starts[k] = latest.AddDate(0, 0, k-(Nights-1))
		nights[k].Starts = stamp(starts[k])
	}
	for _, fact := range req.Facts.Facts {
		k := bucketOf(starts, fact.At)
		if k < 0 {
			continue
		}
		switch fact.To.String() {
		case "won":
			nights[k].Clears++
		case "stuck":
			nights[k].Stuck++
		case "failed":
			nights[k].Failed++
		}
		nights[k].LivesLost += livesLost(fact)
	}
	return nights, nil
}

func hourSeries(req Request) ([]Hour, error) {
	local := req.Now.In(req.Zone.Location())
	current := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, req.Zone.Location())
	starts := make([]time.Time, Hours)
	hours := make([]Hour, Hours)
	for k := range Hours {
		starts[k] = current.Add(time.Duration(k-(Hours-1)) * time.Hour)
		hours[k].Starts = stamp(starts[k])
	}
	for _, span := range req.Runs.Spans {
		end := req.Now
		switch e := span.Ending.(type) {
		case sqlite.EndedAt:
			end = e.At
		case sqlite.StillOpen:
		default:
			return nil, fmt.Errorf("status: unknown run ending %T", span.Ending)
		}
		for k, start := range starts {
			minutes := overlap(span.Started, end, start, start.Add(time.Hour)).Minutes()
			if minutes <= 0 {
				continue
			}
			switch span.Kind.(type) {
			case sqlite.PlayRun:
				hours[k].PlayerMinutes += minutes
			case sqlite.CheckpointRun:
				hours[k].CheckpointMinutes += minutes
			default:
				return nil, fmt.Errorf("status: unknown run kind %T", span.Kind)
			}
		}
	}
	return hours, nil
}

func livesLost(fact sqlite.StateFact) int64 {
	after, knownAfter := fact.Lives.(sqlite.KnownLives)
	before, knownBefore := fact.Before.(sqlite.KnownLives)
	if !knownAfter || !knownBefore {
		return 0
	}
	return max(0, before.Lives.Int64()-after.Lives.Int64())
}

func bucketOf(starts []time.Time, at time.Time) int {
	for k := len(starts) - 1; k >= 0; k-- {
		if !at.Before(starts[k]) {
			return k
		}
	}
	return -1
}

func overlap(aStart, aEnd, bStart, bEnd time.Time) time.Duration {
	start, end := aStart, aEnd
	if bStart.After(start) {
		start = bStart
	}
	if bEnd.Before(end) {
		end = bEnd
	}
	return max(0, end.Sub(start))
}
