---
name: handover
description: Hand finished work to the user to commit. Use when a change is done and checked, or when the user asks for a commit message or the git commands. Writes the message to reference/commit-message.txt and prints the commands. Does not run git commit, git push or git tag.
---

# Hand over a change

The user makes every commit, push and tag. Your part ends with a commit
message in a file and the commands to run. Run `git commit`, `git push`
or `git tag` only when the user asks for it in that same message.

## 1. Look at what the commit will take

```sh
git status --short
git diff --stat
```

The user stages with `git add -A`, so everything in the working tree goes
in. Check these, and say so plainly when one is off:

- A file that is not part of this change, such as a scratch file or a
  change left from other work.
- A generated file that changed and must go in, or one that should have
  changed and did not. See the `change-api-types` skill.
- Text that should be English and is not. See the `conventions` skill.
- `git check-ignore -q reference/commit-message.txt` must succeed. If it
  fails, the message file would be committed too.

## 2. Say what was checked

Name the tests that ran and their result, with the numbers. Name what did
not run, and why. A change that was not tried is handed over as not tried.
Keep apart what you measured and what you only reasoned.

## 3. Write the message

Write it to `reference/commit-message.txt`. It is a file because a message
typed into the command depends on the shell that runs it.

- The subject says what the commit does and starts with a verb: "Add",
  "Fix", "Drop". No period at the end.
- An empty line, then the body: what changed and why, in short plain
  sentences. Write what a reader of the log needs a year from now, not
  the steps you took.
- No line longer than 72 columns. LF line endings.
- No trailers: no `Co-Authored-By`, no "Generated with". The log shows the
  user and nobody else.

`git log -5` shows the style in use.

## 4. Print the commands

Each command goes in its own code block, so each can be run on its own:

```sh
git add -A
git commit -F reference/commit-message.txt
git push
git push origin develop:main
git fetch origin main:main
```

Work happens on `develop`. The last two commands bring `main` on GitHub
and the local `main` up to it. Leave them out when the user wants the
change to stay on `develop`.

## 5. After the user committed

When the user says it is done, look at the result:

```sh
git show --stat HEAD
gh run list --commit "$(git rev-parse HEAD)"
```

The commit should hold the files you named and nothing else.
`gh run list --commit` needs the full hash. A short one matches nothing.
