package engine

import "unicode/utf8"

type CILog struct{ tail string }

func NewCILog(raw string) CILog {
	if len(raw) <= ciLogLimit {
		return CILog{tail: raw}
	}
	start := len(raw) - ciLogLimit
	for start < len(raw) && !utf8.RuneStart(raw[start]) {
		start++
	}
	return CILog{tail: raw[start:]}
}

func (l CILog) String() string {
	return l.tail
}

const ciLogLimit = 16 << 10
