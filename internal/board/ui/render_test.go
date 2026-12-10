package ui_test

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

var now = time.Date(2026, 12, 10, 23, 30, 0, 0, time.UTC)

func TestEveryGalleryStateRenders(t *testing.T) {
	renderer := mustRenderer(t)
	for _, section := range ui.GallerySections(now) {
		for _, state := range section.States {
			t.Run(section.ID+"/"+state.ID, func(t *testing.T) {
				html := render(t, renderer, state.Component)
				for _, broken := range []string{"<no value>", "%!", "ZgotmplZ", "<nil>"} {
					if strings.Contains(html, broken) {
						t.Fatalf("output holds %q:\n%s", broken, html)
					}
				}
				if strings.TrimSpace(html) == "" {
					t.Fatal("rendered nothing")
				}
			})
		}
		render(t, renderer, section)
	}
}

func mustRenderer(t *testing.T) *ui.Renderer {
	t.Helper()
	renderer, err := ui.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	return renderer
}

func render(t *testing.T, renderer *ui.Renderer, component ui.Component) string {
	t.Helper()
	var out bytes.Buffer
	if err := renderer.Render(&out, component); err != nil {
		t.Fatal(err)
	}
	return out.String()
}
