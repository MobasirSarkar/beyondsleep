package safetext_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

func TestSplit(t *testing.T) {
	cases := map[string]safetext.Document{
		"---\na: 1\n---\n# Body\n":    safetext.WithFrontMatter{Head: "a: 1", Body: "# Body\n"},
		"---\r\na: 1\r\n---\r\nbody":  safetext.WithFrontMatter{Head: "a: 1", Body: "body"},
		"# No front matter\n---\nx\n": safetext.Plain{Body: "# No front matter\n---\nx\n"},
	}
	for raw, want := range cases {
		got, err := safetext.SplitFrontMatter(raw)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %#v, %v; want %#v", raw, got, err, want)
		}
	}
	if _, err := safetext.SplitFrontMatter("---\na: 1\n"); !errors.Is(err, safetext.ErrUnclosedFrontMatter) {
		t.Errorf("unclosed: got %v", err)
	}
}
