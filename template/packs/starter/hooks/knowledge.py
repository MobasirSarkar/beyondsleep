"""Hands an agent your notes when they become relevant, so it never has to search.

  knowledge.py hook    a Claude Code hook event on stdin
  knowledge.py list    every note and what loads it
  knowledge.py check   notes that can never load

Notes are the Markdown files in knowledge/ of your base repo. Its README says
how to write one. Set BEYOND_KNOWLEDGE to read them from another folder.
"""
import fnmatch
import glob
import hashlib
import json
import os
import re
import subprocess
import sys

BASE = os.path.abspath(os.path.join(os.path.dirname(os.path.realpath(__file__)), "../../.."))
NOTES = os.environ.get("BEYOND_KNOWLEDGE") or os.path.join(BASE, "knowledge")
SEEN = os.path.join(os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache"), "beyond-knowledge")
# Claude Code moves longer hook output into a file, which would cost the agent a turn to read.
MAX_CHARS = 9000
KEYS = ("paths", "commands", "words")


def load():
    notes = []
    for path in sorted(glob.glob(os.path.join(NOTES, "*.md"))):
        if os.path.basename(path) == "README.md":
            continue
        with open(path, encoding="utf-8") as f:
            text = f.read()
        note = {"name": os.path.basename(path), "path": path, **{key: [] for key in KEYS}}
        head = re.match(r"---\n(.*?)\n---\n", text, re.S)
        for line in head[1].splitlines() if head else []:
            key, _, value = line.partition(":")
            if key in KEYS:
                note[key] = [v.strip() for v in value.split(",") if v.strip()]
        note["body"] = text[head.end():].strip() if head else text.strip()
        note["id"] = hashlib.sha256((path + text).encode()).hexdigest()[:16]
        notes.append(note)
    return notes


def git(folder, *args):
    done = subprocess.run(["git", "-C", folder, *args], capture_output=True, text=True, timeout=5)
    return done.stdout.strip() if done.returncode == 0 else ""


def keys_of(path):
    """path as <repo>/<path in repo>, by folder name and by GitHub name: a worktree's folder has another name."""
    folder = path if os.path.isdir(path) else os.path.dirname(path)
    root = git(folder, "rev-parse", "--show-toplevel") if os.path.isdir(folder) else ""
    if not root:
        return []
    names = {os.path.basename(root), os.path.basename(git(root, "remote", "get-url", "origin")).removesuffix(".git")}
    inside = os.path.relpath(os.path.realpath(path), os.path.realpath(root))
    return [f"{name}/{inside}" for name in names if name]


def touched(event):
    """Files a tool call opened, or that a shell command names."""
    cwd, given = event.get("cwd") or os.getcwd(), event.get("tool_input") or {}
    if event.get("tool_name") == "Bash":
        words = re.findall(r"[^\s'\"`;|&()<>=]+", given.get("command") or "")
        named = [os.path.join(cwd, os.path.expanduser(w)) for w in words if "/" in w or "." in w]
        return [p for p in named if os.path.isfile(p)][:20]
    path = given.get("file_path") or given.get("notebook_path")
    return [os.path.join(cwd, path)] if path else []


def relevant(event, notes):
    if event.get("hook_event_name") == "UserPromptSubmit":
        prompt = event.get("prompt") or ""
        return [n for n in notes if any(re.search(rf"(?<!\w){re.escape(w)}(?!\w)", prompt, re.I) for w in n["words"])]
    keys = [key for path in touched(event) for key in keys_of(path)]
    command = (event.get("tool_input") or {}).get("command") or ""
    return [n for n in notes
            if any(fnmatch.fnmatchcase(key, p) for key in keys for p in n["paths"])
            or any(re.search(c, command) for c in n["commands"])]


def first_time(event, note):
    """True once per session and note. Tool calls run in parallel, so creating the file decides."""
    # A subagent has its own context, so it gets its own copy.
    session = re.sub(r"[^\w-]", "", f"{event.get('session_id')}-{event.get('agent_id') or 'main'}")
    os.makedirs(os.path.join(SEEN, session), exist_ok=True)
    try:
        os.close(os.open(os.path.join(SEEN, session, note["id"]), os.O_CREAT | os.O_EXCL))
        return True
    except FileExistsError:
        return False


def hook():
    event = json.load(sys.stdin)
    parts, left = [], []
    for note in relevant(event, load()):
        if not first_time(event, note):
            continue
        part = f"Team knowledge from {note['path']}:\n\n{note['body']}"
        if sum(map(len, parts)) + len(part) > MAX_CHARS:
            left.append(note["path"])
        else:
            parts.append(part)
    if left:
        parts.append("More knowledge for this work, too long to show here: " + ", ".join(left))
    if parts:
        print(json.dumps({"hookSpecificOutput": {
            "hookEventName": event["hook_event_name"], "additionalContext": "\n\n".join(parts)}}))


def check(notes):
    problems = []
    for note in notes:
        if not any(note[key] for key in KEYS):
            problems.append(f"{note['name']}: nothing loads it; give it paths, commands or words")
        if len(note["body"]) > MAX_CHARS // 2:
            problems.append(f"{note['name']}: {len(note['body'])} characters; split it by topic")
        for pattern in note["commands"]:
            try:
                re.compile(pattern)
            except re.error as error:
                problems.append(f"{note['name']}: bad pattern {pattern}: {error}")
        for pattern in note["paths"]:
            if "/" not in pattern:
                problems.append(f"{note['name']}: {pattern} names no repo; write <repo>/<path>")
    return problems


def main(args):
    if args == ["hook"]:
        try:
            hook()
        except Exception as error:  # a missing note must never stop an agent's work
            print(f"knowledge: {error}", file=sys.stderr)
        return 0
    if args == ["list"]:
        for note in load():
            print(note["name"], *(f"{key}: {', '.join(note[key])}" for key in KEYS if note[key]), sep="  ")
        return 0
    if args == ["check"]:
        problems = check(load())
        print("\n".join(problems) or "every note can load")
        return 1 if problems else 0
    print(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
