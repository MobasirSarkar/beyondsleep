package doctor_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/doctor"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
)

const goodGH = `case "$*" in
"auth status --hostname github.com") exit 0;;
"config get git_protocol --host github.com") echo https;;
"api repos/acme/api") echo '{"default_branch":"trunk","permissions":{"push":true},"id":1}';;
"api repos/acme/api/branches/trunk") echo '{"protected":true}';;
"api repos/acme/api/actions/workflows") echo '{"total_count":2}';;
*) echo "unexpected: $*" >&2; exit 1;;
esac`

const goodClaude = `echo '{"loggedIn": true, "email": "a@example.com"}'`

type machine struct {
	bin, base string
	request   doctor.Request
}

func program(t *testing.T, bin, name, script string) string {
	t.Helper()
	path := filepath.Join(bin, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	home, bin, base := t.TempDir(), t.TempDir(), t.TempDir()
	identity := "[user]\n\tname = t\n\temail = t@example.com\n[credential \"https://github.com\"]\n\thelper = !gh auth git-credential\n"
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(identity), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &machine{bin: bin, base: base}
	m.request = doctor.Request{
		Base:   base,
		Load:   func() (config.Config, error) { return parse(t, "packs: [pack]\n") },
		Packs:  func(config.Config) error { return nil },
		Env:    []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")},
		Git:    "git",
		GH:     program(t, bin, "gh", goodGH),
		Claude: program(t, bin, "claude", goodClaude),
		Python: "sh",
	}
	m.git(t, "init", "--quiet", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(base, "beyond.yaml"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.git(t, "add", "-A")
	m.git(t, "commit", "--quiet", "-m", "start")
	m.git(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	return m
}

func (m *machine) git(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", m.base}, args...)...)
	cmd.Env = m.request.Env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func parse(t *testing.T, more string) (config.Config, error) {
	t.Helper()
	zone, err := clock.ParseZone("UTC")
	if err != nil {
		t.Fatal(err)
	}
	return config.Parse([]byte("repos:\n  - name: api\n    github: acme/api\n"+more), zone)
}

func report(t *testing.T, m *machine) (string, int) {
	t.Helper()
	var out bytes.Buffer
	broken, err := doctor.Print(&out, doctor.Run(t.Context(), m.request))
	if err != nil {
		t.Fatal(err)
	}
	return out.String(), broken
}

func TestAReadyMachinePasses(t *testing.T) {
	text, broken := report(t, newMachine(t))
	if broken != 0 || strings.Contains(text, "warn") {
		t.Errorf("got %d broken:\n%s", broken, text)
	}
	if !strings.Contains(text, "missions start from trunk") {
		t.Errorf("the default branch was not looked up:\n%s", text)
	}
}

func TestWhatDoctorFinds(t *testing.T) {
	cases := map[string]struct {
		breakIt func(*testing.T, *machine)
		want    string
	}{
		"no sandbox": {func(_ *testing.T, m *machine) { m.request.Sandbox = errors.New("no namespaces") }, "fix   sandbox: no namespaces"},
		"no git identity": {func(_ *testing.T, m *machine) {
			m.request.Env = []string{"HOME=/nonexistent", "PATH=" + os.Getenv("PATH")}
		}, "fix   git: user.name is not set"},
		"claude missing":    {func(_ *testing.T, m *machine) { m.request.Claude = "/nonexistent/claude" }, "fix   claude: claude is not on PATH"},
		"claude signed out": {func(t *testing.T, m *machine) { program(t, m.bin, "claude", `echo '{"loggedIn": false}'; exit 1`) }, "fix   claude: Claude Code is signed out"},
		"claude unreadable": {func(t *testing.T, m *machine) { program(t, m.bin, "claude", `echo hello`) }, "warn  claude:"},
		"gh signed out":     {func(t *testing.T, m *machine) { program(t, m.bin, "gh", "exit 1") }, "do: gh auth login"},
		"git cannot push": {func(t *testing.T, m *machine) {
			home := t.TempDir()
			if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = t\n\temail = t@example.com\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			m.request.Env = []string{"HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "PATH=" + os.Getenv("PATH")}
		}, "do: gh auth setup-git"},
		"bad config": {func(_ *testing.T, m *machine) {
			m.request.Load = func() (config.Config, error) { return config.Config{}, errors.New("bad field") }
		}, "fix   beyond.yaml: bad field"},
		"no pack": {func(t *testing.T, m *machine) { m.request.Load = func() (config.Config, error) { return parse(t, "") } }, "warn  packs: no pack is set"},
		"broken pack": {func(_ *testing.T, m *machine) {
			m.request.Packs = func(config.Config) error { return errors.New("pack pack: gone") }
		}, "fix   packs: pack pack: gone"},
		"python missing": {func(t *testing.T, m *machine) {
			if err := os.MkdirAll(filepath.Join(m.base, "pack/hooks"), 0o700); err != nil {
				t.Fatal(err)
			}
			program(t, filepath.Join(m.base, "pack/hooks"), "guard.py", "")
			m.request.Python = "/nonexistent/python3"
		}, "fix   packs: a pack's hooks need python3"},
		"never pushed": {func(t *testing.T, m *machine) { m.git(t, "update-ref", "-d", "refs/remotes/origin/main") }, "fix   base repo: there is no origin/main"},
		"local edits": {func(t *testing.T, m *machine) {
			if err := os.WriteFile(filepath.Join(m.base, "beyond.yaml"), []byte("y\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "warn  base repo: files here differ from origin/main: beyond.yaml"},
		"repo not visible": {func(t *testing.T, m *machine) { m.gh(t, `"api repos/acme/api")`, `"gone")`) }, "fix   repo api: cannot read acme/api"},
		"no push right":    {func(t *testing.T, m *machine) { m.gh(t, `"push":true`, `"push":false`) }, "fix   repo api: this GitHub login cannot push"},
		"wrong base":       {func(t *testing.T, m *machine) { m.gh(t, `branches/trunk`, `branches/other`) }, "fix   repo api: cannot read its base branch trunk"},
		"no CI":            {func(t *testing.T, m *machine) { m.gh(t, `"total_count":2`, `"total_count":0`) }, "warn  repo api: no GitHub Actions workflow"},
		"open main":        {func(t *testing.T, m *machine) { m.gh(t, `"protected":true`, `"protected":false`) }, "warn  repo api: trunk is not protected"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)
			test.breakIt(t, m)
			text, broken := report(t, m)
			if !strings.Contains(text, test.want) {
				t.Errorf("want %q in:\n%s", test.want, text)
			}
			if wantFix := !strings.HasPrefix(test.want, "warn"); wantFix != (broken > 0) {
				t.Errorf("%d broken:\n%s", broken, text)
			}
		})
	}
}

func (m *machine) gh(t *testing.T, old, changed string) {
	t.Helper()
	if !strings.Contains(goodGH, old) {
		t.Fatalf("%q is not in the fake gh", old)
	}
	program(t, m.bin, "gh", strings.Replace(goodGH, old, changed, 1))
}

func TestOutputCannotMoveTheCursor(t *testing.T) {
	m := newMachine(t)
	m.request.Load = func() (config.Config, error) { return config.Config{}, errors.New("bad\x1b[2J\nfield") }
	if text, _ := report(t, m); strings.ContainsRune(text, '\x1b') || strings.Contains(text, "\nfield") {
		t.Errorf("got %q", text)
	}
}
