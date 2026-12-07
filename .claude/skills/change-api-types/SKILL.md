---
name: change-api-types
description: Steps for a change to the ConfigReloadPolicy API. Use when editing api/v1alpha1/*_types.go or a +kubebuilder marker, including the RBAC markers on the controller.
paths:
  - "api/v1alpha1/**"
---

# Change the API types

The defaults and the validation of `ConfigReloadPolicy` are kubebuilder
markers on the Go types. The CRD, the deep-copy code and the controller's
role are generated from them.

## 1. Before you edit

- A field in the settings of a container is part of the hash that marks a
  Pod. Adding one with a default changes the hash of every policy, so
  after an upgrade every running Pod reads `Outdated`. `TestSettingsHash`
  in `internal/settings` holds the values still. If it fails, do not
  change the values it expects. Stop and tell the user.
- The webhook puts only values from the policy spec into a Pod. A new
  setting that must reach the watcher needs a field in the spec, an env
  name in `internal/webhook/v1/pod_webhook.go` and the same name in
  `cmd/watcher/main.go`.
- Outside the scope of v1, unless the user asks for it: StatefulSet,
  DaemonSet, Secret, HTTP reload, a reference into another namespace,
  label selectors.

## 2. Edit the types or markers, then generate

In WSL or on Linux:

```sh
make manifests generate
```

This rewrites four places. Never edit them by hand. The project settings
refuse such an edit.

- `api/v1alpha1/zz_generated.deepcopy.go`
- `config/crd/bases/`
- `config/rbac/role.yaml`
- `charts/config-reload-operator/crds/`

They go into the same commit as the types.

## 3. What does not follow by itself

- RBAC: `charts/config-reload-operator/templates/rbac.yaml` is written by
  hand. Give the controller's ClusterRole there the same rules as
  `config/rbac/role.yaml`. The webhook's role exists only in the chart.
- The sample policy in `config/samples/`, when the shape of a policy
  changed. The README quick start and the e2e test apply it as it is.
- The README and `docs/design.md`, only where they describe the field you
  changed.
- Helm does not update a CRD on `helm upgrade`. Say so when the change
  needs the new CRD in the cluster.

## 4. Test

```sh
make test
```

The envtest suites run against a real API server, so a test can create a
policy and look at the default it got or at the rejection. Add a case for
each new default and each new rule. If the number of tests changes, fix
the table in the README.
