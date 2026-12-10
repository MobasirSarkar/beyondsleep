package source

import (
	"html"
	"path"
	"regexp"
	"strings"
	"time"
)

//sumtype:decl
type Format interface{ isFormat() }

type Markdown struct{}

type HTML struct{}

func (Markdown) isFormat() {}
func (HTML) isFormat()     {}

type outline struct {
	title    string
	headings []string
}

const (
	docFileLimit = 4 << 20
	maxHeadings  = 40
)

func isDoc(name string) bool {
	return hasExtension(name, ".md", ".html", ".htm")
}

func formatOf(name string) Format {
	if hasExtension(name, ".md") {
		return Markdown{}
	}
	return HTML{}
}

func outlineOf(format Format, text string) outline {
	switch format.(type) {
	case Markdown:
		return markdownOutline(text)
	case HTML:
		return htmlOutline(text)
	}
	return outline{}
}

func markdownOutline(text string) outline {
	var found outline
	fenced := false
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		switch {
		case found.title == "" && strings.HasPrefix(line, "# "):
			found.title = strings.TrimSpace(line[2:])
		case strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### "):
			if len(found.headings) < maxHeadings {
				found.headings = append(found.headings, strings.TrimSpace(strings.TrimLeft(line, "# ")))
			}
		}
	}
	return found
}

var (
	htmlTitle   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	htmlHeading = regexp.MustCompile(`(?is)<h([1-3])[^>]*>(.*?)</h[1-3]>`)
	htmlTag     = regexp.MustCompile(`(?s)<[^>]*>`)
	spaces      = regexp.MustCompile(`\s+`)
)

func htmlOutline(text string) outline {
	var found outline
	if match := htmlTitle.FindStringSubmatch(text); match != nil {
		found.title = plainText(match[1])
	}
	for _, match := range htmlHeading.FindAllStringSubmatch(text, -1) {
		heading := plainText(match[2])
		if found.title == "" && match[1] == "1" {
			found.title = heading
			continue
		}
		if heading != "" && len(found.headings) < maxHeadings {
			found.headings = append(found.headings, heading)
		}
	}
	return found
}

func plainText(fragment string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(html.UnescapeString(htmlTag.ReplaceAllString(fragment, " ")), " "))
}

func docDate(name string, modified time.Time) Date {
	for current := name; current != "." && current != "/" && current != ""; current = path.Dir(current) {
		if day, isKnown := leadingDate(current).(KnownDate); isKnown {
			return day
		}
	}
	return KnownDate{Day: modified}
}

func fallbackTitle(name string) string {
	base := path.Base(name)
	return strings.TrimSuffix(base, path.Ext(base))
}
