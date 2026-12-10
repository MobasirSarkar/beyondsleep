package engine

type Mission struct {
	Done  bool           // want `use a sum type instead of a bool field`
	Notes map[string]any // want `use a typed value instead of any`
	Count int
}

func Start(force bool) {} // want `use a sum type instead of a bool field or parameter`

func Accept(value interface{}) {} // want `use a typed value instead of any`

func isReady(raw string) bool { return raw != "" }

func Spawn() {
	go Spawn() // want `bare go statement`
}

func Parse[T any](raw string, parse func(string) (T, error)) (T, error) { return parse(raw) }

type Box[T any] struct{ Value T }
