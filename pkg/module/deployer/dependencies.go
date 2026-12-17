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
	"fmt"
	"os"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/lburgazzoli/odh-platform-tools/pkg/k8s"
	toolApi "github.com/lburgazzoli/odh-platform-tools/pkg/module/api/v1alpha1"
	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
)

func loadDependencies(path string, definition toolApi.PlatformModuleDefinition) ([]unstructured.Unstructured, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, moduleerrors.New(
			moduleerrors.ErrInvalidDeployOptions,
			fmt.Sprintf("invalid deploy options: read dependencies file %s", path),
			moduleerrors.WithCause(err),
		)
	}

	resources, err := k8s.DecodeResources(content)
	if err != nil {
		return nil, moduleerrors.New(
			moduleerrors.ErrInvalidDeployOptions,
			fmt.Sprintf("invalid deploy options: decode dependencies file %s", path),
			moduleerrors.WithCause(err),
		)
	}

	seen := make(map[string]struct{}, len(resources))
	instanceGVK := definition.Spec.Instance.Type.GroupVersionKind()
	definitionGVK := toolApi.GroupVersion.WithKind(toolApi.Kind)
	for index := range resources {
		resource := &resources[index]
		gvk := resource.GroupVersionKind()
		if gvk.Empty() || resource.GetKind() == "List" {
			return nil, invalidDependency(path, index, "must identify one concrete Kubernetes resource")
		}
		if resource.GetName() == "" {
			return nil, invalidDependency(path, index, "metadata.name is required")
		}
		if _, found := resource.Object["status"]; found {
			return nil, invalidDependency(path, index, "status must not be supplied")
		}
		if gvk == definitionGVK {
			return nil, invalidDependency(path, index, "PlatformModuleDefinition resources are not dependencies")
		}
		if gvk == instanceGVK {
			return nil, invalidDependency(path, index, "the module instance belongs in instance.yaml")
		}

		key := dependencyKey(gvk, resource.GetNamespace(), resource.GetName())
		if _, found := seen[key]; found {
			return nil, invalidDependency(path, index, "duplicate resource "+key)
		}
		seen[key] = struct{}{}
	}

	return resources, nil
}

func dependencyKey(gvk schema.GroupVersionKind, namespace string, name string) string {
	return gvk.String() + "/" + namespace + "/" + name
}

func invalidDependency(path string, index int, reason string) error {
	return moduleerrors.New(
		moduleerrors.ErrInvalidDeployOptions,
		fmt.Sprintf("invalid deploy options: dependencies file %s document %d %s", path, index+1, reason),
	)
}
