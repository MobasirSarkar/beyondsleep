package mission

import "strconv"

type Lives struct{ left uint8 }

//sumtype:decl
type LifeUse interface{ isLifeUse() }

type LivesLeft struct{ Lives Lives }

type OutOfLives struct{}

func (LivesLeft) isLifeUse()  {}
func (OutOfLives) isLifeUse() {}

func ParseLives(raw int64) (Lives, error) {
	if raw < 0 || raw > maxLives {
		return Lives{}, &ParseError{Input: strconv.FormatInt(raw, 10), Reason: "lives must be between 0 and 9"}
	}
	return Lives{left: uint8(raw)}, nil
}

func ParseLivesText(raw string) (Lives, error) {
	count, err := strconv.ParseInt(raw, 10, 8)
	if err != nil {
		return Lives{}, &ParseError{Input: raw, Reason: "lives is a whole number"}
	}
	return ParseLives(count)
}

func (l Lives) Use() LifeUse {
	if l.left == 0 {
		return OutOfLives{}
	}
	return LivesLeft{Lives: Lives{left: l.left - 1}}
}

func (l Lives) Int64() int64 {
	return int64(l.left)
}

func (l Lives) String() string {
	return strconv.Itoa(int(l.left))
}

const maxLives = 9
