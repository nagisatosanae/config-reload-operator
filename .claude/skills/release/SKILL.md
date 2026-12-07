---
name: release
description: Get a release of config-reload-operator ready. Sets the version in every place that carries it, runs the tests and hands over the commit and tag commands. The user runs them.
argument-hint: "[new version, such as 0.6.0]"
disable-model-invocation: true
---

# Release

Get version `$ARGUMENTS` ready to tag.

You do not run `git commit`, `git push` or `git tag`. The user does. This
skill ends with the commands for them.

The operator and the watcher are used at the same version, because the
`CONFIG_RELOAD_*` names are a contract between them. So one version goes
into every place below, also when only one image changed.

## 1. Set the version

Read the version that `charts/config-reload-operator/Chart.yaml` has now.
That is the old version. Then write the new one in these places:

| File | Where |
|---|---|
| `charts/config-reload-operator/Chart.yaml` | `version` and `appVersion` |
| `demo/fluentd/k8s.yaml` | the tag of the `demo-fluentd` image |
| `README.md` | the tag of the `watcher` image in the Dockerfile example |
| `docs/images.md` | the same example, and the `git tag` and `git push` lines |
| `cmd/watcher/Dockerfile` | the tag of the `watcher` image in the comment |

Then check:

```sh
sh "${CLAUDE_SKILL_DIR}/check-versions.sh" <new version> <old version>
```

The script reads each place and exits with 1 when one of them does not
carry the new version. It also prints every other tracked line that still
has the old version. Look at each of those lines. One that tells what an
older release did stays. One that says which version is the current one,
as the overview slides do, is changed.

## 2. Check that the generated files are current

In WSL or on Linux:

```sh
make manifests generate
git status --short
```

If this changes a file, the change belongs in the release commit.

## 3. Run the tests

```sh
make lint
make test
make test-e2e
```

`make test-e2e` needs Docker and builds the images from this checkout, so
it is the rehearsal of the quick start for the new version. Ask the user
whether Docker is running. Do not start it.

Report what passed, with the numbers. If a count differs from the table
in the README section on tests, fix the table.

## 4. Hand over

Use the `handover` skill for the commit. After its commands, add the tag
commands. The user runs them on the commit that was just pushed, when
`develop` and `main` are the same commit:

```sh
git tag v<new version>
git push origin v<new version>
```

## 5. After the user pushed the tag

The tag starts `.github/workflows/images.yml`, which pushes `watcher`,
`demo-fluentd` and `manager` to ghcr.io.

- Wait for the run: `gh run list --workflow images.yml --limit 1`
- Check that each of the three images has the new tag, for example with
  `docker manifest inspect ghcr.io/nagisatosanae/config-reload-operator/watcher:<new version>`
- An image that is pushed for the first time can be private.
  `docs/images.md` says how to make it public.
- Run the README quick start once on a clean cluster. It now pulls the
  released images.

Say plainly which of these you did and which you could not do.
