package query

import (
	"time"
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

func (TextKind) isKind()   {}
func (EnumKind) isKind()   {}
func (DateKind) isKind()   {}
func (NumberKind) isKind() {}

//sumtype:decl
type Value interface{ isValue() }

type Text struct{ Text string }

type Day struct{ Day time.Time }

type Number struct{ Number int64 }

type Missing struct{}

func (Text) isValue()    {}
func (Day) isValue()     {}
func (Number) isValue()  {}
func (Missing) isValue() {}

func (e Entity[T]) field(key string) (Field[T], bool) {
	for _, field := range e.Fields {
		if field.Key == key {
			return field, true
		}
	}
	return Field[T]{}, false
}
