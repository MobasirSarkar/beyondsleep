package query

func (TextKind) isKind()   {}
func (EnumKind) isKind()   {}
func (DateKind) isKind()   {}
func (NumberKind) isKind() {}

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
