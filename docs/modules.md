# Module definitions

A module is described by one `PlatformModuleDefinition`
(`config.opendatahub.io/v1alpha1`, cluster-scoped) YAML file plus a local
manifest source (Helm chart or Kustomize tree). The bundled packages
install controllers for `HelmModule` and `KustomizeModule`. Each module
repository can supply a known-good instance fixture: `module test --instance`
creates and owns that fixture while running the compatibility suite. For an
instance applied separately, `module validate <name>` checks the running module
against the platform contract using the settings deploy recorded, and
`module undeploy <name>` tears the installation down.
[Run the bundled examples](mock.md)

## Skeleton

This definition matches the bundled Helm controller package.

```yaml
apiVersion: config.opendatahub.io/v1alpha1
kind: PlatformModuleDefinition
metadata:
  name: helm-module
spec:
  instance:                       # identity of the separately applied module CR
    name: default-helm-module     # optional; defaults to metadata.name
    type:                         # the module CR type the controller watches
      group: components.platform.opendatahub.io
      version: v1alpha1
      kind: HelmModule
  manifests:                      # exactly one backend
    format: helm                  # helm | kustomize
    helm:
      values:                     # literal values merged over chart defaults
        replicas: 1
  relatedImages:                  # image source keys resolved at deploy time
  - RELATED_IMAGE_MOCK_CONTROLLER
  deploy:
    namespace: example-system
    platformVersion: 3.5.0
    imageValues:
      RELATED_IMAGE_MOCK_CONTROLLER: quay.io/example/mock-controller:v1.0.0
  controller:
    deployment:
      name: mock-controller      # optional; defaults to metadata.name
      container:
        image: '{{RELATED_IMAGE_MOCK_CONTROLLER}}'
        env:
        - name: LOG_LEVEL
          value: debug
```

For Kustomize: `manifests.format: kustomize` and optionally
`manifests.kustomize.path`. An empty `path` uses the definition file's own
directory in both backends.

## Generating a definition

`module generate` infers this file from a chart or Kustomize tree
instead of writing it by hand, then the normal lint and deploy workflow
applies unchanged:

```sh
# Helm: write next to (not inside) the chart
odh-platform-tools module generate examples/helm/chart \
  --output examples/helm/generated.yaml
odh-platform-tools module lint --config examples/helm/generated.yaml

# Kustomize: colocated output is allowed
odh-platform-tools module generate examples/kustomize \
  --output examples/kustomize/generated.yaml
odh-platform-tools module lint --config examples/kustomize/generated.yaml
```

The source may also be remote — a registry image's Git provenance or a
Git repository at an exact commit; see
[CLI reference: module sources](cli.md#module-sources). A definition
generated from a remote source records the canonical commit-qualified
Git locator as its manifest path, so it reloads on any machine with
anonymous access to the repository:

```sh
odh-platform-tools module generate \
  --source 'image://quay.io/org/module-controller:v2.1.0' \
  --init-container setup \
  --output module.yaml
odh-platform-tools module lint --config module.yaml
```

Both invocations produce a definition whose `manifests` path resolves
relative to the generated file, so lint works from any directory. To deploy,
pass the generated file to
[`module deploy`](cli.md#odh-platform-tools-module-deploy) with `--config`.
Supply `--platform-version` at generation or deploy time.

Discovery is strict: the source must render exactly one CRD with a single
served storage version (it supplies the module GVK and, lowercased, the
default name) and exactly one controller Deployment whose main container is
the unique `manager` or the only regular container. Init containers require
an explicit `--init-container` name. Value overrides passed with
`--values-file`/`--values` are persisted in the generated `helm.values`, and
`--related-images-file` saves the image source names and values. See the
[CLI reference](cli.md#odh-platform-tools-module-generate) for flags,
policies, and failure classes.

The generated file is a starting point: edit it freely (extra env, an
`{{VARIABLE}}` image token, a different instance name) and keep it in sync
with the manifests yourself — regeneration never merges into an existing
file.

## Fields

| Field | Notes |
|-------|-------|
| `spec.instance.name` | Defaults to `metadata.name` |
| `spec.instance.type` | Required GVK of the module CR |
| `spec.manifests.format` | `helm` or `kustomize`; the other backend block must be absent |
| `spec.manifests.helm.values` | Literal JSON values; no interpolation |
| `spec.relatedImages` | Names of image sources to inject as environment variables |
| `spec.deploy.namespace` | Default render and deploy namespace. An explicit deploy namespace takes precedence. |
| `spec.deploy.platformVersion` | Platform version to use when deploy omits `--platform-version` |
| `spec.deploy.imageValues` | Image source values keyed by name. An environment variable or deploy-time image file entry can override a saved value. |
| `spec.controller.deployment.name` | Selects the controller Deployment; defaults to `metadata.name` |
| `spec.controller.deployment.container` | Main container; `name` defaults to `manager` |
| `spec.controller.deployment.container.image` | Literal or whole `{{VARIABLE}}` token; must resolve at deploy |
| `spec.controller.deployment.initContainer` | Required name; optional `image` (literal or whole `{{VARIABLE}}`); empty uses the main image |

## Recorded deployment status

`module deploy` records the completed deployment settings in
`status.deployment`, including generation, controller placements, and
effective images. `module validate <name>` reads those settings.
`module undeploy <name>` uses the spec of the live definition, so it also
works for definitions created before deployment records. See the
[CLI reference](cli.md#deployment-record) for the field semantics and
the status-write permission.

## Loading rules

- The file must contain exactly one document.
- Decoding is permissive: unknown fields are dropped; type mismatches on
  mapped fields and duplicate keys fail.
- Placement defaults (`instance.name`, container `name`) are applied by the
  loader after decode.
- A `manifests` path that is a commit-qualified `git://` locator is
  acquired anonymously at that exact commit; every other path resolves
  against the definition file's directory.
- `module lint` validates offline; `module deploy` renders, injects images
  and platform config, installs the controller package, and records the
  resolved deployment settings in the live definition's
  `status.deployment`. `module test --instance` can create an exclusively
  owned fixture, verify deployment fidelity and the strict status contract,
  run opt-in probes, and remove only that fixture. After an instance is created
  separately, `module validate <name>` checks it read-only with automatic
  waiting, and `module undeploy <name>` removes the installation.

## Checks (lint)

- The bundle contains exactly one Deployment, and the configured controller
  Deployment and its selected containers exist.
- The bundle contains exactly one CRD declaring the module's own group/kind.
- Every bundled object's kind is on the module manifest allowlist.
