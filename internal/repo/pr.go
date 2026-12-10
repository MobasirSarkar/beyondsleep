package repo

import "strconv"

func ParsePRNumber(raw int64) (PRNumber, error) {
	if raw < 1 || raw > maxPRNumber {
		return PRNumber{}, &ParseError{Input: strconv.FormatInt(raw, 10), Reason: "not a pull request number"}
	}
	return PRNumber{value: uint32(raw)}, nil
}

func (n PRNumber) Int64() int64 {
	return int64(n.value)
}

func (n PRNumber) String() string {
	return strconv.FormatUint(uint64(n.value), 10)
}
