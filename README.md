# odh-platform-tools

Tools for OpenDataHub platform modules. `module generate` infers a
`PlatformModuleDefinition` from local Helm or Kustomize manifests — or
from a remote module source: a registry image's Git provenance or a Git
repository at an exact commit. `module lint` validates a rendered module
package offline. `module deploy` installs the controller package in one
pass, persists the resolved deployment settings on the live definition,
and can wait for its Deployment rollout. `module test` runs the shared module
compatibility suite with an optional test-owned instance. `module validate`
checks a running module against the platform contract by its definition name,
read-only, using the recorded settings alone. `module undeploy` tears one
installation down by name. `module mock` runs a status-only controller for
testing the module contract.

## Examples

### Generate and lint local packages

Run these commands from the repository root. Generation creates a fresh
definition for each package.

```sh
out=$(mktemp -d)

go run github.com/lburgazzoli/odh-platform-tools/cmd module generate examples/helm/chart \
  --output "$out/helm.yaml"
go run github.com/lburgazzoli/odh-platform-tools/cmd module lint \
  --config "$out/helm.yaml"

go run github.com/lburgazzoli/odh-platform-tools/cmd module generate examples/kustomize \
  --output "$out/kustomize.yaml"
go run github.com/lburgazzoli/odh-platform-tools/cmd module lint \
  --config "$out/kustomize.yaml"
```

Both examples run a mock controller. [Deploy the mock modules in Kind](docs/mock.md)

### Run the CLI from a container image

From the repository root, build the CLI image once, then use it to lint
the bundled Helm module. Podman mounts the sample chart read-only.

```sh
make container-build

podman run \
  --rm \
  -v "$PWD/examples:/work/examples:ro,Z" \
  quay.io/lburgazzoli/odh-platform-tools:dev \
  module lint \
  --config /work/examples/helm/chart/module.yaml
```

For commands that connect to a cluster, see the
[container deployment examples](docs/development.md#container-images).

### Validate Feast from a published image

This example uses the pinned linux/amd64 Feast module operator image from a
successful OpenShift validation. Generation reads the image's Git provenance
and saves the exact chart commit, image values, target namespace, and platform
version in the definition.

```sh
out=$(mktemp -d)
namespace=opendatahub-feast-system
image=quay.io/opendatahub/odh-feast-module-operator@sha256:1a8cf7fa3300d1a052f619b81ccb68c18b9f3a850c7024cd76cab195aadca61e

cat > "$out/related-images.yaml" <<'YAML'
relatedImages:
  - name: RELATED_IMAGE_ODH_FEAST_OPERATOR_IMAGE
    value: quay.io/opendatahub/feast-operator@sha256:0d821aeaadcd326c1320fa4f81ab8a4b05706dac9bac9c6f03dd4098fe22f4a6
  - name: RELATED_IMAGE_ODH_FEATURE_SERVER_IMAGE
    value: quay.io/opendatahub/feature-server@sha256:98672911c37cad76859d38c5ec3c8c26f62147bccaea33f2b4dfb7c50b2f0d40
YAML

go run github.com/lburgazzoli/odh-platform-tools/cmd module generate \
  --source "image://${image}#config/chart" \
  --name data \
  --instance-name default-feastoperator \
  --init-container copy-manifests \
  --deploy-namespace "$namespace" \
  --platform-version 3.5.0 \
  --values "namespace=$namespace" \
  --related-images-file "fs:$out/related-images.yaml" \
  --output "$out/feast.yaml"
go run github.com/lburgazzoli/odh-platform-tools/cmd module lint \
  --config "$out/feast.yaml"
```

The current cluster context should point to an amd64 test cluster with the
ServiceMonitor API. Create the Feast namespace once, then deploy the controller
from the saved definition and apply the instance from the same source commit.

```sh
kubectl create namespace "$namespace"

go run github.com/lburgazzoli/odh-platform-tools/cmd module deploy \
  --config "$out/feast.yaml" \
  --wait \
  --wait-timeout 3m

kubectl apply \
  -f https://raw.githubusercontent.com/opendatahub-io/feast-module-operator/6d0f658ace9970a1544da5a87de80bec62f6a7bc/config/samples/components_v1alpha1_feastoperator.yaml

go run github.com/lburgazzoli/odh-platform-tools/cmd module validate data \
  --timeout 3m \
  --output json
```

### Run the module TCK

After deploying a controller package, pass a clean single-object module CR
fixture to `module test`. The TCK refuses a pre-existing singleton, creates the
fixture with a unique run identity, checks deployment fidelity and the module
status contract, and deletes only the UID it created.

```sh
go run github.com/lburgazzoli/odh-platform-tools/cmd module test \
  --config "$out/module.yaml" \
  --instance instance.yaml \
  --namespace "$namespace" \
  --expected-platform-version 3.5.0 \
  --expected-platform-type OpenDataHub \
  --related-images-file "$out/related-images.yaml" \
  --timeout 5m \
  --diagnostics-dir "$out/diagnostics" \
  --junit-output "$out/module-tck.xml"
```

Do not apply the fixture before this command. The definition's instance GVK and
name, the fixture identity, the rendered controller namespace, and the test
namespace must agree. Use `module validate <definition-name>` instead for an
already-running instance.

### Preview and uninstall Feast

```sh
go run github.com/lburgazzoli/odh-platform-tools/cmd module undeploy data \
  --dry-run
go run github.com/lburgazzoli/odh-platform-tools/cmd module undeploy data
```

The uninstall removes the instance, the backing FeastOperator CRD, and the
definition with its owned resources. Add `--preserve-crds` to keep the backing
API.

## Build

```sh
make build      # build all packages
make verify     # fmt-check, vet, lint, unit tests
```

## Documentation

- [Module definitions](docs/modules.md) — authoring a
  `PlatformModuleDefinition`
- [CLI reference](docs/cli.md) — commands, flags, reports, exit codes
- [Architecture](docs/architecture.md) — packages and pipelines
- [Development](docs/development.md) — layout, conventions, commands
- [Testing](docs/testing.md) — suites, style, e2e engines
