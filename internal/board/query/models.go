package query

import "time"

const (
	DefaultSize = 25
	maxValues   = 50
	maxText     = 200
	dayLayout   = time.DateOnly
)

type Entity[T any] struct {
	Name   string
	Fields []Field[T]
	Newest func(a, b T) int
}

type Field[T any] struct {
	Key   string
	Label string
	Kind  Kind
	Get   func(T) Value
}

//sumtype:decl
type Kind interface{ isKind() }

type TextKind struct{}

type EnumKind struct{}

type DateKind struct{}

type NumberKind struct{}

//sumtype:decl
type Value interface{ isValue() }

type Text struct{ Text string }

type Day struct{ Day time.Time }

type Number struct{ Number int64 }

type Missing struct{}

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

type Bound[V any] struct {
	value V
	set   Presence
}

//sumtype:decl
type Presence interface{ isPresence() }

type Set struct{}

type Unset struct{}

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

type Error struct {
	Key    string
	Reason string
}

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
