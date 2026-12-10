package ui

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

type DocCard struct {
	Title  string
	Path   string
	Href   string
	Format DocFormat
	Date   string
	Size   string
	Tags   []Component
	End    []Component
}

//sumtype:decl
type DocFormat interface{ formatClass() string }

type MarkdownDoc struct{}

type HTMLDoc struct{}

func (MarkdownDoc) formatClass() string { return "md" }
func (HTMLDoc) formatClass() string     { return "html" }

type DocList struct {
	Docs  []DocCard
	Empty EmptyState
}

type DocViewer struct {
	Title   string
	Path    string
	Body    DocBody
	Outline DocOutline
	Tools   []Component
}

//sumtype:decl
type DocBody interface{ isDocBody() }

type RenderedMarkdown struct{ HTML template.HTML }

type FramedHTML struct{ Src string }

type Unviewable struct{ Reason string }

func (RenderedMarkdown) isDocBody() {}
func (FramedHTML) isDocBody()       {}
func (Unviewable) isDocBody()       {}

type DocOutline struct{ Headings []Link }

var markdown = goldmark.New(
	goldmark.WithExtensions(
		extension.Linkify,
		extension.Strikethrough,
		extension.TaskList,
		extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
	),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
)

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
