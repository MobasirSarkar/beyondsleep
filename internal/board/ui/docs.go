package ui

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

var markdown = goldmark.New(
	goldmark.WithExtensions(
		extension.Linkify,
		extension.Strikethrough,
		extension.TaskList,
		extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
	),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
)

func (MarkdownDoc) formatClass() string { return "md" }
func (HTMLDoc) formatClass() string     { return "html" }

func (RenderedMarkdown) isDocBody() {}
func (FramedHTML) isDocBody()       {}
func (Unviewable) isDocBody()       {}

func RenderMarkdown(source string) (RenderedMarkdown, error) {
	var out bytes.Buffer
	if err := markdown.Convert([]byte(source), &out); err != nil {
		return RenderedMarkdown{}, err
	}
	return RenderedMarkdown{HTML: template.HTML(out.String())}, nil
}

func (DocCard) componentName() string    { return "doc-card" }
func (DocList) componentName() string    { return "doc-list" }
func (DocViewer) componentName() string  { return "doc-viewer" }
func (DocOutline) componentName() string { return "doc-outline" }
