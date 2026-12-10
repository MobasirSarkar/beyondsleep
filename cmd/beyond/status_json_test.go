package main

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

func TestStatusJSONReadsTheEngineDatabase(t *testing.T) {
	base := t.TempDir()
	t.Setenv(stateHomeEnv, base)
	folder := filepath.Join(base, stateFolderName)
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(t.Context(), filepath.Join(folder, databaseName))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	config := "beyond.yaml"
	if err := os.WriteFile(config, []byte("timezone: Asia/Kolkata\nrepos:\n  - name: api\n    github: o/api\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := run(t.Context(), []string{"status", "--config", config, "--json", "--night-starts", "21:30"}, &out); err != nil {
		t.Fatal(err)
	}
	var snapshot status.Snapshot
	if err := json.Unmarshal(out.Bytes(), &snapshot, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	if snapshot.Version != status.Version || snapshot.NightStarts != "21:30" || snapshot.Zone != "Asia/Kolkata" || snapshot.Page.State != "complete" {
		t.Fatalf("snapshot: %+v", snapshot)
	}
	if len(snapshot.Series.Nights) != status.Nights || len(snapshot.Series.Hours) != status.Hours {
		t.Fatalf("series: %d nights, %d hours", len(snapshot.Series.Nights), len(snapshot.Series.Hours))
	}

	for _, bad := range [][]string{{"--since", "not-an-id"}, {"--night-starts", "9pm"}, {"--limit", "0"}} {
		err := run(t.Context(), append([]string{"status", "--config", config, "--json"}, bad...), &bytes.Buffer{})
		if _, usage := errors.AsType[*UsageError](err); !usage {
			t.Errorf("%v: got %v, want *UsageError", bad, err)
		}
	}
}
