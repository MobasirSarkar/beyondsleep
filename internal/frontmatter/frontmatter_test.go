package frontmatter_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/frontmatter"
)

func TestSplit(t *testing.T) {
	cases := map[string]frontmatter.Document{
		"---\na: 1\n---\n# Body\n":     frontmatter.WithFrontMatter{Head: "a: 1", Body: "# Body\n"},
		"---\r\na: 1\r\n---\r\nbody":   frontmatter.WithFrontMatter{Head: "a: 1", Body: "body"},
		"# No front matter\n---\nx\n": frontmatter.Plain{Body: "# No front matter\n---\nx\n"},
	}
	for raw, want := range cases {
		got, err := frontmatter.Split(raw)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %#v, %v; want %#v", raw, got, err, want)
		}
	}
	if _, err := frontmatter.Split("---\na: 1\n"); !errors.Is(err, frontmatter.ErrUnclosed) {
		t.Errorf("unclosed: got %v", err)
	}
}
