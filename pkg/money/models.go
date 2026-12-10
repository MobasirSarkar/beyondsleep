package money

const maxDollars = 10_000

type USD struct{ cents int64 }

type ParseError struct {
	Input  string
	Reason string
}
