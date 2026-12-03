---
name: odh-platform-tools
description: Run a Helm chart or Kustomize tree as an OpenDataHub platform module with the odh-platform-tools CLI — generate a PlatformModuleDefinition, lint the controller package offline, deploy it to a cluster, run the generic module TCK with an owned instance fixture, validate a running module read-only, run the status-only mock controller, and adapt the GitHub Actions module CI workflow with disposable Kind clusters. Use when onboarding, authoring, or troubleshooting a platform module, or wiring module generate, lint, deploy, or validate checks into CI. Not for developing the odh-platform-tools repository itself, writing module operators, or general Kubernetes, Helm, Kustomize, and GitHub Actions questions unrelated to the platform module contract.
---

# OpenDataHub platform module onboarding

## Mental model

A module is described by one `PlatformModuleDefinition` — a YAML file plus a
manifest source (Helm chart or Kustomize tree): a local directory, a Git
repository at an exact commit, or a registry image whose build labels record
its Git provenance. The seven `module` commands are separate steps, not one
orchestrated pipeline:

- `generate` infers a definition from the source — local or remote — without
  contacting a cluster. The output file is created once and never
  overwritten — every run needs a fresh path.
- `lint` renders the definition's source and checks the package. No cluster
  access; remote sources open Git or registry connections only.
- `deploy` installs the controller package (CRD, definition, resources) on a
  cluster. It never creates the module instance. Source mode prepares —
  acquires, infers, renders — before contacting the cluster.
- `test --instance` creates an exclusively owned module fixture, verifies
  deployment fidelity and the strict platform contract, runs opt-in probes,
  and removes only that fixture.
- `validate` checks an already-running module against the platform contract,
  read-only, with automatic waiting.
- `undeploy` removes one installed module by its live definition name.
- `mock` runs a status-only test controller for a compatible module resource.
  It is a test stand-in, never the real module.

## Start here

Read the shared onboarding guide first — it defines the pinned invocation,
the preflight interview, the ordered path for Helm and Kustomize sources,
cluster targeting, and the CI workflow layout that every recipe assumes:

- [Module onboarding](resources/cmd/module.md)

## Recipes

- [Generate a definition from a local source](resources/cmd/module/generate.md)
- [Lint a definition offline](resources/cmd/module/lint.md)
- [Deploy a controller package](resources/cmd/module/deploy.md)
- [Run the generic module TCK](resources/cmd/module/test.md)
- [Validate a running module](resources/cmd/module/validate.md)
- [Run the mock module controller](resources/cmd/module/mock.md)

## Workflow template

- [module-tck.yaml](resources/templates/module-tck.yaml) — the one
  GitHub Actions template to adapt: manual dispatch drives the full
  sequence on a disposable Kind cluster; running the offline gate on PRs
  is an adapter decision documented in the template. See
  [Module onboarding](resources/cmd/module.md) for the adaptation walkthrough.

## Hard rules

- Pin the tools: `ODH_TOOLS_REF` must be an explicitly chosen release tag or
  commit accepted by Go — `main` only while the tools iterate without
  releases, never an invented version.
- Generate fresh in every run, including CI. Never treat a committed
  definition as the CI input.
- Never create a cluster, deploy, or use credentials without explicit user
  approval. `deploy`, `test`, and `mock` can write to a cluster; `validate` is
  read-only.
- Passing lint is not a trust decision: review source, images, and
  prerequisite manifests before any credential-bearing live run.
