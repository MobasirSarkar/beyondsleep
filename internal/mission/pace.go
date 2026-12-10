package mission

//sumtype:decl
type Pace interface{ isPace() }

type UseTheTime struct{}

type FinishFast struct{}

func (UseTheTime) isPace() {}
func (FinishFast) isPace() {}

func ParsePace(raw string) (Pace, error) {
	switch raw {
	case "use the time":
		return UseTheTime{}, nil
	case "finish fast":
		return FinishFast{}, nil
	}
	return nil, &ParseError{Input: raw, Reason: `pace is "use the time" or "finish fast"`}
}
