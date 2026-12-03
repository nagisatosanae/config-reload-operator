# config-reload-operator

[![Tests](https://github.com/nagisatosanae/config-reload-operator/actions/workflows/test.yml/badge.svg)](https://github.com/nagisatosanae/config-reload-operator/actions/workflows/test.yml)
[![Lint](https://github.com/nagisatosanae/config-reload-operator/actions/workflows/lint.yml/badge.svg)](https://github.com/nagisatosanae/config-reload-operator/actions/workflows/lint.yml)
[![Images](https://github.com/nagisatosanae/config-reload-operator/actions/workflows/images.yml/badge.svg)](https://github.com/nagisatosanae/config-reload-operator/actions/workflows/images.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/nagisatosanae/config-reload-operator)](go.mod)
[![Latest tag](https://img.shields.io/github/v/tag/nagisatosanae/config-reload-operator?include_prereleases&sort=semver)](https://github.com/nagisatosanae/config-reload-operator/tags)

Reload an app's config with a signal when its ConfigMap changes. The Pod is
not replaced.

## Technical Overview

[View Presentation Slides](https://nagisatosanae.github.io/config-reload-operator/technical%20overview%20slides.html)

## Background

Many apps do not notice when their config files change. But they read the
config again when they get a signal, usually `SIGHUP`. NGINX, Apache httpd,
PostgreSQL, pgbouncer and Fluentd all work this way.

On Kubernetes, the usual way to apply a changed ConfigMap is to restart the
Deployment, so every Pod is replaced. Tools like
[Reloader](https://github.com/stakater/Reloader) do that for you. This is a
good fit for many apps. It costs more for apps that hold long connections,
keep data in memory or start slowly.

The other way is to keep the Pod and send the signal yourself. I did this
once for Fluentd running as a sidecar: a small program watched the config
files and sent the signal. As I remember it, the start script was two
lines:

```sh
watcher &
exec fluentd -c /fluentd/etc/fluent.conf
```

It worked, but it left room to improve.

| Room to improve | What it meant |
|---|---|
| Nothing looked after the watcher. | A watcher that died would go unnoticed. The container would look healthy and reloads would just stop. |
| Every file event caused a reload. | One ConfigMap update makes several file events, so one change could reload the app more than once. Saving the same content again also caused a reload. |
| There was no check before the reload. | A broken config went to the app as it was. |
| The path and the signal were fixed in the image. | Every app needed its own build. |
| Nothing reported a wrong setup. | It failed without a message. |

This project is that idea made general, with these points fixed or made
smaller. What is left is under [Limits](#limits).

## How it works

There are three parts.

- The **watcher** is a small Go binary inside the app's image. A start
  script starts it and then turns into the command the image ran before.
  So PID 1 is what it is without the watcher, usually the app, and the
  watcher is its child. The watcher watches the config directory. When the
  content changes, it checks the new config and sends the signal to its
  parent. The Fluentd image of the demo starts with `tini`. There `tini`
  is PID 1 and hands the signal on to Fluentd.
- The **webhook** reads `ConfigReloadPolicy` objects. A policy names a
  Deployment and, for each container, a ConfigMap and the path to mount it
  at. When a Pod of that Deployment is created, the webhook adds the
  ConfigMap volume, its mount and the watcher's settings as
  `CONFIG_RELOAD_*` environment variables. It only does this for a Pod
  that asks for it with an annotation. The Deployment itself is never
  changed.
- The **controller** writes into the status of the policy how many Pods
  carry the settings. It writes nothing else.

```text
When a Pod starts:

  ConfigReloadPolicy, and the annotation on the Pod template
    --> the webhook adds the volume, the mount and CONFIG_RELOAD_* env
    --> the start script starts the watcher and turns into the app

Every config change after that:

  the ConfigMap changes
    --> the kubelet updates the files in the Pod (up to about 90 seconds)
    --> the watcher sees new content and waits for a quiet moment
    --> the watcher runs the check command, for example "fluentd --dry-run"
    --> the watcher sends SIGHUP to the app
    --> the app reads its config again: same Pod, no restart
```

Most of the time between a ConfigMap change and the reload is the kubelet.
It writes the new files when it syncs the Pod again. It does that every 60
to 90 seconds.

The webhook and the controller are not on the reload path. Reloads keep
working while both are down. The watcher never talks to the Kubernetes API,
so app Pods need no extra permissions.

The webhook is asked when a Pod is created, when a Deployment with the
annotation is applied and when a policy is created. A Pod that runs is
never changed, also not when its policy is deleted. But while the policy is
gone, a Deployment that still has the annotation cannot start new Pods.
With `Ignore` they start without the settings. Why it is built this way is
in [docs/design.md](docs/design.md).

## What is better now

| What it does | Why it helps |
|---|---|
| Sends a signal instead of restarting the Pod. | The Pod stays, with its address and its volumes. No new Pod has to be scheduled and started. The app reloads the way it was built to. |
| Compares the content of the files, not the file events. | No reload when nothing really changed. |
| Waits for a quiet time, 3 seconds by default. | The six file events of one ConfigMap update become one reload. |
| Can run a check command first, such as `fluentd --dry-run`. | A broken config is not loaded. The app keeps running with the old one. |
| The image's own command is PID 1, and the watcher is its child. | Stop signals reach the app as they do without the watcher, and the container exits with the app's exit code. A watcher that fails cannot stop the app. |
| Settings come from a policy, not from the image. | One image works for any path and any signal. |
| The policy has a status. | A Deployment, a container or an annotation that is missing shows up as `Ready=False` with a reason, and you see how many Pods carry the settings. The status does not look inside a Pod: a watcher that stopped or a check that failed is only in the Pod's log. |
| Only new Pods get the settings. | Your Deployment is never changed and a Pod that runs is never touched, so there are no surprise rollouts. |
| Deleting a policy changes nothing that runs. | Pods keep their settings until they are replaced. |

Measured on a real cluster with the Fluentd demo: one ConfigMap update made
six file events and one `SIGHUP`. The Fluentd supervisor kept its PID and
started a new worker. The Pod UID and the restart count did not change.

## Quick start

You need a Kubernetes cluster of version 1.30 or newer (kind, minikube or
Docker Desktop), `kubectl` and Helm 3 or newer.

![Demo: Fluentd goes from v1 to v2 in the same Pod](docs/demo.gif)

The GIF shows steps 3 to 5 below. It is drawn from the output of a real run,
and the wait for the kubelet is cut out.

```sh
git clone https://github.com/nagisatosanae/config-reload-operator.git
cd config-reload-operator
```

**1. Install the operator.** This is the webhook and the controller.

```sh
helm upgrade --install config-reload-operator ./charts/config-reload-operator \
  --namespace config-reload-operator-system --create-namespace --wait
```

`upgrade --install` installs the chart, or updates it when it is already
there. So this step is safe to run again. `--wait` comes back when the
webhook and the controller are ready. Without it the next step can fail,
because the webhook does not answer yet.

**2. Add a policy and start the demo app.** The demo is Fluentd with the
watcher in its image. Its config comes from the ConfigMap `fluentd-config`.
It writes one record a second to its log, and the record names the config.
The policy goes in first. A Deployment whose Pods could not get their
settings is turned down when you apply it.

```sh
kubectl create namespace demo --save-config
kubectl apply -f config/samples/reload_v1alpha1_configreloadpolicy.yaml
kubectl apply -f demo/fluentd/k8s.yaml
kubectl rollout status deployment/fluentd-demo -n demo
kubectl wait --for=condition=Ready configreloadpolicy/fluentd-reload -n demo --timeout=60s
kubectl get configreloadpolicies -n demo
```

```text
NAME             WORKLOAD       READY   REASON     PODS   INJECTED   AGE
fluentd-reload   fluentd-demo   True    Injected   1      1          30s
```

The Pod template of the demo Deployment has the annotation
`reload.nagisatosanae.github.io/inject: "true"`. So the webhook gives the
new Pod the ConfigMap volume, its mount and the watcher's settings. The
Deployment has none of them, and
`kubectl get deployment fluentd-demo -n demo -o yaml` shows it as you
applied it. The Pod starts one time and is not replaced in the next steps.

**3. Look at the Pod and its log.** Remember the Pod name.

```sh
kubectl get pods -n demo
kubectl logs -n demo deploy/fluentd-demo --tail=1
```

```text
2026-11-27 13:46:24.008892263 +0000 demo: {"config":"v1"}
```

**4. Change the config from v1 to v2.**

```sh
sed 's/"v1"/"v2"/' demo/fluentd/k8s.yaml | kubectl apply -f -
```

**5. Follow the watcher log.** The kubelet needs up to about a minute and a
half to bring the new files into the Pod. This command stays open and shows
the lines when it happens.

```sh
kubectl logs -f -n demo deploy/fluentd-demo | grep -E "content changed|sending"
```

```text
2026/11/27 13:47:31 6 events, content changed
2026/11/27 13:47:31 sending SIGHUP
```

When you see these two lines, press `Ctrl+C`. Fluentd now starts a new
worker with the new config, which takes a second or two. Then look at the
log and the Pod.

```sh
kubectl logs -n demo deploy/fluentd-demo --tail=1
kubectl get pods -n demo
```

```text
2026-11-27 13:47:43.045229769 +0000 demo: {"config":"v2"}
```

The record says `v2`. The Pod name is the same and `RESTARTS` is still 0.

**6. Try a broken config.** This misspells the output plugin: `stdout`
becomes `stdot`.

```sh
sed -e 's/"v1"/"v2"/' -e 's/@type stdout/@type stdot/' demo/fluentd/k8s.yaml | kubectl apply -f -
```

Follow the log again. After up to about a minute and a half it shows that
the check failed. Press `Ctrl+C` when you see the line.

```sh
kubectl logs -f -n demo deploy/fluentd-demo | grep "check failed"
```

```text
2026/11/27 13:48:52 check failed, not reloading: fluentd: exit status 1: ... error="Unknown output plugin 'stdot'. Run 'gem search -rd fluent-plugin' to find plugins"
```

No signal was sent, and Fluentd still writes `v2`. Without the check this
config would have stopped Fluentd: a reload ends its worker, and the new
worker cannot start with a plugin that does not exist.

```sh
kubectl logs -n demo deploy/fluentd-demo --tail=1
```

```text
2026-11-27 13:49:03.031055334 +0000 demo: {"config":"v2"}
```

**7. Clean up.**

```sh
kubectl delete -f config/samples/reload_v1alpha1_configreloadpolicy.yaml
kubectl delete -f demo/fluentd/k8s.yaml
helm uninstall config-reload-operator --namespace config-reload-operator-system
kubectl delete crd configreloadpolicies.reload.nagisatosanae.github.io
```

Helm does not delete the CRD, so the last line does. It also deletes every
ConfigReloadPolicy in the cluster. Leave it out on a cluster where others
use the operator.

**Start again.** After the clean-up you can go back to step 1. On a kind
cluster you can also throw the cluster away and make a new one. That takes
about a minute.

```sh
kind delete cluster && kind create cluster
```

## Use it with your own app

The steps below use Fluentd as the example. Fluentd does not read its
config again by itself when the file changes. Something has to send it a
signal. These steps make the watcher do that. Any other app that reloads on
a signal works the same way.

**1. Put the watcher in your image.** It is one static binary and a small
start script. Copy both, make the script the entrypoint, and give it the
command your image ran before.

```dockerfile
FROM fluent/fluentd:v1.20-debian-1
COPY --from=ghcr.io/nagisatosanae/config-reload-operator/watcher:0.5.0 \
     /watcher /watcher-entrypoint.sh /usr/local/bin/
ENTRYPOINT ["/usr/local/bin/watcher-entrypoint.sh"]
CMD ["tini", "--", "/bin/entrypoint.sh", "fluentd"]
```

`CMD` is what the base image ran before: its `ENTRYPOINT` followed by its
`CMD`. This command shows both:

```sh
docker inspect --format '{{json .Config.Entrypoint}} {{json .Config.Cmd}}' fluent/fluentd:v1.20-debian-1
```

The Fluentd image starts with `tini`, so `tini` is PID 1 here, as it is
without the watcher. It hands the watcher's signal on to Fluentd.

The script needs a shell in the image. Without a policy it only starts the
app, so the image is safe to use anywhere. A `command:` on the container in
your Deployment replaces the entrypoint, and then no watcher starts. More
about this and the images is in [docs/images.md](docs/images.md).

**2. Write a policy** in the same namespace as the Deployment. A Deployment
has one policy. The policy lists the containers that get the settings.

```yaml
apiVersion: reload.nagisatosanae.github.io/v1alpha1
kind: ConfigReloadPolicy
metadata:
  name: fluentd-reload
  namespace: demo
spec:
  workloadRef:
    name: fluentd-demo
  containers:
    - name: fluentd
      configMapRef:
        name: fluentd-config
      mountPath: /fluentd/etc
      reload:
        signal: SIGHUP
        debounceSeconds: 3
        validateCommand: ["fluentd", "--dry-run", "-q", "-c", "/fluentd/etc/fluent.conf"]
```

| Field | Default | Meaning |
|---|---|---|
| `spec.workloadRef.name` | required | The Deployment to reload. It cannot be changed later. A second policy for the same Deployment is rejected. |
| `spec.containers` | required | One entry for each container that gets the settings. The fields below are in an entry. |
| `name` | required | The container that runs the watcher and the app. |
| `configMapRef.name` | required | The ConfigMap with the config files. The webhook mounts it in that container. |
| `mountPath` | required | The directory where the ConfigMap is mounted. The watcher watches it. An absolute path with no slash at the end. |
| `reload.signal` | `SIGHUP` | `SIGHUP`, `SIGUSR1` or `SIGUSR2`. |
| `reload.debounceSeconds` | `3` | How long the files must stay quiet before the reload. 0 to 3600. |
| `reload.validateCommand` | none | A command that checks the new config. It runs in the container, without a shell, for at most 10 seconds. If it fails, no signal is sent. |

`kubectl get configreloadpolicies` (short name `crp`) shows if a policy is
working.

| Reason | Ready | Meaning |
|---|---|---|
| `Injected` | True | Every Pod carries the settings. |
| `Accepted` | True | There are no Pods yet. New ones get the settings. |
| `NotInjected` | False | A Pod runs without the settings. |
| `Outdated` | False | A Pod carries settings that differ from the policy as it is now. |
| `WorkloadNotFound` | False | There is no Deployment with that name. |
| `ContainerNotFound` | False | The Deployment has no container with that name. |
| `NotOptedIn` | False | The Pod template of the Deployment does not have the annotation. |

The controller only reports. A Pod that runs gets the current settings when
it is replaced, for example with `kubectl rollout restart`.

**3. Add the annotation to the Pod template of your Deployment.**

```yaml
spec:
  template:
    metadata:
      annotations:
        reload.nagisatosanae.github.io/inject: "true"
```

You do not mount the ConfigMap yourself. The webhook mounts it in every new
Pod, at the path the policy names. If the container already mounts the same
ConfigMap at that path, that mount is used. Do not use `subPath`: the
kubelet never updates files that are mounted with it.

The policy must be there before the Deployment. A Deployment whose Pods
cannot get their settings is rejected when you apply it, and the message
says why. That is `webhook.failurePolicy: Fail`, the default. With `Ignore`
it is let in with a warning, and its Pods start as you wrote them, without
the ConfigMap. Keep `Fail` for an app that cannot run without its
ConfigMap.

The Helm chart has its own page:
[charts/config-reload-operator](charts/config-reload-operator/README.md).

## Run the tests

You need Go 1.26 and `make`, on Linux or WSL. The watcher uses Linux system
calls, so its tests do not run on Windows or macOS.

```sh
go test -short ./...   # fast: plain Go tests only, a few seconds
make test              # everything but the e2e test
make test-e2e          # the quick start on a kind cluster
make lint              # golangci-lint
```

`make test` also runs the webhook and controller tests. They start a real
API server and etcd on your machine with envtest. No cluster is needed, and
`make` downloads the two binaries the first time.

`make test-e2e` runs the quick start above on a kind cluster of its own. It
builds the manager and the demo image from your checkout, installs the chart
and follows the steps with the files of the quick start. It needs Docker,
`kubectl` and `helm`, and takes about 7 minutes. The cluster is deleted
when the test passes. When it fails, the test prints the state of the
cluster before it cleans up, and the cluster stays for the next run.
`make cleanup-test-e2e` deletes it.

| Part | Tests | What they cover |
|---|---|---|
| watcher | 25 Go tests | Content hash with the kubelet's symlink layout, quiet time, the check command, settings from the environment, the start script, a watch process that fails without hurting the app. |
| webhook and controller | 76 envtest cases and 8 Go tests | Defaults and bad values at the API server, a second policy for a Deployment, what the webhook puts on a new Pod, every reason a Pod is rejected and the same Pods under Ignore, the same check when a Deployment is applied, the Pod counts in the status, every not-ready reason, nothing written to a Deployment or to a Pod that runs. |
| everything together | 6 e2e steps | The demo Deployment turned down without a policy, the settings on the new Pod, a reload in the same Pod, a broken config kept out, a reload while the webhook and the controller are stopped, the running Pod left alone when the policy is deleted. |

GitHub Actions runs the tests, the e2e test and the linter on every push.

**What the tests do not cover.** The e2e test uses the chart's default
values, so `failurePolicy` is `Fail`. `Ignore` is covered by the envtest
cases only. An upgrade from an older release is not tested.

## Limits

- Only Deployments are supported.
- Nothing restarts the watcher. It starts watching again by itself after a
  failure, but when its process is killed, reloads stop until the Pod is
  replaced. `watcher --healthcheck` lets a probe notice.

You do not need this project for apps that read their config again on their
own, or for apps where a restart is cheap.
