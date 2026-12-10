package query

import (
	"cmp"
	"slices"
	"strings"
)

type Page[T any] struct {
	Rows  []T
	Total int
	Page  int
	Pages int
	Size  int
	First int
}

type Facet struct {
	Value string
	Count int
}

func Run[T any](entity Entity[T], rows []T, q Query) Page[T] {
	matched := Matching(entity, rows, q)
	pages := max(1, (len(matched)+q.Size-1)/q.Size)
	page := min(q.Page, pages)
	start := min((page-1)*q.Size, len(matched))
	end := min(start+q.Size, len(matched))
	return Page[T]{Rows: matched[start:end], Total: len(matched), Page: page, Pages: pages, Size: q.Size, First: start + 1}
}

func Matching[T any](entity Entity[T], rows []T, q Query) []T {
	matched := make([]T, 0, len(rows))
	for _, row := range rows {
		if matches(entity, row, q) {
			matched = append(matched, row)
		}
	}
	slices.SortStableFunc(matched, comparator(entity, q.Sort))
	return matched
}

func Facets[T any](entity Entity[T], rows []T) map[string][]Facet {
	facets := map[string][]Facet{}
	for _, field := range entity.Fields {
		if _, isEnum := field.Kind.(EnumKind); !isEnum {
			continue
		}
		counts := map[string]int{}
		for _, row := range rows {
			if text, isText := field.Get(row).(Text); isText {
				counts[text.Text]++
			}
		}
		for value, count := range counts {
			facets[field.Key] = append(facets[field.Key], Facet{Value: value, Count: count})
		}
		slices.SortFunc(facets[field.Key], func(a, b Facet) int {
			return cmp.Or(b.Count-a.Count, strings.Compare(a.Value, b.Value))
		})
	}
	return facets
}

func matches[T any](entity Entity[T], row T, q Query) bool {
	if q.Search != "" && !searchHit(entity, row, strings.ToLower(q.Search)) {
		return false
	}
	for _, filter := range q.Filters {
		field, known := entity.field(filter.Key)
		if !known || !filterHit(field.Get(row), filter.Match) {
			return false
		}
	}
	return true
}

func searchHit[T any](entity Entity[T], row T, needle string) bool {
	for _, field := range entity.Fields {
		switch field.Kind.(type) {
		case TextKind, EnumKind:
			if text, isText := field.Get(row).(Text); isText && strings.Contains(strings.ToLower(text.Text), needle) {
				return true
			}
		case DateKind, NumberKind:
		}
	}
	return false
}

func filterHit(value Value, match Match) bool {
	switch m := match.(type) {
	case Contains:
		text, isText := value.(Text)
		return isText && strings.Contains(strings.ToLower(text.Text), strings.ToLower(m.Text))
	case AnyOf:
		text, isText := value.(Text)
		return isText && slices.Contains(m.Values, text.Text)
	case DayRange:
		day, isDay := value.(Day)
		if !isDay {
			return false
		}
		if from, isSet := m.From.Value(); isSet && day.Day.Before(from) {
			return false
		}
		if to, isSet := m.To.Value(); isSet && !day.Day.Before(to.AddDate(0, 0, 1)) {
			return false
		}
		return true
	case NumberRange:
		number, isNumber := value.(Number)
		if !isNumber {
			return false
		}
		if low, isSet := m.Min.Value(); isSet && number.Number < low {
			return false
		}
		if high, isSet := m.Max.Value(); isSet && number.Number > high {
			return false
		}
		return true
	}
	return false
}

func comparator[T any](entity Entity[T], sort Sort) func(a, b T) int {
	by, isField := sort.(ByField)
	if !isField {
		return entity.Newest
	}
	field, known := entity.field(by.Key)
	if !known {
		return entity.Newest
	}
	sign := 1
	if _, descending := by.Direction.(Descending); descending {
		sign = -1
	}
	return func(a, b T) int {
		left, right := field.Get(a), field.Get(b)
		return cmp.Or(missingLast(left, right), sign*compareValues(left, right), entity.Newest(a, b))
	}
}

func missingLast(a, b Value) int {
	_, aMissing := a.(Missing)
	_, bMissing := b.(Missing)
	switch {
	case aMissing && !bMissing:
		return 1
	case bMissing && !aMissing:
		return -1
	}
	return 0
}

func compareValues(a, b Value) int {
	switch x := a.(type) {
	case Text:
		if y, same := b.(Text); same {
			return strings.Compare(strings.ToLower(x.Text), strings.ToLower(y.Text))
		}
	case Day:
		if y, same := b.(Day); same {
			return x.Day.Compare(y.Day)
		}
	case Number:
		if y, same := b.(Number); same {
			return cmp.Compare(x.Number, y.Number)
		}
	case Missing:
	}
	return 0
}
