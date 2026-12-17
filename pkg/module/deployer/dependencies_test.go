/*
Copyright 2026 Luca Burgazzoli

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package deployer

import (
	"os"
	"path/filepath"
	"testing"

	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/runtime/schema"

	toolApi "github.com/lburgazzoli/odh-platform-tools/pkg/module/api/v1alpha1"
)

func TestLoadDependencies(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	path := filepath.Join(t.TempDir(), "dependencies.yaml")
	g.Expect(os.WriteFile(path, []byte(`apiVersion: gateway.networking.k8s.io/v1
kind: GatewayClass
metadata:
  name: dashboard-l3-test
spec:
  controllerName: test.example.io/gateway
---
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata:
  name: data-science-gateway
  namespace: openshift-ingress
spec:
  gatewayClassName: dashboard-l3-test
`), 0o600)).To(Succeed())

	definition := toolApi.PlatformModuleDefinition{}
	definition.Spec.Instance.Type = toolApi.ModuleType{
		Group: "components.example.io", Version: "v1alpha1", Kind: "SampleModule",
	}
	resources, err := loadDependencies(path, definition)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(resources).To(HaveLen(2))
	g.Expect(resources[0].GetKind()).To(Equal("GatewayClass"))
	g.Expect(resources[1].GetNamespace()).To(Equal("openshift-ingress"))
}

func TestLoadDependenciesRejectsModuleObjectsAndStatus(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "status",
			yaml: `apiVersion: v1
kind: ConfigMap
metadata:
  name: dependency
status: {}
`,
		},
		{
			name: "definition",
			yaml: `apiVersion: config.opendatahub.io/v1alpha1
kind: PlatformModuleDefinition
metadata:
  name: other
`,
		},
		{
			name: "instance",
			yaml: `apiVersion: components.example.io/v1alpha1
kind: SampleModule
metadata:
  name: default
`,
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			path := filepath.Join(t.TempDir(), "dependencies.yaml")
			g.Expect(os.WriteFile(path, []byte(test.yaml), 0o600)).To(Succeed())
			definition := toolApi.PlatformModuleDefinition{}
			definition.Spec.Instance.Type = toolApi.ModuleType{
				Group: "components.example.io", Version: "v1alpha1", Kind: "SampleModule",
			}

			_, err := loadDependencies(path, definition)
			g.Expect(err).To(HaveOccurred())
			g.Expect(err).To(MatchError(ContainSubstring("invalid deploy options")))
			g.Expect(err).To(MatchError(ContainSubstring(test.name)))
			g.Expect(err).To(SatisfyAny(
				MatchError(ContainSubstring("status")),
				MatchError(ContainSubstring("PlatformModuleDefinition")),
				MatchError(ContainSubstring("module instance")),
			))
		})
	}
}

func TestDependencyKey(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	g.Expect(dependencyKey(
		schema.GroupVersionKind{Group: "example.io", Version: "v1", Kind: "Example"},
		"default", "one",
	)).To(Equal("example.io/v1, Kind=Example/default/one"))

}
