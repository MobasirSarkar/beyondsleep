package safetext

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

var ErrUnclosedFrontMatter = errors.New("front matter has no closing --- line")

func SplitFrontMatter(raw string) (Document, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	rest, opened := strings.CutPrefix(normalized, frontMatterFence+"\n")
	if !opened {
		return Plain{Body: normalized}, nil
	}
	head, body, closed := strings.Cut(rest, "\n"+frontMatterFence+"\n")
	if !closed {
		return nil, ErrUnclosedFrontMatter
	}
	return WithFrontMatter{Head: head, Body: body}, nil
}

const frontMatterFence = "---"
