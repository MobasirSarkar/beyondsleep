package sqlite

import "context"

func ExecForTest(ctx context.Context, store *Store, statement string) error {
	_, err := store.write.ExecContext(ctx, statement)
	return err
}

func ApplyGroupForTest(ctx context.Context, store *Store, batches []Batch) ([]error, error) {
	group := make([]commitRequest, 0, len(batches))
	for _, batch := range batches {
		group = append(group, commitRequest{batch: batch, reply: make(chan error, 1)})
	}
	return store.Writer.applyGroup(ctx, group)
}
