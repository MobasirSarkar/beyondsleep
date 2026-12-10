package safetext_test

import (
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/safetext"
)

func TestLine(t *testing.T) {
	if got, err := safetext.Line("  hello  ", 10); err != nil || got != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, raw := range []string{"", "   ", "a\nb", "\x1b]0;x\x07", "toolongvalue", "a\u202eb", "a\u2066b"} {
		if _, err := safetext.Line(raw, 10); err == nil {
			t.Errorf("%q: want an error", raw)
		}
	}
}

func TestBlock(t *testing.T) {
	if got, err := safetext.Block("a\n\tb\n", 10); err != nil || got != "a\n\tb" {
		t.Fatalf("got %q, %v", got, err)
	}
	if got, err := safetext.Block("", 10); err != nil || got != "" {
		t.Fatalf("empty block: got %q, %v", got, err)
	}
	for _, raw := range []string{"a\x1b[2Jb", "a\rb", "\x00", "a\u202eb"} {
		if _, err := safetext.Block(raw, 10); err == nil {
			t.Errorf("%q: want an error", raw)
		}
	}
}

func TestPrintable(t *testing.T) {
	if got := safetext.Printable("ok\x1b[31m\u202e\xff\nnext"); got != "ok?[31m??\nnext" {
		t.Fatalf("got %q", got)
	}
}
