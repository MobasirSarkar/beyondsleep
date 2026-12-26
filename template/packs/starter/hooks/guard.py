"""Blocks the shell commands your players must never run.

Claude Code runs this before each Bash command, with the call on stdin. The
rules are in guard.json next to this file: protected branches, and patterns
with a reason. The remote's default branch is always protected, and pushing a
tag is always blocked.

It stops honest mistakes, not an agent that hides a command in a script. The
hard limit is the login on the machine: one that cannot merge or release.
"""
import json
import os
import re
import shlex
import subprocess
import sys

RULES = os.path.join(os.path.dirname(os.path.realpath(__file__)), "guard.json")
GIT_VALUE_FLAGS = {"-C", "-c", "--git-dir", "--work-tree", "--namespace"}
PUSH_VALUE_FLAGS = {"-o", "--push-option", "--repo", "--receive-pack", "--exec"}
SHELLS = {"sh", "bash", "zsh", "dash"}
BREAKS = ";|&()`"
EVERY_BRANCH = "*"
MAX_DEPTH = 4


def git(cwd, *args):
    try:
        done = subprocess.run(["git", "-C", cwd, *args], capture_output=True, text=True, timeout=5)
    except (OSError, subprocess.TimeoutExpired):
        return ""
    return done.stdout.strip() if done.returncode == 0 else ""


def segments(command):
    """The command's words, split where the shell starts another command."""
    command = command.replace("\\\n", " ").replace("\n", " ; ")
    lexer = shlex.shlex(command, posix=True, punctuation_chars=BREAKS)
    lexer.whitespace_split = True
    lexer.commenters = ""
    try:
        words = list(lexer)
    except ValueError:  # an open quote, as in a heredoc with an apostrophe
        words = re.sub(r"([;|&()`])", r" \1 ", command).split()
    found = [[]]
    for word in words:
        if word and set(word) <= set(BREAKS):
            found.append([])
        else:
            found[-1].append(word)
    return [words for words in found if words]


def nested(words):
    """Commands inside the words: what bash -c runs, and $(...) or `...` in a quoted string."""
    for i, word in enumerate(words):
        if os.path.basename(word) in SHELLS and i + 2 < len(words) and re.fullmatch(r"-\w*c", words[i + 1]):
            yield words[i + 2]
        for match in re.finditer(r"\$\((.*)\)|`([^`]*)`", word, re.S):
            yield match[1] or match[2] or ""


def git_call(words, cwd):
    """(subcommand, its arguments, the folder it runs in), or None when the words run no git."""
    at = next((i for i, word in enumerate(words) if os.path.basename(word) == "git"), None)
    if at is None:
        return None
    rest = words[at + 1:]
    while rest and rest[0].startswith("-"):
        if rest[0] == "-C" and len(rest) > 1:
            cwd = os.path.join(cwd, os.path.expanduser(rest[1]))
        rest = rest[2:] if rest[0] in GIT_VALUE_FLAGS else rest[1:]
    return (rest[0], rest[1:], cwd) if rest else None


def pushed(args, cwd, current):
    """What git push would change: (branches, whether it moves a tag)."""
    names, branches, tag, delete, skip = [], [], False, False, False
    for word in args:
        if skip:
            skip = False
        elif word in PUSH_VALUE_FLAGS:
            skip = True
        elif word in ("--all", "--branches", "--mirror"):
            branches.append(EVERY_BRANCH)
        elif word in ("--tags", "--follow-tags", "tag"):
            tag = True
        elif word in ("-d", "--delete"):
            delete = True
        elif not word.startswith("-") and not re.match(r"\d?[<>]", word):
            names.append(word)
    refs = names[1:]
    if not refs and not branches and not tag:
        refs = ["HEAD"]
    for ref in refs:
        source, colon, target = ref.lstrip("+").partition(":")
        target = target if colon else source
        if colon and not source and not target:
            target = EVERY_BRANCH
        elif target in ("HEAD", "@"):
            target = current or git(cwd, "symbolic-ref", "--short", "HEAD")
        if target.startswith("refs/tags/") or delete and re.match(r"v\d", target):
            tag = True
        elif target and target != EVERY_BRANCH and not target.startswith("refs/") and git(cwd, "tag", "--list", target):
            tag = True
        else:
            branches.append(target.removeprefix("refs/heads/"))
    return branches, tag


def refusal(command, cwd, rules, depth=0):
    """Why the command is blocked, or None."""
    if depth > MAX_DEPTH:
        return "This command is nested too deeply to check."
    for rule in rules["deny"]:
        if re.search(rule["pattern"], command, re.I | re.S):
            return rule["reason"]
    current = ""
    for words in segments(command):
        for inner in nested(words):
            reason = refusal(inner, cwd, rules, depth + 1)
            if reason:
                return reason
        if words[0] == "cd" and len(words) > 1:
            cwd = os.path.join(cwd, os.path.expanduser(words[1]))
        call = git_call(words, cwd)
        if call is None:
            continue
        subcommand, args, folder = call
        if subcommand in ("checkout", "switch") and args and "--" not in args:
            # The branch a later push in the same command would send.
            current = args[-1]
        if subcommand != "push":
            continue
        branches, tag = pushed(args, folder, current)
        if tag:
            return "A person pushes tags: a tag can start a release."
        default = git(folder, "symbolic-ref", "--short", "refs/remotes/origin/HEAD").removeprefix("origin/")
        for name in branches:
            if name == EVERY_BRANCH or name and name in (default, *rules["protected_branches"]):
                return "Protected branches change only through a pull request. Push your own branch by name."
    return None


def load():
    with open(RULES, encoding="utf-8") as f:
        rules = json.load(f)
    if not isinstance(rules["protected_branches"], list):
        raise TypeError("protected_branches must be a list")
    for rule in rules["deny"]:
        re.compile(rule["pattern"])
        if not isinstance(rule["reason"], str):
            raise TypeError("each reason must be text")
    return rules


def main():
    try:
        call = json.load(sys.stdin)
        reason = refusal(call["tool_input"]["command"], call.get("cwd") or os.getcwd(), load())
    except Exception as error:  # a guard that cannot judge must block
        reason = f"The guard could not check this command ({type(error).__name__}: {error}). Its rules are in {RULES}."
    if reason:
        print(json.dumps({"hookSpecificOutput": {
            "hookEventName": "PreToolUse",
            "permissionDecision": "deny",
            "permissionDecisionReason": reason + " Leave this step to the owner and say so in the pull request.",
        }}))


if __name__ == "__main__":
    main()
