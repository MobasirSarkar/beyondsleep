package intake

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

func (e *SourceError) Error() string {
	return fmt.Sprintf("intake: %s: %v", e.Step, e.Err)
}

func (e *SourceError) Unwrap() error {
	return e.Err
}

// NewSource reads mission files from origin/main of the base repo in dir, so only pushed files count.
func NewSource(git, dir string, env []string) *Source {
	return &Source{git: git, dir: dir, env: env}
}

func (n FileName) String() string {
	return n.text
}

func (s *Source) List(ctx context.Context) (Listing, error) {
	out, err := proc.Output(ctx, proc.Request{Binary: s.git, Args: []string{"-C", s.dir, "ls-tree", "-z", ref, "--", folder}, Env: s.env, Limit: listingLimit})
	if err != nil {
		return Listing{}, &SourceError{Step: "list " + ref + ":" + folder, Err: err}
	}
	var listing Listing
	for record := range bytes.SplitSeq(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
		addRecord(&listing, string(record))
	}
	return listing, nil
}

func (s *Source) Read(ctx context.Context, entry Entry) ([]byte, error) {
	out, err := proc.Output(ctx, proc.Request{Binary: s.git, Args: []string{"-C", s.dir, "cat-file", "blob", entry.Blob.sha}, Env: s.env, Limit: mission.MaxFileSize})
	if err != nil {
		return nil, &SourceError{Step: "read " + entry.Name.text, Err: err}
	}
	return out, nil
}

func addRecord(listing *Listing, record string) {
	meta, path, found := strings.Cut(record, "\t")
	fields := strings.Fields(meta)
	if !found || len(fields) != 3 || fields[1] != "blob" || !strings.HasSuffix(path, extension) {
		return
	}
	name := FileName{text: strings.TrimPrefix(path, folder)}
	blob := BlobID{sha: fields[2]}
	slug, err := mission.ParseSlug(strings.TrimSuffix(name.text, extension))
	if err != nil {
		listing.Rejected = append(listing.Rejected, Rejected{Name: name, Blob: blob, Err: err})
		return
	}
	listing.Entries = append(listing.Entries, Entry{Name: name, Slug: slug, Blob: blob})
}
