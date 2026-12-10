//go:generate go run ../../../tools/icongen -defs $PHOSPHOR_DEFS -out icons_gen.go House Crosshair HandWaving Bug Books FileText ClockCounterClockwise Laptop Database Bell ArrowRight ArrowUpRight CaretLeft CaretRight CaretDown CaretUpDown MagnifyingGlass Funnel X Copy Check DownloadSimple Heart HeartBreak GitPullRequest Crown Skull Moon Lightning Warning WarningCircle CheckCircle XCircle Hourglass Timer Play Plus PushPin PushPinSlash PaperPlaneTilt FileMd FileHtml FileCsv BracketsCurly Folder LinkSimple ArrowsClockwise WifiSlash Trophy ListChecks CalendarBlank SortAscending SortDescending Terminal Robot Command

package ui

import "fmt"

func (i Icon) Name() string {
	return i.name
}

func iconOf(icon Icon, size int) (iconView, error) {
	class := map[int]string{14: "i s14", 16: "i s16", 18: "i", 20: "i s20"}[size]
	if class == "" {
		return iconView{}, fmt.Errorf("ui: icon size %d: use 14, 16, 18 or 20", size)
	}
	return iconView{Class: class, Paths: icon.paths}, nil
}

func (Neutral) toneClass() string { return "neutral" }
func (Violet) toneClass() string  { return "violet" }
func (Pink) toneClass() string    { return "pink" }
func (Sage) toneClass() string    { return "sage" }
func (Red) toneClass() string     { return "red" }
func (Amber) toneClass() string   { return "amber" }
func (Green) toneClass() string   { return "green" }

func (WithLink) isMaybeLink() {}
func (NoLink) isMaybeLink()   {}
