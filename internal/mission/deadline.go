package mission

import "time"

func (DeadlineAhead) isDeadlineCheck()   {}
func (DeadlinePassed) isDeadlineCheck()  {}
func (DeadlineMissing) isDeadlineCheck() {}

func NewDeadline(at time.Time) Deadline {
	return Deadline{at: at}
}

func (d Deadline) Check(now time.Time) DeadlineCheck {
	if d.at.IsZero() {
		return DeadlineMissing{}
	}
	if now.Before(d.at) {
		return DeadlineAhead{Left: d.at.Sub(now)}
	}
	return DeadlinePassed{By: now.Sub(d.at)}
}

func (d Deadline) Time() time.Time {
	return d.at
}
