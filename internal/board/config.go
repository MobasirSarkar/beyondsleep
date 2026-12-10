package board

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/yamlnode"
)

type Config struct {
	Arena     source.Arena
	Refresh   time.Duration
	Workspace string
	Bugs      Place
	Reports   Place
	Pins      Place
	Missions  Place
	External  []string
}

//sumtype:decl
type Place interface{ isPlace() }

type At struct{ Path string }

type NotSet struct{}

func (At) isPlace()     {}
func (NotSet) isPlace() {}

type ConfigError struct {
	Key string
	Err error
}

func (e *ConfigError) Error() string {
	return fmt.Sprintf("board.yaml: %s: %v", e.Key, e.Err)
}

func (e *ConfigError) Unwrap() error {
	return e.Err
}

const (
	configLimit    = 16 << 10
	defaultRefresh = 15 * time.Second
	minRefresh     = 5 * time.Second
	defaultArenaIn = "beyond"
)

var (
	configKeys = []string{"arena", "refresh", "workspace", "bugs", "reports", "pins", "missions", "external"}
	arenaKeys  = []string{"host", "dir"}
)

func ParseConfig(raw []byte, home string) (Config, error) {
	if len(raw) > configLimit || !utf8.Valid(raw) {
		return Config{}, &ConfigError{Key: "file", Err: fmt.Errorf("must be UTF-8 and at most %d bytes", configLimit)}
	}
	fields, err := yamlnode.ParseDocument(string(raw), configKeys)
	if err != nil {
		return Config{}, &ConfigError{Key: "file", Err: err}
	}
	arena, err := readArena(fields.Field("arena"))
	if err != nil {
		return Config{}, err
	}
	refresh, err := readRefresh(fields.Field("refresh"))
	if err != nil {
		return Config{}, err
	}
	workspace, err := requiredText(fields.Field("workspace"), "workspace")
	if err != nil {
		return Config{}, err
	}
	workspace, err = absolute(workspace, home, "workspace")
	if err != nil {
		return Config{}, err
	}
	config := Config{Arena: arena, Refresh: refresh, Workspace: workspace}
	for key, target := range map[string]*Place{"bugs": &config.Bugs, "reports": &config.Reports, "pins": &config.Pins, "missions": &config.Missions} {
		folder, err := readInside(fields.Field(key), key, workspace)
		if err != nil {
			return Config{}, err
		}
		*target = folder
	}
	config.External, err = readExternal(fields.Field("external"), home)
	if err != nil {
		return Config{}, err
	}
	return config, nil
}

func readArena(field yamlnode.Field) (source.Arena, error) {
	present, isPresent := field.(yamlnode.Present)
	if !isPresent {
		return source.Arena{}, &ConfigError{Key: "arena", Err: fmt.Errorf("required: host and dir")}
	}
	fields, err := present.Node.Map(arenaKeys)
	if err != nil {
		return source.Arena{}, &ConfigError{Key: "arena", Err: err}
	}
	host, err := requiredText(fields.Field("host"), "arena.host")
	if err != nil {
		return source.Arena{}, err
	}
	dir := defaultArenaIn
	if given, isGiven := fields.Field("dir").(yamlnode.Present); isGiven {
		if dir, err = given.Node.Text(); err != nil {
			return source.Arena{}, &ConfigError{Key: "arena.dir", Err: err}
		}
	}
	arena, err := source.NewArena(host, dir)
	if err != nil {
		return source.Arena{}, &ConfigError{Key: "arena", Err: err}
	}
	return arena, nil
}

func readRefresh(field yamlnode.Field) (time.Duration, error) {
	present, isPresent := field.(yamlnode.Present)
	if !isPresent {
		return defaultRefresh, nil
	}
	text, err := present.Node.Text()
	if err != nil {
		return 0, &ConfigError{Key: "refresh", Err: err}
	}
	refresh, err := time.ParseDuration(text)
	if err != nil || refresh < minRefresh {
		return 0, &ConfigError{Key: "refresh", Err: fmt.Errorf("use a duration of at least %s, such as 15s", minRefresh)}
	}
	return refresh, nil
}

func readInside(field yamlnode.Field, key, workspace string) (Place, error) {
	present, isPresent := field.(yamlnode.Present)
	if !isPresent {
		return NotSet{}, nil
	}
	text, err := present.Node.Text()
	if err != nil {
		return nil, &ConfigError{Key: key, Err: err}
	}
	clean := path.Clean(strings.TrimSuffix(text, "/"))
	if text == "" || path.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return nil, &ConfigError{Key: key, Err: fmt.Errorf("%q must be a path inside the workspace", text)}
	}
	return At{Path: filepath.Join(workspace, filepath.FromSlash(clean))}, nil
}

func readExternal(field yamlnode.Field, home string) ([]string, error) {
	present, isPresent := field.(yamlnode.Present)
	if !isPresent {
		return nil, nil
	}
	items, err := present.Node.List()
	if err != nil {
		return nil, &ConfigError{Key: "external", Err: err}
	}
	folders := make([]string, 0, len(items))
	for _, item := range items {
		text, err := item.Text()
		if err != nil {
			return nil, &ConfigError{Key: item.Path(), Err: err}
		}
		folder, err := absolute(text, home, item.Path())
		if err != nil {
			return nil, err
		}
		folders = append(folders, folder)
	}
	return folders, nil
}

func requiredText(field yamlnode.Field, key string) (string, error) {
	present, isPresent := field.(yamlnode.Present)
	if !isPresent {
		return "", &ConfigError{Key: key, Err: fmt.Errorf("required")}
	}
	text, err := present.Node.Text()
	if err != nil || text == "" {
		return "", &ConfigError{Key: key, Err: fmt.Errorf("use a single value")}
	}
	return text, nil
}

func absolute(raw, home, key string) (string, error) {
	expanded := raw
	if rest, isHome := strings.CutPrefix(raw, "~/"); isHome {
		expanded = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(expanded) {
		return "", &ConfigError{Key: key, Err: fmt.Errorf("%q must start with / or ~/", raw)}
	}
	return filepath.Clean(expanded), nil
}
