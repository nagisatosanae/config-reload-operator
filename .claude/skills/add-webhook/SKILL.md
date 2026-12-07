---
name: add-webhook
description: How an admission webhook is added to this repository. Use when adding a webhook, or a default or a check for a kind. kubebuilder cannot scaffold it here, so the files are written by hand in kubebuilder's places and with its names.
---

# Add a webhook

## Why by hand

`kubebuilder create webhook` does not finish in this repository. It looks
for `cmd/main.go`, and the entry point here is `cmd/manager/main.go`,
because there are two binaries. So the files are written by hand, in the
places and with the names kubebuilder would use.

Before you write, tell the user which kubebuilder command would make this
piece, and how your files will differ from its output. In a new, empty
project the command runs, and its output can be read there.

## 1. Decide what a failure does

The reload is an extra. It must never be the reason an app is down.
Answer these before any code:

- What happens to the user's request when this webhook finds a problem?
  The Pod and Deployment webhooks follow `--webhook-failure-policy`:
  `Fail` rejects with the reason in the message, `Ignore` lets the object
  through as the user wrote it.
- Can a rejection hurt a running app? Rejecting a policy cannot, so the
  policy webhook always rejects. Rejecting a Pod can.
- What happens while no webhook Pod is up? That is `failurePolicy` in the
  chart. It comes from the same chart value as the flag, and the two must
  not drift apart.

## 2. The files

| What | Where |
|---|---|
| Webhook | `internal/webhook/<version>/<kind>_webhook.go` |
| Types | `<Kind>Defaulter`, `<Kind>Validator` |
| Setup function | `Setup<Kind>WebhookWithManager` |
| Tests | `<kind>_webhook_test.go` next to it |
| Code shared with the controller | `internal/settings/` |

Register it in `cmd/manager/main.go`, inside the block that runs only when
`--webhook-cert-path` is set.

## 3. The chart

There are no `+kubebuilder:webhook` markers. The registration is written
in `charts/config-reload-operator/templates/webhook.yaml`. A new entry
needs:

- `clientConfig.service.path`, the same path the Go code serves
- `rules`, as narrow as the webhook needs
- `matchConditions`, so the API server calls it only for objects that ask
  for it
- `failurePolicy` and `timeoutSeconds` from the chart values
- `sideEffects: None`

If the webhook reads something from the API server, its role needs a rule
for it. The webhook's role is only in
`charts/config-reload-operator/templates/rbac.yaml`.

## 4. Names in two places

The path and the match expression now stand in Go and in the chart.
`TestChartMatchesTheWebhook` in `internal/webhook/v1/pod_webhook_test.go`
fails when the two differ. Add the new path and expression to its list.

## 5. Test

The envtest API server calls the webhook for real. Give the suite of the
package (`webhook_suite_test.go`) the webhook configuration, and test
through the API: create the object and look at what comes back.

envtest has no ReplicaSet controller. A test that needs a Pod of a
Deployment makes it itself, with `internal/testutil`.

Run `make test`. If the number of tests changes, fix the table in the
README.
