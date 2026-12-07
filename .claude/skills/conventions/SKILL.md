---
name: conventions
description: How text is written in this repository. Use before writing or changing a code comment, a test name, a log or error message, a doc, the README or a commit message.
---

# Writing in this repository

## Language

Everything that goes into the repository is English: code comments, docs,
the README, commit messages. `CLAUDE.md` is Korean, and so are the
overview slides in `docs/`. Leave those as they are.

Nothing from `notes/` is copied into a file that is committed.

## Style

Write the way you would explain it to a colleague at the next desk.

- Short sentences and plain words.
- No sales words: robust, seamless, powerful, leverage, comprehensive.
- No emoji. No list where two sentences do.
- Say the exact condition. Not "this may fail", but "this fails when the
  mount path already holds another volume".

## Comments

A comment says why, or what the reader cannot see in the code:

```go
// The Pod is not ready until the webhook server is listening.
if err := mgr.AddReadyzCheck("webhook", mgr.GetWebhookServer().StartedChecker()); err != nil {
```

Do not repeat what the next line says. Do not tell how the code used to
be. That belongs in the commit message.

## Test names

A test name is a sentence about what the code does:

- `TestEntrypointStartsTheAppWhenTheWatcherCannotRun`
- `TestWatchDoesNotReloadWhenCheckFails`
- `TestKeepWatchingSurvivesAPanic`

A Ginkgo case finishes the sentence that `Describe` starts:
`Describe("ConfigReloadPolicy controller")` and
`It("gets its defaults from the API server")`.

## Messages the code prints

A log line or an error says what happened and names the thing: the
namespace, the Deployment, the policy. The e2e test looks for some of
them word for word. `CLAUDE.md` lists which. Change the test together
with the message.

## Names

- Follow kubebuilder: `<Kind>Defaulter`, `<Kind>Validator`,
  `Setup<Kind>WebhookWithManager`, `internal/webhook/<version>/`.
- These names are fixed: the repository and the chart
  `config-reload-operator`, the kind `ConfigReloadPolicy`, the binaries
  `manager` and `watcher`.

## Docs

Each thing is written down once.

| File | Holds |
|---|---|
| `README.md` | how to use it |
| `docs/design.md` | why it is built this way |
| `docs/images.md` | the images and how to release |
| `CLAUDE.md` | how to work in this repository |

In the README, change only the part you were asked to change. Do not add
a section, a list item or a badge on your own. Offer it in the chat. The
cost of a choice that was made on purpose is told where the choice is
explained. It is not a limit.

## Commit messages

See the `handover` skill.

## Files

Text files end their lines with LF. `.gitattributes` makes git store them
that way. A start script with CRLF does not run in a container.
