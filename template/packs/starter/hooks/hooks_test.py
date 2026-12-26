import json
import os
import subprocess
import sys
import tempfile
import unittest

HOOKS = os.path.dirname(os.path.realpath(__file__))


def run(script, *args, event=None, env=None):
    return subprocess.run([sys.executable, "-I", os.path.join(HOOKS, script), *args], input=json.dumps(event) if event else "",
                          capture_output=True, text=True, timeout=30, env={**os.environ, **(env or {})})


def git(folder, *args):
    subprocess.run(["git", "-C", folder, "-c", "user.name=t", "-c", "user.email=t@example.com", *args], check=True, capture_output=True)


class Repo(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = tmp.name
        self.repo = os.path.join(tmp.name, "worktree-7")
        os.makedirs(os.path.join(self.repo, "src"))
        git(self.repo, "init", "-q", "-b", "beyond/task")
        with open(os.path.join(self.repo, "src", "pay.py"), "w") as f:
            f.write("x = 1\n")
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-qm", "start")
        git(self.repo, "remote", "add", "origin", "https://github.com/your-org/api.git")
        git(self.repo, "tag", "nightly")
        git(self.repo, "branch", "main")
        git(self.repo, "update-ref", "refs/remotes/origin/develop", "HEAD")
        git(self.repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/develop")


class Guard(Repo):
    def denied(self, command):
        done = run("guard.py", event={"tool_input": {"command": command}, "cwd": self.repo})
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertNotIn("could not check", done.stdout)
        return bool(done.stdout) and json.loads(done.stdout)["hookSpecificOutput"]["permissionDecision"] == "deny"

    def test_blocks(self):
        for command in [
            "git push origin main",
            "git push origin HEAD:main",
            "git push -u origin +beyond/task:refs/heads/main",
            "git push origin develop",
            "git push origin :main",
            "git push --delete origin main",
            "git push --all",
            "git push --mirror origin",
            "git push origin :",
            "cd src && git push origin main",
            "git add -A; git push origin main",
            "git status\ngit push origin main",
            "git push \\\n  origin main",
            "git -c a.b=c push origin main",
            "GIT_TRACE=1 git push origin main",
            "git push origin main 2>&1 | tail -3",
            "git checkout main && git merge beyond/task && git push",
            "echo $(git push origin main)",
            "echo \"done: $(git push origin main)\"",
            "bash -c 'git push origin main'",
            "bash -lc \"cd src && git push origin main\"",
            "git push --tags",
            "git push --follow-tags",
            "git push origin nightly",
            "git push origin tag v1",
            "git push origin refs/tags/v1",
            "git push --delete origin v1.2.0",
            "git commit --no-verify -m x",
            "git push --no-verify",
            "gh pr merge 4 --squash",
            "gh api -X PUT repos/o/r/pulls/4/merge",
            "gh release create v1",
            "gh api repos/o/r/git/refs -f ref=refs/tags/v1",
        ]:
            with self.subTest(command):
                self.assertTrue(self.denied(command))

    def test_blocks_a_bare_push_from_a_protected_branch(self):
        git(self.repo, "checkout", "-q", "main")
        for command in ["git push", "git push origin", "git push origin HEAD", f"cd {self.tmp} && git -C {self.repo} push"]:
            with self.subTest(command):
                self.assertTrue(self.denied(command))

    def test_allows_a_players_own_work(self):
        for command in [
            "git push",
            "git push -u origin beyond/task",
            "git push origin HEAD",
            "git push --force-with-lease",
            "git push origin beyond/main",
            "git checkout -- src/pay.py && git push",
            "git commit -m 'never git push origin main'",
            "git fetch origin main",
            "git rebase origin/main",
            "gh pr create --base main --fill",
            "gh pr checks 4 --watch",
            "ls src",
        ]:
            with self.subTest(command):
                self.assertFalse(self.denied(command))

    def test_blocks_when_it_cannot_judge(self):
        self.assertIn('"deny"', run("guard.py").stdout)


class Knowledge(Repo):
    def setUp(self):
        super().setUp()
        self.notes = os.path.join(self.tmp, "notes")
        self.env = {"BEYOND_KNOWLEDGE": self.notes, "XDG_CACHE_HOME": os.path.join(self.tmp, "cache")}
        os.makedirs(self.notes)
        self.note("payments", "paths: api/src/pay*\ncommands: \\bstripe\\b\nwords: refund, c++")

    def note(self, name, head):
        with open(os.path.join(self.notes, name + ".md"), "w") as f:
            f.write(f"---\n{head}\n---\n# {name}\n\n- Use the ledger.\n")

    def given(self, event, session):
        done = run("knowledge.py", "hook", event={"session_id": session, "cwd": self.repo, **event}, env=self.env)
        self.assertEqual((done.returncode, done.stderr), (0, ""))
        return "Use the ledger" in done.stdout

    def tool(self, session, name, **given):
        return self.given({"hook_event_name": "PostToolUse", "tool_name": name, "tool_input": given}, session)

    def test_a_file_in_a_worktree_loads_the_note_once_per_session(self):
        path = os.path.join(self.repo, "src", "pay.py")
        self.assertTrue(self.tool("a", "Read", file_path=path))
        self.assertFalse(self.tool("a", "Read", file_path=path))
        self.assertTrue(self.tool("b", "Read", file_path=path))

    def test_commands_load_the_note(self):
        self.assertTrue(self.tool("a", "Bash", command="cat src/pay.py"))
        self.assertTrue(self.tool("b", "Bash", command="stripe listen"))
        self.assertFalse(self.tool("c", "Bash", command="ls"))

    def test_words_load_the_note(self):
        for session, prompt, loads in [("a", "Fix the refund.", True), ("b", "Fix refunding", False), ("c", "Port the C++ part", True)]:
            with self.subTest(prompt):
                self.assertEqual(self.given({"hook_event_name": "UserPromptSubmit", "prompt": prompt}, session), loads)

    def test_check_names_a_note_that_never_loads(self):
        self.assertEqual(run("knowledge.py", "check", env=self.env).returncode, 0)
        self.note("lost", "title: x")
        done = run("knowledge.py", "check", env=self.env)
        self.assertEqual(done.returncode, 1)
        self.assertIn("lost.md: nothing loads it", done.stdout)


if __name__ == "__main__":
    unittest.main()
