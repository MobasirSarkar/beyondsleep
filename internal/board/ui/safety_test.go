package ui_test

import (
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

func TestMarkdownDropsRawHTMLAndScriptLinks(t *testing.T) {
	rendered, err := ui.RenderMarkdown("# Title\n\n<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n[a](javascript:alert(1)) [b](https://example.com)\n\n| a |\n|---|\n| 1 |\n")
	if err != nil {
		t.Fatal(err)
	}
	html := string(rendered.HTML)
	for _, banned := range []string{"<script", "onerror", "javascript:", "<img"} {
		if strings.Contains(html, banned) {
			t.Errorf("markdown kept %q:\n%s", banned, html)
		}
	}
	for _, kept := range []string{`<h1 id="title">`, `href="https://example.com"`, "<table>"} {
		if !strings.Contains(html, kept) {
			t.Errorf("markdown lost %q:\n%s", kept, html)
		}
	}
}

func TestMarkdownTablesAlignWithoutInlineStyle(t *testing.T) {
	rendered, err := ui.RenderMarkdown("| a | b | c |\n|:--|:-:|--:|\n| 1 | 2 | 3 |\n\n~~gone~~ https://example.com\n\n- [x] done\n")
	if err != nil {
		t.Fatal(err)
	}
	html := string(rendered.HTML)
	if strings.Contains(html, "style=") {
		t.Errorf("markdown wrote inline style, which the board's CSP blocks:\n%s", html)
	}
	for _, kept := range []string{`<td align="left">`, `<td align="center">`, `<td align="right">`, "<del>gone</del>", `<a href="https://example.com">`, `type="checkbox"`} {
		if !strings.Contains(html, kept) {
			t.Errorf("markdown lost %q:\n%s", kept, html)
		}
	}
}

func TestUserTextIsEscapedEverywhere(t *testing.T) {
	renderer := mustRenderer(t)
	hostile := `<script>x</script>"onmouseover="y`
	for name, component := range map[string]ui.Component{
		"tag":     ui.Tag{Text: hostile, Tone: ui.Red{}},
		"command": ui.CommandChip{Command: hostile},
		"doc":     ui.DocCard{Title: hostile, Path: hostile, Href: "javascript:alert(1)", Format: ui.MarkdownDoc{}},
		"stat":    ui.StatCard{Label: hostile, Value: hostile, Tone: ui.Neutral{}, Link: ui.WithLink{Link: ui.Link{Href: "javascript:alert(1)"}}},
		"empty":   ui.EmptyState{Title: hostile, Action: ui.NoLink{}},
	} {
		html := render(t, renderer, component)
		if strings.Contains(html, "<script>") || strings.Contains(html, `"onmouseover="`) || strings.Contains(html, "javascript:") {
			t.Errorf("%s: unescaped input:\n%s", name, html)
		}
	}
}

func TestIconsAreDecorativeAndFormsAreLabelled(t *testing.T) {
	renderer := mustRenderer(t)
	for _, section := range ui.GallerySections(now) {
		for _, state := range section.States {
			html := render(t, renderer, state.Component)
			if strings.Count(html, "<svg class=\"i") != strings.Count(html, `<svg class="i`) || strings.Count(html, `viewBox="0 0 256 256"`) != strings.Count(html, `viewBox="0 0 256 256" aria-hidden="true"`) {
				t.Errorf("%s/%s: every icon must be aria-hidden", section.ID, state.ID)
			}
			if inputs, labels := strings.Count(html, "<input class=\"field-in\""), strings.Count(html, "<label"); inputs > labels {
				t.Errorf("%s/%s: %d inputs, %d labels", section.ID, state.ID, inputs, labels)
			}
		}
	}
}
