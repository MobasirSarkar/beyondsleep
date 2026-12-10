package engine

import "unicode/utf8"

type CILog struct{ tail string }

func NewCILog(raw string) CILog {
	return CILog{tail: lastBytes(raw, ciLogLimit)}
}

func (l CILog) String() string {
	return l.tail
}

func (l CILog) Tail(limit int) string {
	return lastBytes(l.tail, limit)
}

func lastBytes(raw string, limit int) string {
	if len(raw) <= limit {
		return raw
	}
	start := len(raw) - limit
	for start < len(raw) && !utf8.RuneStart(raw[start]) {
		start++
	}
	return raw[start:]
}

const ciLogLimit = 16 << 10
