package safetext

import (
	"errors"
	"strings"
)

var ErrUnclosedFrontMatter = errors.New("front matter has no closing --- line")

func (WithFrontMatter) isDocument() {}
func (Plain) isDocument()           {}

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
