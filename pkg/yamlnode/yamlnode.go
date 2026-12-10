package yamlnode

import (
	"errors"
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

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

func (Missing) isField() {}
func (Present) isField() {}

type Error struct {
	Path string
	Err  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %v", e.Path, e.Err)
}

func (e *Error) Unwrap() error {
	return e.Err
}

func ParseDocument(raw string, allowed []string) (Map, error) {
	return parseDocument(raw, func(n Node) (Map, error) { return n.Map(allowed) })
}

func ParseOpenDocument(raw string) (Map, error) {
	return parseDocument(raw, Node.openMap)
}

func parseDocument(raw string, toMap func(Node) (Map, error)) (Map, error) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &document); err != nil {
		return Map{}, &Error{Path: "document", Err: errors.New(err.Error())}
	}
	if document.Kind == 0 {
		return Map{path: "", fields: map[string]*yaml.Node{}}, nil
	}
	if err := checkPlain(&document, "document", 0); err != nil {
		return Map{}, err
	}
	return toMap(Node{path: "", node: document.Content[0]})
}

func (m Map) Field(key string) Field {
	value, present := m.fields[key]
	if !present {
		return Missing{}
	}
	return Present{Node: Node{path: join(m.path, key), node: value}}
}

func (n Node) Path() string {
	return n.path
}

func (n Node) Text() (string, error) {
	text, err := n.plainText()
	if err != nil {
		return "", &Error{Path: n.path, Err: err}
	}
	return text, nil
}

func (n Node) plainText() (string, error) {
	if n.node.Kind != yaml.ScalarNode || n.node.Tag == "!!null" {
		return "", errors.New("use a single plain value")
	}
	return n.node.Value, nil
}

func ParseText[T any](node Node, parse func(string) (T, error)) (T, error) {
	var zero T
	text, err := node.plainText()
	if err != nil {
		return zero, err
	}
	return parse(text)
}

func (n Node) Map(allowed []string) (Map, error) {
	return n.mapOf(func(key string) bool { return slices.Contains(allowed, key) })
}

func (n Node) openMap() (Map, error) {
	return n.mapOf(func(string) bool { return true })
}

func (n Node) mapOf(allowed func(string) bool) (Map, error) {
	if n.node.Kind != yaml.MappingNode {
		return Map{}, &Error{Path: n.path, Err: errors.New("use a mapping of keys and values")}
	}
	fields := make(map[string]*yaml.Node, len(n.node.Content)/2)
	for index := 0; index+1 < len(n.node.Content); index += 2 {
		key := n.node.Content[index].Value
		if !allowed(key) {
			return Map{}, &Error{Path: join(n.path, key), Err: errors.New("unknown key")}
		}
		if _, duplicate := fields[key]; duplicate {
			return Map{}, &Error{Path: join(n.path, key), Err: errors.New("appears twice")}
		}
		fields[key] = n.node.Content[index+1]
	}
	return Map{path: n.path, fields: fields}, nil
}

func (n Node) List() ([]Node, error) {
	if n.node.Kind != yaml.SequenceNode {
		return nil, &Error{Path: n.path, Err: errors.New("use a list")}
	}
	items := make([]Node, 0, len(n.node.Content))
	for index, item := range n.node.Content {
		items = append(items, Node{path: fmt.Sprintf("%s[%d]", n.path, index), node: item})
	}
	return items, nil
}

const maxDepth = 8

var standardTags = []string{"", "!!str", "!!int", "!!float", "!!bool", "!!null", "!!timestamp", "!!map", "!!seq"}

func checkPlain(node *yaml.Node, path string, depth int) error {
	if depth > maxDepth {
		return &Error{Path: path, Err: errors.New("nested too deeply")}
	}
	if node.Kind == yaml.AliasNode || node.Anchor != "" {
		return &Error{Path: path, Err: errors.New("anchors and aliases are not allowed")}
	}
	if !slices.Contains(standardTags, node.Tag) {
		return &Error{Path: path, Err: errors.New("tag " + node.Tag + " is not allowed")}
	}
	for _, child := range node.Content {
		if err := checkPlain(child, path, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
