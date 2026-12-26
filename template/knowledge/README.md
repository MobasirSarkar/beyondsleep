# Knowledge

What your code and git history do not say: decisions, traps and how things connect. One topic per file. The starter pack hands a file to an agent when it becomes relevant, once per session, so nobody has to search and nothing loads for no reason.

Copy this shape into `<topic>.md`:

```markdown
---
paths: api/lib/payments/*
commands: \bstripe\b
words: payments, refund
---
# Payments

- Refunds go through the ledger, never straight to the provider: the nightly report reads the ledger.
```

| Front matter | The file loads when | Written as |
|---|---|---|
| `paths` | an agent opens or edits a matching file | `<repo folder or GitHub name>/<path>`, with `*` for anything |
| `commands` | an agent runs a matching command | regular expressions |
| `words` | your message or the mission names one | whole words |

Separate entries with commas. A file needs at least one of the three.

- Leave out what goes stale: versions, dates, what is deployed. Write down how to look it up.
- Correct a wrong line in place. Do not add an update under it.
- Never put a password, key or token here. Agents read these files.

After an edit, run `python3 -I packs/starter/hooks/knowledge.py check`.
