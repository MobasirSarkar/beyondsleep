package yamlnode_test

import (
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/yamlnode"
)

func TestOpenDocumentKeepsSafetyButAcceptsAnyKey(t *testing.T) {
	fields, err := yamlnode.ParseOpenDocument("export_id: CK-1\ndate: 2026-12-01\nexported_at: 2026-12-05T13:51:53Z\n")
	if err != nil {
		t.Fatal(err)
	}
	present, isPresent := fields.Field("exported_at").(yamlnode.Present)
	if !isPresent {
		t.Fatal("exported_at missing")
	}
	if text, err := present.Node.Text(); err != nil || text != "2026-12-05T13:51:53Z" {
		t.Fatalf("timestamp as text: %q, %v", text, err)
	}
	if _, err := yamlnode.ParseOpenDocument("a: &x 1\nb: *x\n"); err == nil {
		t.Fatal("anchors must still be refused")
	}
	if _, err := yamlnode.ParseDocument("a: 1\nb: 2\n", []string{"a"}); err == nil {
		t.Fatal("a closed document must refuse unknown keys")
	}
}
