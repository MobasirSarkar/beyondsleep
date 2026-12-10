package board

import (
	"fmt"
	"path/filepath"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
)

type NotConfigured struct{ Key string }

func (e *NotConfigured) Error() string {
	return fmt.Sprintf("set %s in board.yaml to show this", e.Key)
}

func (c Config) ReadBugs() (source.Result[source.Bug], error) {
	dir, err := c.place("bugs", c.Bugs)
	if err != nil {
		return source.Result[source.Bug]{}, err
	}
	return source.ReadBugs(dir)
}

func (c Config) ReadLibrary() (source.Result[source.Doc], error) {
	file, err := c.place("pins", c.Pins)
	if err != nil {
		return source.Result[source.Doc]{}, err
	}
	pins, err := source.ReadPins(file)
	if err != nil {
		return source.Result[source.Doc]{}, err
	}
	return source.ReadLibrary(c.Workspace, pins)
}

func (c Config) ReadReports() (source.Result[source.Report], error) {
	folder, err := c.place("reports", c.Reports)
	if err != nil {
		return source.Result[source.Report]{}, err
	}
	return source.ReadReports(folder, c.External)
}

func (c Config) BugsFolder() (string, error) {
	return c.place("bugs", c.Bugs)
}

func (c Config) MissionsFolder() (string, error) {
	return c.place("missions", c.Missions)
}

func (c Config) ReportsFolder() (string, error) {
	return c.place("reports", c.Reports)
}

func (c Config) BugText(bug source.Bug) (string, error) {
	dir, err := c.place("bugs", c.Bugs)
	if err != nil {
		return "", err
	}
	return source.ReadText(dir, bug.Path)
}

func (c Config) DocText(doc source.Doc) (string, error) {
	return source.ReadText(c.Workspace, doc.Path)
}

func ReportText(report source.Report) (string, error) {
	return source.ReadText(report.Folder, report.Path)
}

func (c Config) place(key string, place Place) (string, error) {
	switch p := place.(type) {
	case At:
		return filepath.Clean(p.Path), nil
	case NotSet:
		return "", &NotConfigured{Key: key}
	}
	return "", &NotConfigured{Key: key}
}
