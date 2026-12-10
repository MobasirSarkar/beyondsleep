package serve

type Options struct {
	Verbose bool
	Extra   map[string]any
}

func Spawn() {
	go Spawn() // want `bare go statement`
}
