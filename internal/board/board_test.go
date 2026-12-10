package board_test

import (
	"errors"
	"net/url"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestConfigReadsPlacesInsideTheWorkspace(t *testing.T) {
	config, err := board.ParseConfig([]byte("arena:\n  host: dev-vm\nworkspace: ~/work\nbugs: ms/bugs\npins: ms/board-pins.yaml\nexternal: [~/Downloads, /data/exports]\n"), "/home/me")
	if err != nil {
		t.Fatal(err)
	}
	if config.Workspace != "/home/me/work" || config.Refresh != 15*time.Second || config.Arena.Host() != "dev-vm" {
		t.Fatalf("config: %+v", config)
	}
	if !reflect.DeepEqual(config.Bugs, board.Place(board.At{Path: "/home/me/work/ms/bugs"})) || !reflect.DeepEqual(config.Reports, board.Place(board.NotSet{})) {
		t.Fatalf("places: bugs %#v, reports %#v", config.Bugs, config.Reports)
	}
	if !reflect.DeepEqual(config.External, []string{"/home/me/Downloads", "/data/exports"}) {
		t.Fatalf("external: %v", config.External)
	}
}

func TestConfigRefusals(t *testing.T) {
	for name, raw := range map[string]string{
		"no arena":          "workspace: /w\n",
		"bad host":          "arena:\n  host: -oProxyCommand=x\nworkspace: /w\n",
		"relative space":    "arena:\n  host: a\nworkspace: w\n",
		"escape":            "arena:\n  host: a\nworkspace: /w\nbugs: ../etc\n",
		"absolute inside":   "arena:\n  host: a\nworkspace: /w\nbugs: /etc\n",
		"fast refresh":      "arena:\n  host: a\nworkspace: /w\nrefresh: 1s\n",
		"unknown key":       "arena:\n  host: a\nworkspace: /w\nmoney: 1\n",
		"relative external": "arena:\n  host: a\nworkspace: /w\nexternal: [Downloads]\n",
	} {
		_, err := board.ParseConfig([]byte(raw), "/home/me")
		if _, typed := errors.AsType[*board.ConfigError](err); !typed {
			t.Errorf("%s: got %v, want *board.ConfigError", name, err)
		}
	}
}

func TestRealBugsFilterByEveryField(t *testing.T) {
	dir := os.Getenv("BEYOND_REAL_BUGS")
	if dir == "" {
		t.Skip("set BEYOND_REAL_BUGS to check real files")
	}
	bugs, err := source.ReadBugs(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range board.Bugs.Fields {
		facets := query.Facets(board.Bugs, bugs.Rows)[field.Key]
		total := 0
		for _, facet := range facets {
			q, err := query.Parse(board.Bugs, url.Values{field.Key: {facet.Value}})
			if err != nil {
				t.Fatal(err)
			}
			got := query.Run(board.Bugs, bugs.Rows, q).Total
			if got != facet.Count {
				t.Errorf("%s=%s: %d rows, facet says %d", field.Key, facet.Value, got, facet.Count)
			}
			total += got
		}
		if len(facets) > 0 {
			t.Logf("%s: %d values, %d rows", field.Key, len(facets), total)
		}
	}
	first := query.Run(board.Bugs, bugs.Rows, query.Query{Sort: query.NewestFirst{}, Page: 1, Size: 10})
	t.Logf("newest: %s %s", first.Rows[0].Key, first.Rows[0].Title)
}
