# CLI reference

Binary: `odh-platform-tools`. Command group: `module`.

## Global flags

`--debug` is a root flag inherited by every module command. On failure
it prints the wrapped error chain — every cause, including the raw
causes classified failure summaries withhold — to stderr, one indented
line per cause, descending into each branch of joined errors. The
default output and the exit codes are unchanged.

```
module deploy x.yaml: runtime: applying the module resources failed
module debug: applying the module resources failed
module debug:   cause: failed to lookup object /opendatahub-feast-allow-egress: ...
module debug:     cause: an empty namespace may not be set when a resource name is provided
```

The standard kubeconfig/context/auth flags are also inherited
from the root command with kubectl semantics. `--namespace` is a
placement input only `module deploy` and `module mock` accept: it is
registered on those commands alone, so `module validate` and
`module undeploy` neither expose nor accept it, in any position.

## Module sources

Use `module generate --source` to infer a definition from a module source.
Sources have three forms:

| Kind | Locator form | Acquired from |
|------|--------------|---------------|
| Filesystem | a bare local path, `fs:///absolute/path`, `fs:/absolute/path`, `fs:./relative/path`, `fs:../relative/path` | the caller's disk |
| Git | `'git://host/owner/repo.git?ref=<commit>#entry/path'` | an HTTPS Git repository, at one exact commit |
| Image | `'image://registry/repository:tag#entry/path'` | a container image's recorded Git provenance |

Rules that hold for every source kind:

- **Classification is explicit.** Only an explicit `scheme://` form —
  or the `fs:/`, `fs:./`, and `fs:../` spellings — is a URI. Every
  other spelling is a literal operating-system path: it is never
  URL-parsed or unescaped, so a local name containing `%`, `#`, `?`,
  or colons survives verbatim. A local name that *looks* like a URI is
  selected with a `./` prefix: `./image:weird-name` is a local path.
- **The Git `?ref=` query is mandatory** and must be a full 40-hex
  SHA. Exactly that commit is fetched and verified — never a branch
  head, tag, or nearest ref as a fallback. Servers that do not
  advertise exact-commit fetches fail with an acquisition error;
  fetching a branch or tag instead is not supported. Only anonymous
  HTTPS is supported: a repository that requires authentication fails
  acquisition.
- **The `#` fragment selects an entry inside a remote tree**: a
  repository-relative path to a directory or a file. An absent
  fragment selects the repository root. `fs` locators take no
  fragment — the path itself is the entry.
- Git acquisition uses in-memory object storage. Kustomize uses its
  native loader for nested references, which can fetch dependencies
  outside the pinned tree. Render trusted module sources.
- Git and registry acquisition require network access.

### Image sources and Konflux labels

An image source does not read manifests from the image. It reads the
`git.url` and `git.commit` labels Konflux builds record in the image
configuration, then acquires that Git repository at that commit — and
uses the *supplied* image reference, exactly as spelled, as the
controller image.

- Both labels are mandatory; no other label stands in for a missing
  one. Missing labels are a source-metadata usage failure; malformed
  values and unreachable repositories are acquisition or input
  failures.
- Single-manifest images supply their own labels. Indexes — including
  nested indexes — are traversed and every runnable variant must
  declare the same `git.url`/`git.commit` pair; build dates and
  architecture labels are never compared. Recognized non-runnable
  artifact and attestation descriptors are ignored without fetching
  their payloads.
- The image reference is preserved unchanged: a tag stays a tag, a
  digest stays a digest, an index stays an index. Nothing is rewritten
  or pinned.
- Image metadata reads use the container library's ordinary
  credential discovery (for example the local Docker configuration)
  and ordinary TLS verification. Credentials are never echoed in
  diagnostics.
- Labels are read as recorded. No signature verification is performed
  and the labels are not evidence of source authenticity; they say
  where the build *claims* the source was. Reading an image grants no
  ability to build or push one, and none of these commands implies
  any cluster permission.

### Auxiliary inputs and base rules

`--values-file` and `--related-images-file` name auxiliary inputs.
Where a bare path resolves depends on the selected source:

- **Remote source** (`git://` or `image://`): a bare path is
  repository-relative, resolved inside the acquired tree. In
  `'git://host/owner/repo.git?ref=<sha>#charts/module'`, a
  `--values-file values-prod.yaml` resolves to
  `charts/module/values-prod.yaml` inside that commit's tree.
- **Local source** (bare path or `fs:` URI): a bare path stays
  relative to the invocation's working directory — unchanged from the
  historical local behavior.
- **Any source**: an explicit self-contained locator — an `fs:`,
  `git://`, or `image://` URI — is acquired on its own, regardless of
  the selected source.

### Generated documents are portable

When `generate` infers a definition from a
remote source, the saved document's manifest path is the canonical
commit-qualified Git locator (`git://host/owner/repo.git?ref=<sha>
#entry`), never a machine-local scratch path — no scratch definition
is written anywhere. Reloading that document with `--config` on any
machine re-acquires the same tree at the same commit, as long as the
repository is reachable anonymously. A definition generated from a
local source keeps its local relative path anchoring.

If you previously passed `--source` to lint or deploy, run
`generate --source <locator> --output module.yaml` first. Pass the
definition's `metadata.name` to validate and undeploy.

## odh-platform-tools module lint

Renders and validates the controller package described by a local module
definition. The definition can point to local manifests or a pinned Git tree.

```
odh-platform-tools module lint [--config <definition.yaml> | --config-dir <directory>] [--nudge-file <release-nudge.yaml>] [--related-images-file <related-images.yaml>] [--timeout 5m] [--output text|json]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--config` | — | Local module definition file; use `--config-dir` to discover `module.yaml` |
| `--config-dir` | — | Directory for conventional `module.yaml`, `instance.yaml`, and `related-images.yaml` files; a root `release-nudge.yaml` is discovered when present |
| `--nudge-file` | — | Automatically maintained nudge YAML; pass a repository-root path explicitly when needed |
| `--related-images-file` | — | Human-maintained related-image names |

When both image files are supplied, lint verifies that every name in the
human-maintained `related-images.yaml` has a nonempty entry in the
automatically maintained nudge map. Extra nudge entries are allowed. If only
one file is supplied, lint logs that related-image checking was skipped and
continues with manifest linting. Missing expected names fail lint before
rendering.

The report includes status (`pass`, `findings`, or `failed`), diagnostics,
and a classified failure when execution fails. Error-severity findings exit 1.

## odh-platform-tools module deploy

Loads a local definition, resolves image sources, renders its manifests in the
target namespace, and applies the controller package. When an instance file is
provided explicitly or discovered in `--config-dir`, it also applies that module
instance after the controller package. Without an instance file, deployment
retains controller-only behavior.

```
odh-platform-tools module deploy \
  [--config <definition.yaml> | --module <definition.yaml> | --config-dir <directory>] \
  [--instance <instance.yaml>] \
  [--nudge-file <release-nudge.yaml> \
   --related-images-file <related-images.yaml>] \
  [--dependencies-file <dependencies.yaml>] \
  [--wait]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--config` | — | Local module definition file; use `--config-dir` to discover `module.yaml` |
| `--module` | — | Alias for `--config` |
| `--instance` | — | Local module instance file; with `--config-dir`, defaults to `instance.yaml` when present |
| `--config-dir` | — | Directory for conventional `module.yaml`, `instance.yaml`, and `related-images.yaml` files; a root `release-nudge.yaml` is discovered when present |
| `--platform-version` | `spec.deploy.platformVersion` | Platform version override. Required when absent from the definition. |
| `--nudge-file` | — | Raw nudge YAML; resolves each name from `--related-images-file` before injection |
| `--related-images-file` | — | YAML file of related-image names or values; with `--nudge-file`, omitted names come from the definition |
| `--dependencies-file` | `dependencies.yaml` from `--config-dir` | Multi-document Kubernetes YAML of prerequisite resources applied before the module package |
| `--monitoring-namespace` | — | Injected as `MONITORING_NAMESPACE` |
| `--platform-type` | `OpenDataHub` | Injected as `ODH_MODULE_OPERATOR_PLATFORM_TYPE` |
| `--field-manager` | `platform.opendatahub.io` | SSA field manager (≤63 chars, label value) |
| `--timeout` | `5m` | Overall invocation budget, connection included |
| `--wait` | `false` | Wait for the controller Deployment rollout after apply |
| `--wait-timeout` | `30s` | Shared rollout wait budget; capped by remaining `--timeout` |
| `--output` | `text` | Report format: `text` or `json` |

The deploy namespace comes from `--namespace`, then `spec.deploy.namespace`,
then the selected kubeconfig context, which falls back to `default`.

Dependencies are applied in a dedicated prerequisite stage before the module
workload resources. When `--wait` is enabled, Deployment resources declared by
the dependency file are included in the rollout wait. They must be concrete
Kubernetes objects with a name, without status, and may not contain a
`PlatformModuleDefinition` or the module instance. Ordinary dependency
resources receive the module definition ownership relationship; framework
retention rules still apply to cluster-scoped CRDs and Namespaces, which may
need explicit disposable-cluster cleanup. Treat the file as module-owned test
fixture input, not as a reference to pre-existing shared resources.

When the definition supplies a platform version, `--config` or `--module` alone
is sufficient for controller-only deployment. If `--instance` is supplied, or
`--config-dir` discovers `instance.yaml`, deploy also applies the module CR after
the controller package. Explicit file flags take precedence over conventional
files discovered from `--config-dir`.

Report: status (`applied` | `failed`), confirmed owner identity, attempted
and completed stages, `applyCompleted`, wait state, and classified
`failure`. A missing owner means unconfirmed, not that no write occurred.

With `--wait`, one failed observation is a problem, not a verdict: the
poll keeps observing under the `--wait-timeout` budget, and a wait that
fails reports the budget outcome plus the most recent observation
problem (classified summary only; `--debug` shows the raw cause). A
problem a later clean observation superseded is not reported.

### Deployment record

Deploy clears the previous `status.deployment` before applying the
payload. After payload success it records the resolved namespace,
platform version, controller placements, and effective images, with
a fresh attempt ID and the definition's observed generation. It writes
the `Applied` record before optional rollout waiting.

Name-based validation requires a current-generation `Applied` record.
Redeploy after a failed apply or when the record is missing or stale.
Writing the record requires `update` on the definition's status
subresource. Serialize deploy and undeploy on each development cluster.

### Related-images file

`--related-images-file` accepts YAML regardless of the file name extension.
This is a breaking change for existing dotenv files. Convert assignments to
entries under `relatedImages`.

When `--nudge-file` is supplied, it is a raw mapping from image variable names
to pullspecs. If `--related-images-file` is also supplied, deploy validates and
resolves those names. If it is omitted, deploy uses `spec.relatedImages` from
the definition as the expected name set. In both cases, the nudge value is
used when injecting the Deployment environment. Environment variables still
take precedence. Extra nudge entries are allowed because one nudge file may
serve multiple modules. No pre-generated values file is required for deploy.

```yaml
relatedImages:
- name: RELATED_IMAGE_EXAMPLE_CONTROLLER
  value: quay.io/example/example-controller:v1.0.0
```

Entry names are case-sensitive. For each name, deploy checks the process
environment, the override file, then `spec.deploy.imageValues`. An
explicitly empty environment variable or override entry masks lower-priority
values.

The loader uses Viper's default decoding and keeps text such as `${VARIABLE}`
literal. File linting and image-reference validation are outside this format
migration.

## odh-platform-tools module generate

Renders the Helm chart or Kustomize tree at `SOURCE_DIR` — or at the
module source named by `--source` — and infers a minimal
`PlatformModuleDefinition` from the rendered objects, then validates it
with the same checks as `module lint` before writing anything.
Exactly one source form is accepted: the positional directory or
`--source`, never both. No cluster access; remote sources open Git or
registry connections but never contact a cluster, and the inherited
kubeconfig/context flags are accepted and ignored.

```
odh-platform-tools module generate <SOURCE_DIR> [--output <path|stdout>] ...
odh-platform-tools module generate --source <locator> [inference flags] [--output <path|stdout>] ...
```

| Flag | Default | Description |
|------|---------|-------------|
| `--source` | — | Module source: a local path or a git, image, or fs URI (mutually exclusive with the positional directory) |
| `--name` | — | Module name; defaults to the lowercase CRD kind |
| `--instance-name` | — | Module instance name; defaults to the module name |
| `--init-container` | — | Controller init container name; required when the rendered Deployment has init containers |
| `--values` | — | Ordered Helm set expression, each preserved verbatim including commas; repeatable (Helm sources only) |
| `--values-file` | — | Helm values file; a single nonempty occurrence (Helm sources only) |
| `--related-images-file` | — | YAML file of related image names and values to save in the definition |
| `--deploy-namespace` | — | Namespace for generation renders and subsequent deployment |
| `--platform-version` | — | Platform version to save for subsequent deployment |
| `--output` | `stdout` | `stdout` or a file path created once with 0600 permissions |
| `--timeout` | `5m` | Overall invocation budget, including acquisition, inference, and publication |

The positional form is the historical local one: `SOURCE_DIR` is a
literal local path, never URL-parsed. A URI-shaped local directory is
passed through `--source` with a `./`-prefixed spelling or quoted
carefully; see [Module sources](#module-sources).

`--values-file` may be given once and must be nonempty; `--name`,
`--instance-name`, `--init-container`, and `--output` reject explicit empty
values. Repeating `--values` is intended and applied in order.

### Discovery

Discovery is strict; ambiguous sources fail (exit 2) instead of guessing:

- The source must render exactly one `CustomResourceDefinition`, and that
  CRD must declare exactly one served storage version — it supplies the
  module GVK. Missing, multiple, or dual-storage CRDs fail.
- The module name is the lowercase CRD kind. `--name` overrides it and is
  also the fallback when inference cannot run; an explicit name must be a
  valid DNS label acceptable as a Helm release name.
- The instance name recorded in `spec.instance.name` defaults to the module
  name. `--instance-name` overrides it — for CRDs that mandate a specific
  singleton name — and must be a valid DNS subdomain; it is omitted from the
  generated file when it equals the module name.
- The source must render exactly one Deployment. Its main container is the
  unique container named `manager`, or the only regular container; two
  regular containers without a `manager` fail.
- Whenever the Deployment has init containers, `--init-container` must name
  one of them exactly.

Helm sources are rendered twice: a bootstrap pass under a neutral release
name discovers the CRD and Deployment, then the final pass renders under the
inferred name and GVK and the result is rechecked, so charts that bind
Deployment names or images to `.Release.Name` infer correctly. Bootstrap
failures mention `--name`; charts whose discovery depends on the release
name in other ways may still need an explicit `--name`. Not every chart can
be inferred without one.

Main and init container images are copied into the definition unchanged;
they are never rewritten to `{{VARIABLE}}` related-image tokens.

### Values

`--values-file` loads first, then each `--values` flag in order; later
entries override earlier ones. Expressions use Helm `set` syntax — including
commas and escapes, which reach the parser verbatim. Values are JSON
compatible literals and persist in `spec.manifests.helm.values` of the
generated file: booleans, numbers, nested mappings, lists, and explicit
nulls keep their shapes. Integers are stored exactly as authored; reloading
a definition still follows the existing loader behavior where out-of-int64
numbers degrade to float64.

A values file that is not a mapping, or a flag that conflicts with a file
entry's type, fails with exit 2; the file's contents never appear in the
diagnostic. Values options are rejected for Kustomize sources (exit 2).

```sh
odh-platform-tools module generate chart \
  --values-file values-prod.yaml \
  --values replicas=3 \
  --values 'gateway.host=example.com'
```

The file loads first, then each `--values` flag in order: `replicas=3`
overrides the file's `replicas`, and later flags override earlier ones.
Whatever wins is stored in plaintext in the generated file.

### Related images

`--related-images-file` reads the same YAML format as `module deploy`.
Generation writes the sorted, deduplicated names to `spec.relatedImages`
and their literal values to `spec.deploy.imageValues`. For duplicate names,
the last value wins. Deploy can use these values without the source file.

### Source workflows

The same inference runs against remote sources. Quote URI strings in the
shell — `#` and `?` are shell- and URL-significant bytes:

```sh
# Image-first: read the registry image's Git provenance labels,
# acquire that exact commit, and bind the supplied reference —
# tag or digest — to the controller.
odh-platform-tools module generate \
  --source 'image://quay.io/org/module-controller:v2.1.0' \
  --init-container setup \
  --output module.yaml

# Direct Git source at an exact commit, chart nested in the tree.
odh-platform-tools module generate \
  --source 'git://github.com/org/module.git?ref=816d5ccbd2a1f9d2f2a3b1c04e1a4ff3e0a9c72d#charts/module' \
  --output module.yaml

# The saved document's manifest path is the canonical commit-qualified
# Git locator, so it lints and deploys from any directory and machine:
odh-platform-tools module lint --config module.yaml
odh-platform-tools module deploy --config module.yaml \
  --platform-version 2.19.0
```

A definition generated from a remote source keeps no machine-local
state: reloading it re-acquires the same commit from the same
repository, anonymously, wherever the document travels.

### Output

`--output stdout` (the default) writes the document to stdout and nothing
else; file successes write no stdout. Relative manifest paths in the
document are resolved against the definition file's directory, so save
stdout in the working directory of the invocation — or adjust `path`
afterwards — before linting or deploying. Remote sources are the
exception: their saved manifest path is the canonical commit-qualified
Git locator, portable across directories and machines.

A file path must have an existing parent directory; the file is created once
with mode 0600 (subject to umask) and never overwritten. An existing file —
or a path whose symlink target exists — fails with exit 1, leaving the
original bytes untouched.

For Helm sources, a destination inside the chart must be excluded by the
chart's existing `.helmignore`; this protects charts whose templates consume
chart files (for example through `.Files`), which would otherwise render
their own definition. The command never edits ignore files. Shell
redirection (`> chart/gen.yaml`) bypasses this guard and is discouraged.
Kustomize sources have no ignore policy and allow colocated output.

The generated file is an editable starting point. It is not synchronized
with the manifests or image files afterwards; there is no merge, force, or
sync mode.

Generation failures print one classified diagnostic to stderr.
Native renderer failures are reported by stage and source path only —
their raw text is withheld because it may quote chart or values
content. Native libraries may load external bases or schemas
referenced by local sources and print their own warnings, potentially
including supplied values; no network or diagnostic sandbox is
promised.

## odh-platform-tools module mock

Runs the mock controller in the foreground until the command is cancelled.
It uses the inherited Kubernetes connection flags and watches a
discoverable, cluster-scoped custom resource. Its CRD supplies the
singleton constraint and a compatible platform status schema.

```
odh-platform-tools module mock \
  --api-version <group/version> --kind <Kind> --platform-configmap <name>
```

| Flag | Description |
|------|-------------|
| `--api-version` | Custom resource group and version (required) |
| `--kind` | Custom resource kind (required) |
| `--platform-configmap` | Name of the ConfigMap providing `data.platformVersion` (required) |
| `--namespace` | Optional inherited override for the ConfigMap namespace |

The ConfigMap namespace defaults to the Pod namespace in-cluster.
The example Deployments pass it as `POD_NAMESPACE` using the Downward
API. The in-cluster ServiceAccount namespace file is the fallback.
Outside the cluster, the inherited kubeconfig/context settings supply
the namespace, with `default` as the fallback.

Run one replica. Process health and readiness probes listen on port
8081. Status controls and the example startup procedure are documented
in the [mock walkthrough](mock.md).

## odh-platform-tools module validate

Validates the named live definition against its recorded deployment
settings. Polling runs within one overall timeout. Redeploy installations
that lack a current `Applied` record.

```
odh-platform-tools module validate <NAME> [--timeout 30s] [--output text|json]
```

### Required access

Validation needs API discovery for the module group and version, plus
`get` on the live PlatformModuleDefinition and module instance. It reads
the controller Deployments and platform ConfigMap in the namespaces
listed in the deployment record.

### Checks

Each observation cycle includes four module checks, four controller
checks per placement, and two platform checks. A check reports `pass`,
`fail` for an observed defect, `skipped` for an unavailable input, or
`error` for a failed read. Every expectation comes
from the live definition's deployment record: the recorded controller
placements decide which Deployments are checked, and the recorded
images and related-image values are the expected ones.

| ID | Requires |
|----|----------|
| `MODULE_API` | The module group/version is discoverable, serves the module kind cluster-scoped, and advertises a `/status` subresource |
| `MODULE_EXISTS` | The module custom resource exists and is not terminating |
| `MODULE_CONTRACT` | The observed status is structurally valid: phase, observedGeneration, conditions, and releases have the contract's types and shapes |
| `MODULE_READY` | Current `status.observedGeneration`, `Ready=True`, `ProvisioningSucceeded=True`, and `status.phase == Ready` |
| `DEPLOYMENT` | Every recorded controller Deployment exists, is not terminating or scaled to zero, has a current generation, all replicas updated/ready/available, none unavailable, and no `ProgressDeadlineExceeded` |
| `CONTROLLER_IMAGE` | Each recorded controller container runs the recorded image: a literal reference must match exactly; a `{{SOURCE}}` token must have been resolved at deploy time to a nonempty image that is not the raw token |
| `INIT_CONTAINER` | The selected init container runs the recorded image. Passes as not applicable if the record selects no init container. |
| `RELATED_IMAGES` | The controller environment matches every recorded related-image value. A missing or empty expected value fails. Passes as not applicable if the record declares no related images. |
| `PLATFORM_CONFIG` | The `odh-<definition-name>-config` ConfigMap exists with a valid semantic version at `data.platformVersion` |
| `PLATFORM_CONSUMED` | The module reports a `platform` release whose normalized version equals the ConfigMap's normalized `data.platformVersion` |

A matching platform release is read-only consistency evidence. It does
not prove that the module read this particular ConfigMap, watches its
updates, or consumes every key.

### Waiting and the deadline

The first observation cycle runs immediately; success requires every
check to pass in the same cycle. Each cycle re-reads the live
definition: one replaced or re-recorded mid-validation is refused as a
changed installation rather than followed. Ordinary findings — a missing API,
custom resource, Deployment, or ConfigMap, malformed or stale status,
an unready or scaled-zero Deployment, a mismatched version — are retried
each cycle until the budget expires, and the report always contains the
latest cycle, not a finding history.

The overall `--timeout` bounds every context-aware cluster operation:
connection, discovery, reads, and polling. Local setup — kubeconfig
loading, file reads, and exec-based credential plugins — is not
hard-interruptible and may block past the deadline; this standard
Kubernetes CLI limitation is documented, not worked around. The
inherited `--request-timeout` bounds each single server request
independently and never extends the invocation budget.

A missing group (discovery 404) or a missing object (GET NotFound) is a
finding and keeps waiting. Any other read error — forbidden, connection
failure, or a per-request timeout firing while the invocation budget is
still live — is a runtime execution failure: the invocation returns
promptly with the partial result instead of waiting out the budget.

### Report and exit codes

The JSON report has `definition`, `namespace` (the recorded target
namespace), overall `status` (`pass` | `failed`), `checks` (always an
array), `installation` (the record metadata it validated against:
definition name, UID, attemptID, recorded generation, and phase), and
on an execution failure a classified `failure {category, message}`.
Check entries carry `id`, `status`, object identity fields (`group`,
`version`, `kind`, `namespace`, `name`), and where applicable `field`
and `message`; empty identity fields are omitted. The text report
prints every check, including passes, skips, and the checks retained
by an execution failure, followed by the failure line. Execution
failures also print one summary line to stderr; observed findings
stay in the report.

Exit 0 only when every check passes. Exit 1 for findings, a missing, stale, or incomplete deployment record (redeploy guidance), installation,
runtime, timeout, or cancellation failures (categories
`runtime`, `timeout`, `cancelled`, `installation`, `record`; timeout and cancellation identities take precedence). Exit
2 for usage, invalid options, or definition input errors (categories
`invalid-options`, `definition`). An expired
invocation still prints its latest checks with the timeout failure.
If writing the report itself fails, the invocation exits 1 preserving
the action's cause.

## odh-platform-tools module undeploy

Tears down one installation by its live definition name on a development
cluster. Run one deploy or undeploy at a time on the cluster.

```
odh-platform-tools module undeploy <NAME> [--preserve-crds] [--dry-run] [--timeout 5m] [--output text|json]
```

Teardown resolves the exact cluster-scoped backing CRD, deletes the
selected module instance and waits, then deletes the CRD and waits.
Deleting the CRD removes any other instances of that API. Use
`--preserve-crds` to keep the API. Last, the tool foreground-deletes
the definition and waits for Kubernetes to finish garbage-collecting
its blocking dependents.

UID preconditions protect each target from deletion after replacement.
A missing definition is a successful no-op. Retry by name after a timeout
or incomplete teardown. `--dry-run` reads targets and reports the
planned stages. The shared PlatformModuleDefinition API stays installed.

The command needs get and delete access for the definition and the module
instance, list access for CRDs, and get and delete access for the backing
CRD when removing it. Reports show the direct actions and stage progress,
including partial progress on failure.

## odh-platform-tools module test

Runs the shared framework module compatibility test kit after `module deploy`.
The tools command loads and defaults the `PlatformModuleDefinition`, resolves
its deploy-time image sources, translates it to the neutral shared module
specification, and delegates fidelity, contract checks, probes, diagnostics,
and UID-safe cleanup to the shared runner. With `--instance`, it refuses a
pre-existing module instance, creates the single fixture with a unique run
identity, and deletes only the UID it created under an independent cleanup
timeout.

```sh
odh-platform-tools module test \
  [--config <definition.yaml> | --config-dir <directory>] \
  --instance <instance.yaml> \
  --related-images-file <related-images.yaml> \
  --nudge-file <release-nudge.yaml> \
  --operand-part-of <module-label-value> \
  [--operand-namespace <namespace>] \
  --expected-platform-version <semver> \
  --expected-platform-type OpenDataHub \
  --namespace <applications-namespace> \
  --timeout 5m
```

| Flag | Default | Description |
|------|---------|-------------|
| `--config` | — | Module definition file; use `--config-dir` to discover `module.yaml` |
| `--config-dir` | — | Directory for conventional `module.yaml`, `instance.yaml`, and `related-images.yaml` files |
| `--instance` | existing-instance mode | Exactly one cluster-scoped fixture matching the definition GVK and name; enables test-owned mode |
| `--related-images-file` | saved definition and environment | Optional current related-image overrides used for exact deployment-fidelity checks |
| `--nudge-file` | none | Raw release-nudge YAML used to resolve declared related-image values; enables digest-based operand checks |
| `--operand-part-of` | none | Enables operand image checks for non-controller Deployments labeled `platform.opendatahub.io/part-of=<value>` |
| `--operand-namespace` | all namespaces | Restricts operand Deployment discovery to one namespace; empty scans all namespaces |
| `--expected-platform-version` | current ConfigMap value | Expected normalized `data.platformVersion`; when omitted, the current platform ConfigMap value supplies the shared runner expectation |
| `--expected-platform-type` | unchecked | Expected `ODH_MODULE_OPERATOR_PLATFORM_TYPE` |
| `--expected-monitoring-namespace` | unchecked | Expected `MONITORING_NAMESPACE` |
| `--probe` | none | Repeatable: `controller-restart`, `platform-version`, `instance-recreate` |
| `--probe-platform-version` | — | Alternate semantic version required by the platform-version probe |
| `--allow-existing-instance-probes` | `false` | Explicitly permits safe probes against an existing instance; instance recreation still requires `--instance` |
| `--diagnostics-dir` | none | Best-effort focused failure artifacts; Secrets are never read |
| `--junit-output` | none | Optional JUnit XML report path |
| `--output` | `text` | `text` or `json` |
| `--timeout` | `5m` | Overall test and probe budget |

The `deployment-fidelity` case requires a fully rolled-out controller
Deployment and the platform ConfigMap, their controller owner references
matching the `PlatformModuleDefinition` identity, the applications namespace
injection, optional monitoring/platform expectations, exact
controller/init/nonempty related-image values, and the normalized platform
version. When `--operand-part-of` is set, the same case also lists non-controller Deployments with the matching `platform.opendatahub.io/part-of` label and requires every workload container image to use a sha256 digest present in the resolved `--nudge-file` values. The `baseline` case then checks the neutral shared platform contract.

The platform-version probe changes only the platform ConfigMap and waits for
the module's reported platform release to follow it, then restores the original
value and waits again. It never restarts or otherwise triggers the module; a
controller that does not watch and consume the change fails the probe.
Controller restart deletes one selected controller Pod. Instance recreation is
available only for a test-owned fixture. All probes are opt-in.

## Exit codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 1 | Runtime, connection, apply, wait, timeout, cancellation, or source-acquisition failures; lint error-severity findings; generation render, validation, reserved-resource, or output failures; validate findings, record or installation failures, or report failures; undeploy blockers, delete failures, or wait timeouts |
| 2 | Usage, invalid options, definition, image-file, missing source metadata, or invalid source-input errors |

Cancellation (SIGINT/SIGTERM) is classified as exit 1.
