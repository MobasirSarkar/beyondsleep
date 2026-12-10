package query

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Query struct {
	Search  string
	Filters []Filter
	Sort    Sort
	Page    int
	Size    int
}

type Filter struct {
	Key   string
	Match Match
}

//sumtype:decl
type Match interface{ isMatch() }

type AnyOf struct{ Values []string }

type Contains struct{ Text string }

type DayRange struct {
	From Bound[time.Time]
	To   Bound[time.Time]
}

type NumberRange struct {
	Min Bound[int64]
	Max Bound[int64]
}

func (AnyOf) isMatch()       {}
func (Contains) isMatch()    {}
func (DayRange) isMatch()    {}
func (NumberRange) isMatch() {}

type Bound[V any] struct {
	value V
	set   Presence
}

//sumtype:decl
type Presence interface{ isPresence() }

type Set struct{}

type Unset struct{}

func (Set) isPresence()   {}
func (Unset) isPresence() {}

func At[V any](value V) Bound[V] {
	return Bound[V]{value: value, set: Set{}}
}

func (b Bound[V]) Value() (V, bool) {
	_, isSet := b.set.(Set)
	return b.value, isSet
}

//sumtype:decl
type Sort interface{ isSort() }

type NewestFirst struct{}

type ByField struct {
	Key       string
	Direction Direction
}

//sumtype:decl
type Direction interface{ isDirection() }

type Ascending struct{}

type Descending struct{}

func (NewestFirst) isSort()     {}
func (ByField) isSort()         {}
func (Ascending) isDirection()  {}
func (Descending) isDirection() {}

type Error struct {
	Key    string
	Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Key, e.Reason)
}

var Sizes = []int{10, 25, 50, 100}

const (
	DefaultSize = 25
	maxValues   = 50
	maxText     = 200
	dayLayout   = time.DateOnly
)

func Parse[T any](entity Entity[T], values url.Values) (Query, error) {
	parsed := Query{Sort: NewestFirst{}, Page: 1, Size: DefaultSize}
	ranges := map[string]Match{}
	keys := slices.Sorted(func(yield func(string) bool) {
		for key := range values {
			if !yield(key) {
				return
			}
		}
	})
	for _, key := range keys {
		raw := values[key]
		if len(raw) > maxValues {
			return Query{}, &Error{Key: key, Reason: "too many values"}
		}
		single := raw[len(raw)-1]
		if len(single) > maxText {
			return Query{}, &Error{Key: key, Reason: "too long"}
		}
		switch key {
		case "q":
			parsed.Search = strings.TrimSpace(single)
		case "sort":
			sort, err := parseSort(entity, single)
			if err != nil {
				return Query{}, err
			}
			parsed.Sort = sort
		case "page":
			page, err := strconv.Atoi(single)
			if err != nil || page < 1 || page > 1_000_000 {
				return Query{}, &Error{Key: key, Reason: "use a page number from 1"}
			}
			parsed.Page = page
		case "size":
			size, err := strconv.Atoi(single)
			if err != nil || !slices.Contains(Sizes, size) {
				return Query{}, &Error{Key: key, Reason: fmt.Sprintf("use one of %v", Sizes)}
			}
			parsed.Size = size
		default:
			if err := parseFilter(entity, key, raw, ranges, &parsed); err != nil {
				return Query{}, err
			}
		}
	}
	for _, field := range entity.Fields {
		if match, present := ranges[field.Key]; present {
			parsed.Filters = append(parsed.Filters, Filter{Key: field.Key, Match: match})
		}
	}
	slices.SortStableFunc(parsed.Filters, func(a, b Filter) int { return strings.Compare(a.Key, b.Key) })
	return parsed, nil
}

func parseSort[T any](entity Entity[T], raw string) (Sort, error) {
	if raw == "" || raw == "newest" {
		return NewestFirst{}, nil
	}
	key, descending := strings.CutPrefix(raw, "-")
	if _, known := entity.field(key); !known {
		return nil, &Error{Key: "sort", Reason: fmt.Sprintf("unknown field %q", key)}
	}
	if descending {
		return ByField{Key: key, Direction: Descending{}}, nil
	}
	return ByField{Key: key, Direction: Ascending{}}, nil
}

func parseFilter[T any](entity Entity[T], key string, raw []string, ranges map[string]Match, parsed *Query) error {
	name, edge, _ := strings.Cut(key, ".")
	field, known := entity.field(name)
	if !known {
		return &Error{Key: key, Reason: "unknown filter"}
	}
	single := raw[len(raw)-1]
	switch field.Kind.(type) {
	case TextKind:
		if edge != "" {
			return &Error{Key: key, Reason: "text filters take no range"}
		}
		if text := strings.TrimSpace(single); text != "" {
			ranges[name] = Contains{Text: text}
		}
	case EnumKind:
		if edge != "" {
			return &Error{Key: key, Reason: "choice filters take no range"}
		}
		var chosen []string
		for _, value := range raw {
			if value != "" && !slices.Contains(chosen, value) {
				chosen = append(chosen, value)
			}
		}
		if len(chosen) > 0 {
			slices.Sort(chosen)
			ranges[name] = AnyOf{Values: chosen}
		}
	case DateKind:
		return parseDayEdge(key, name, edge, single, ranges)
	case NumberKind:
		return parseNumberEdge(key, name, edge, single, ranges)
	}
	return nil
}

func parseDayEdge(key, name, edge, raw string, ranges map[string]Match) error {
	if raw == "" {
		return nil
	}
	day, err := time.Parse(dayLayout, raw)
	if err != nil {
		return &Error{Key: key, Reason: "use YYYY-MM-DD"}
	}
	current, _ := ranges[name].(DayRange)
	switch edge {
	case "from":
		current.From = At(day)
	case "to":
		current.To = At(day)
	default:
		return &Error{Key: key, Reason: "use .from or .to"}
	}
	ranges[name] = current
	return nil
}

func parseNumberEdge(key, name, edge, raw string, ranges map[string]Match) error {
	if raw == "" {
		return nil
	}
	number, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return &Error{Key: key, Reason: "use a whole number"}
	}
	current, _ := ranges[name].(NumberRange)
	switch edge {
	case "min":
		current.Min = At(number)
	case "max":
		current.Max = At(number)
	default:
		return &Error{Key: key, Reason: "use .min or .max"}
	}
	ranges[name] = current
	return nil
}

func (q Query) Encode() url.Values {
	values := url.Values{}
	if q.Search != "" {
		values.Set("q", q.Search)
	}
	for _, filter := range q.Filters {
		switch m := filter.Match.(type) {
		case Contains:
			values.Set(filter.Key, m.Text)
		case AnyOf:
			values[filter.Key] = append([]string(nil), m.Values...)
		case DayRange:
			if from, isSet := m.From.Value(); isSet {
				values.Set(filter.Key+".from", from.Format(dayLayout))
			}
			if to, isSet := m.To.Value(); isSet {
				values.Set(filter.Key+".to", to.Format(dayLayout))
			}
		case NumberRange:
			if low, isSet := m.Min.Value(); isSet {
				values.Set(filter.Key+".min", strconv.FormatInt(low, 10))
			}
			if high, isSet := m.Max.Value(); isSet {
				values.Set(filter.Key+".max", strconv.FormatInt(high, 10))
			}
		}
	}
	if by, isField := q.Sort.(ByField); isField {
		prefix := ""
		if _, descending := by.Direction.(Descending); descending {
			prefix = "-"
		}
		values.Set("sort", prefix+by.Key)
	}
	if q.Page > 1 {
		values.Set("page", strconv.Itoa(q.Page))
	}
	if q.Size != DefaultSize {
		values.Set("size", strconv.Itoa(q.Size))
	}
	return values
}
