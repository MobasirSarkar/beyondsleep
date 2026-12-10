package yamlnode

import "go.yaml.in/yaml/v3"

const maxDepth = 8

type Map struct {
	path   string
	fields map[string]*yaml.Node
}

type Node struct {
	path string
	node *yaml.Node
}

//sumtype:decl
type Field interface{ isField() }

type Missing struct{}

type Present struct{ Node Node }

type Error struct {
	Path string
	Err  error
}
