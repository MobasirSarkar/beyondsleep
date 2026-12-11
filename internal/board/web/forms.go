package web

import (
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
)

func (s *Server) bugForm(w http.ResponseWriter, r *http.Request) {
	s.bugFormPage(w, r, board.BugInput{Severity: "Medium", Folder: r.URL.Query().Get("folder")}, nil, http.StatusOK)
}

func (s *Server) bugFormPage(w http.ResponseWriter, r *http.Request, input board.BugInput, problems map[string]string, code int) {
	bugs, err := s.config.ReadBugs()
	if err != nil {
		s.problem(w, r, "bugs", "New bug", err)
		return
	}
	folders := []string{}
	for _, folder := range board.BugFolders(bugs.Rows) {
		folders = append(folders, folder.Name)
	}
	form := ui.BugForm{Action: "/bugs/new", Token: s.token, Folders: folders, Problems: problems, Values: ui.BugValues{
		Title: input.Title, Folder: input.Folder, Severity: input.Severity, Repo: input.Repo, Where: input.Where, What: input.What, Check: input.Check, Fix: input.Fix,
	}}
	body := []ui.Component{form}
	if problem, found := problems["folder"]; found {
		body = append([]ui.Component{ui.Notes{Icon: ui.IconWarning, Text: "Folder: " + problem}}, body...)
	}
	s.page(w, r, frame{key: "bugs", title: "New bug", subtitle: "Writes one bug file into a bug folder on this laptop. The id comes from the folder.", code: code, body: body})
}

func (s *Server) newBug(w http.ResponseWriter, r *http.Request) {
	if !s.form(w, r) {
		return
	}
	form := r.PostForm
	input := board.BugInput{Title: form.Get("title"), Folder: form.Get("folder"), Severity: form.Get("severity"), Repo: form.Get("repo"), Where: form.Get("where"), What: form.Get("what"), Check: form.Get("check"), Fix: form.Get("fix")}
	s.writes.Lock()
	defer s.writes.Unlock()
	bugs, err := s.config.ReadBugs()
	if err != nil {
		s.problem(w, r, "bugs", "New bug", err)
		return
	}
	name, body, err := board.NewBug(board.BugFolders(bugs.Rows), input, s.today())
	if invalid, isInvalid := errors.AsType[*board.Invalid](err); isInvalid {
		s.bugFormPage(w, r, input, invalid.Problems, http.StatusUnprocessableEntity)
		return
	}
	if err == nil {
		err = s.create(s.config.BugsFolder, name, body)
	}
	if err != nil {
		s.problem(w, r, "bugs", "New bug", err)
		return
	}
	http.Redirect(w, r, "/bugs/view/"+name, http.StatusSeeOther)
}

func (s *Server) newDraft(w http.ResponseWriter, r *http.Request) {
	if !s.form(w, r) {
		return
	}
	s.writes.Lock()
	defer s.writes.Unlock()
	bugs, err := s.config.ReadBugs()
	if err != nil {
		s.problem(w, r, "base", "Mission draft", err)
		return
	}
	index := slices.IndexFunc(bugs.Rows, func(b source.Bug) bool { return b.Path == r.PostForm.Get("bug") })
	if index < 0 {
		s.problem(w, r, "base", "Mission draft", &badRequest{reason: "no listed bug file has that path"})
		return
	}
	bug := bugs.Rows[index]
	text, err := s.config.BugText(bug)
	if err != nil {
		s.problem(w, r, "base", "Mission draft", err)
		return
	}
	view := s.feed.View()
	name, body, err := board.NewDraft(bug, s.bugPath(bug), text, board.DraftInput{Title: r.PostForm.Get("title"), Repo: r.PostForm.Get("repo")}, s.clock(), arenaZone(view.Snapshot))
	if err == nil {
		err = s.create(s.config.MissionsFolder, name, body)
	}
	if err != nil {
		s.problem(w, r, "base", "Mission draft", err)
		return
	}
	http.Redirect(w, r, "/base#drafts", http.StatusSeeOther)
}

func (s *Server) changePin(w http.ResponseWriter, r *http.Request) {
	if !s.form(w, r) {
		return
	}
	raw := r.PostForm.Get("path")
	var change board.PinChange = board.Unpin{Path: raw}
	if r.PostForm.Get("pin") == "on" {
		change = board.Pin{Path: raw}
	}
	s.writes.Lock()
	err := s.config.ChangePin(change)
	s.writes.Unlock()
	if invalid, isInvalid := errors.AsType[*board.Invalid](err); isInvalid {
		if _, isPin := change.(board.Pin); isPin {
			s.libraryPage(w, r, url.Values{}, ui.PinForm{Value: raw, Problem: invalid.Problems["path"]}, http.StatusUnprocessableEntity)
			return
		}
	}
	if err != nil {
		s.problem(w, r, "library", "Library", err)
		return
	}
	http.Redirect(w, r, "/library", http.StatusSeeOther)
}

func (s *Server) create(folder func() (string, error), name string, body []byte) error {
	dir, err := folder()
	if err != nil {
		return err
	}
	return board.CreateFile(dir, name, body)
}

func (s *Server) today() time.Time {
	return s.clock().In(s.clockOf(s.feed.View().Snapshot).zone)
}

func arenaZone(snapshot status.Snapshot) clock.Zone {
	zone, err := clock.ParseZone(snapshot.Zone)
	if err != nil {
		zone, _ = clock.ParseZone("UTC")
	}
	return zone
}

func (s *Server) draftForm(bug source.Bug) ui.Component {
	repos := []string{}
	for _, m := range s.feed.View().Snapshot.Missions {
		repos = append(repos, m.Repo)
	}
	if bug.Repo != "" {
		repos = append(repos, bug.Repo)
	}
	slices.Sort(repos)
	repos = slices.Compact(repos)
	if len(repos) == 0 {
		return ui.Notes{Icon: ui.IconWarning, Text: "No repo names are known yet: add a Repo row to the bug file, or wait for the Arena snapshot."}
	}
	repo := bug.Repo
	if !slices.Contains(repos, repo) {
		repo = repos[0]
	}
	title := strings.TrimSpace(strings.TrimPrefix(bug.Title, bug.Key+":"))
	return ui.DraftFromBug{Action: "/missions/drafts", Token: s.token, Bug: bug.Path, Title: "Fix " + bug.Key + ": " + title, Repos: repos, Repo: repo}
}

func (s *Server) bugPrompt(bug source.Bug) string {
	repo := bug.Repo
	if repo == "" {
		repo = "the right repo"
	}
	return "Fix bug " + bug.Key + " in " + repo + ". Read the bug file first: " + filepath.Join(s.config.Workspace, filepath.FromSlash(s.bugPath(bug))) + ". Prove the fix with its How to check steps, then open one pull request."
}

func needPrompt(need board.Need, host string) string {
	m := need.Mission
	detail := ""
	switch kind := need.Kind.(type) {
	case board.BugReport:
		detail = "the player reported a broken setup: " + kind.Request + " Find the cause on the Arena (ssh " + host + ") and fix the setup. Then resume it there with beyond resume " + m.Slug + " \"<what you fixed>\", which spends a life; never resume its Claude session by hand."
	case board.OutOfLives:
		detail = "it ran out of lives. Unmet goals: " + strings.Join(kind.Unmet, "; ") + ". Suggest how to split or reword the goals in missions/" + m.Slug + ".md."
	case board.Stuck:
		detail = board.StuckReason(kind.Reason) + " Tell me what to change before it runs again. Once it is fixed, resume it on the Arena with beyond resume " + m.Slug + " \"<what you fixed>\"."
	}
	return "Mission " + m.Slug + " (" + m.Title + ", repo " + m.Repo + ", id " + m.ID + ") needs me: " + detail
}

func readPrompt(path, what string) string {
	return "Read " + path + " (" + what + ") and tell me what needs action, most urgent first."
}
