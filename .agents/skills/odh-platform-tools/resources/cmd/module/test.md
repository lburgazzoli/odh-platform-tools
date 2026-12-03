# Run the generic module TCK

Run this after `module deploy --wait` on a reviewed package and an explicitly
selected dedicated cluster. `test --instance` refuses a pre-existing module
instance, creates the single fixture with a unique run identity, and removes
only the UID it created.

```sh
odh module test \
  --config "$OUT/module.yaml" \
  --instance <instance.yaml> \
  --related-images-file <related-images.yaml> \
  --namespace <applications-namespace> \
  --expected-platform-version <semver> \
  --expected-platform-type OpenDataHub \
  --timeout 5m \
  --junit-output <artifacts/module-tck.xml>
```

The required cases are `deployment-fidelity` followed by `baseline`. Fidelity
checks the persisted definition and UID-backed ownership, platform environment
injection, exact opaque related values, and optional expected platform version.
Baseline reuses every strict `module validate` check.

Active probes are opt-in:

```sh
  --probe controller-restart \
  --probe platform-version \
  --probe-platform-version <different-supported-semver> \
  --probe instance-recreate
```

The platform-version probe only updates and restores the platform ConfigMap.
It never restarts or otherwise triggers the module; a module that does not watch
and consume the change fails. Instance recreation requires `--instance`.
Controller restart deletes one selected controller Pod. Use active probes only
on a dedicated cluster.

Without `--instance`, the command observes the instance selected by the
definition. Probes in that mode require `--allow-existing-instance-probes`, and
instance recreation remains unavailable.

Use `--diagnostics-dir` for best-effort focused failure artifacts and
`--output json` for the machine-readable report. Diagnostics never read
Secrets. Exit 0 means every case passed; exit 1 means findings, runtime,
timeout, cancellation, ownership, or report failures; exit 2 means invalid
options, definition, or fixture input.
