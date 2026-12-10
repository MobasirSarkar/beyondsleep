package frontmatter

import (
	"errors"
	"strings"
)

//sumtype:decl
type Document interface{ isDocument() }

type WithFrontMatter struct {
	Head string
	Body string
}

type Plain struct{ Body string }

func (WithFrontMatter) isDocument() {}
func (Plain) isDocument()           {}

var ErrUnclosed = errors.New("front matter has no closing --- line")

func Split(raw string) (Document, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	rest, opened := strings.CutPrefix(normalized, fence+"\n")
	if !opened {
		return Plain{Body: normalized}, nil
	}
	head, body, closed := strings.Cut(rest, "\n"+fence+"\n")
	if !closed {
		return nil, ErrUnclosed
	}
	return WithFrontMatter{Head: head, Body: body}, nil
}

const fence = "---"
