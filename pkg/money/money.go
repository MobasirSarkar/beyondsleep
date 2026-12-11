package money

import (
	"fmt"
	"strconv"
	"strings"
)

func (e *ParseError) Error() string {
	return fmt.Sprintf("money: %q: %s", e.Input, e.Reason)
}

func ParseUSD(raw string) (USD, error) {
	amount, err := ParseCost(raw)
	if err != nil {
		return USD{}, err
	}
	if amount.cents == 0 {
		return USD{}, &ParseError{Input: raw, Reason: "use more than 0 dollars"}
	}
	return amount, nil
}

// ParseCost also takes 0: a run can cost nothing.
func ParseCost(raw string) (USD, error) {
	whole, fraction, _ := strings.Cut(raw, ".")
	if whole == "" || len(fraction) > 2 || !isDigits(whole) || !isDigits(fraction) {
		return USD{}, &ParseError{Input: raw, Reason: "use dollars such as 20 or 12.50"}
	}
	dollars, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || dollars > maxDollars {
		return USD{}, &ParseError{Input: raw, Reason: "use at most 10000 dollars"}
	}
	cents := dollars*100 + fractionCents(fraction)
	if cents > maxDollars*100 {
		return USD{}, &ParseError{Input: raw, Reason: "use at most 10000 dollars"}
	}
	return USD{cents: cents}, nil
}

func FromCents(cents int64) (USD, error) {
	if cents < 0 || cents > maxDollars*100 {
		return USD{}, &ParseError{Input: strconv.FormatInt(cents, 10), Reason: "cents must be from 0 to 1000000"}
	}
	return USD{cents: cents}, nil
}

func (u USD) Cents() int64 {
	return u.cents
}

// Plus stops at the largest amount instead of overflowing.
func (u USD) Plus(other USD) USD {
	return USD{cents: min(u.cents+other.cents, maxDollars*100)}
}

// Minus stops at zero: nothing is left once more was spent than allowed.
func (u USD) Minus(other USD) USD {
	return USD{cents: max(u.cents-other.cents, 0)}
}

func (u USD) Less(other USD) bool {
	return u.cents < other.cents
}

func (u USD) String() string {
	return fmt.Sprintf("%d.%02d", u.cents/100, u.cents%100)
}

func isDigits(raw string) bool {
	return strings.IndexFunc(raw, func(char rune) bool { return char < '0' || char > '9' }) < 0
}

func fractionCents(fraction string) int64 {
	padded := (fraction + "00")[:2]
	cents, _ := strconv.ParseInt(padded, 10, 64)
	return cents
}
