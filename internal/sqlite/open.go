package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

//go:embed migrate_v2.sql
var migrateV2 string

//go:embed migrate_v3.sql
var migrateV3 string

//go:embed migrate_v4.sql
var migrateV4 string

//go:embed migrate_v5.sql
var migrateV5 string

//go:embed migrate_v6.sql
var migrateV6 string

//go:embed migrate_v7.sql
var migrateV7 string

//go:embed migrate_v8.sql
var migrateV8 string

//go:embed migrate_v9.sql
var migrateV9 string

var upgrades = map[int]string{1: migrateV2, 2: migrateV3, 3: migrateV4, 4: migrateV5, 5: migrateV6, 6: migrateV7, 7: migrateV8, 8: migrateV9}

func Open(ctx context.Context, path string) (*Store, error) {
	if err := checkPath(path); err != nil {
		return nil, err
	}
	if err := createPrivateFile(path); err != nil {
		return nil, err
	}
	write, err := sql.Open("sqlite", dsn(path, "_txlock=immediate"))
	if err != nil {
		return nil, &StoreError{Operation: "open writer", Err: err}
	}
	write.SetMaxOpenConns(1)
	if err := migrate(ctx, write); err != nil {
		return nil, errors.Join(err, write.Close())
	}
	read, err := sql.Open("sqlite", dsn(path, "_pragma=query_only(1)"))
	if err != nil {
		return nil, errors.Join(&StoreError{Operation: "open reader", Err: err}, write.Close())
	}
	read.SetMaxOpenConns(readConnections)
	return &Store{
		Writer: newWriter(write),
		Reader: &Reader{db: read},
		write:  write,
		read:   read,
	}, nil
}

func OpenReader(ctx context.Context, path string) (*Reader, func() error, error) {
	if err := checkPath(path); err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(path); err != nil {
		return nil, nil, &StoreError{Operation: "open reader", Err: fmt.Errorf("no database at %s yet; start beyond serve first", path)}
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(%d)&_pragma=query_only(1)", path, busyTimeoutMS))
	if err != nil {
		return nil, nil, &StoreError{Operation: "open reader", Err: err}
	}
	var current int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return nil, nil, errors.Join(&StoreError{Operation: "open reader", Err: err}, db.Close())
	}
	if current != schemaVersion {
		return nil, nil, errors.Join(&StoreError{Operation: "open reader", Err: fmt.Errorf("database schema %d does not match this engine (%d); restart beyond serve to upgrade it", current, schemaVersion)}, db.Close())
	}
	return &Reader{db: db}, db.Close, nil
}

func (s *Store) Close() error {
	return errors.Join(s.read.Close(), s.write.Close())
}

func checkPath(path string) error {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "?#") {
		return &StoreError{Operation: "open", Err: fmt.Errorf("database path must be absolute with no ? or #: %q", path)}
	}
	return nil
}

func createPrivateFile(path string) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return &StoreError{Operation: "open database folder", Err: err}
	}
	file, err := root.OpenFile(filepath.Base(path), os.O_RDWR|os.O_CREATE, databaseMode)
	if err != nil {
		return errors.Join(&StoreError{Operation: "create database file", Err: err}, root.Close())
	}
	if err := file.Chmod(databaseMode); err != nil {
		return errors.Join(&StoreError{Operation: "restrict database file", Err: err}, file.Close(), root.Close())
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		err := root.Chmod(filepath.Base(path)+suffix, databaseMode)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return errors.Join(&StoreError{Operation: "restrict database file", Err: err}, file.Close(), root.Close())
		}
	}
	return errors.Join(file.Close(), root.Close())
}

func dsn(path, extra string) string {
	return fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(%d)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&%s",
		path, busyTimeoutMS, extra)
}

func migrate(ctx context.Context, db *sql.DB) error {
	var current int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return &StoreError{Operation: "read schema version", Err: err}
	}
	switch {
	case current == schemaVersion:
		return nil
	case current > schemaVersion:
		return &StoreError{Operation: "migrate", Err: fmt.Errorf("database schema %d is newer than this engine (%d)", current, schemaVersion)}
	case current == 0:
		return applySchema(ctx, db, []string{schema})
	}
	steps := make([]string, 0, schemaVersion-current)
	for from := current; from < schemaVersion; from++ {
		step, known := upgrades[from]
		if !known {
			return &StoreError{Operation: "migrate", Err: fmt.Errorf("no upgrade from schema %d", from)}
		}
		steps = append(steps, step)
	}
	return applySchema(ctx, db, steps)
}

// SQLite's documented table rebuild turns foreign keys off, which only works
// outside a transaction and on one connection. Rebuilds copy rows unchanged.
func applySchema(ctx context.Context, db *sql.DB, steps []string) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return &StoreError{Operation: "migrate", Err: err}
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return &StoreError{Operation: "migrate", Err: err}
	}
	defer func() {
		if _, restore := conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON"); restore != nil {
			err = errors.Join(err, &StoreError{Operation: "migrate", Err: restore})
		}
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return &StoreError{Operation: "migrate", Err: err}
	}
	for _, step := range steps {
		if _, err := tx.ExecContext(ctx, step); err != nil {
			return errors.Join(&StoreError{Operation: "migrate", Err: err}, tx.Rollback())
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		return errors.Join(&StoreError{Operation: "migrate", Err: err}, tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return &StoreError{Operation: "migrate", Err: err}
	}
	return nil
}
