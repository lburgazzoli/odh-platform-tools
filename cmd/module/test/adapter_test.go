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

package test

import (
	"testing"

	. "github.com/onsi/gomega"

	toolApi "github.com/lburgazzoli/odh-platform-tools/pkg/module/api/v1alpha1"
	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
)

func TestSpecFromDefinitionTranslatesToolsExpectations(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	definition := toolApi.PlatformModuleDefinition{}
	definition.Name = "synthetic"
	definition.Spec.Instance = toolApi.Instance{
		Name: "synthetic-instance",
		Type: toolApi.ModuleType{
			Group:   "components.platform.opendatahub.io",
			Version: "v1alpha1",
			Kind:    "SyntheticModule",
		},
	}
	definition.Spec.Controller.Deployment = toolApi.ControllerDeployment{
		Name: "synthetic-controller",
		Container: &toolApi.ContainerDefinition{
			Name:  "manager",
			Image: "{{RELATED_IMAGE_CONTROLLER}}",
		},
		InitContainer: &toolApi.ContainerTarget{
			Name:  "init",
			Image: "{{RELATED_IMAGE_INIT}}",
		},
	}
	definition.Spec.RelatedImages = []string{"RELATED_IMAGE_OPERAND"}

	spec, err := specFromDefinition(definition, "applications", nil, "v2.20.0+dev", "OpenDataHub", "monitoring", map[string]string{
		"RELATED_IMAGE_CONTROLLER": "quay.io/example/controller:v1",
		"RELATED_IMAGE_INIT":       "quay.io/example/init:v1",
		"RELATED_IMAGE_OPERAND":    "quay.io/example/operand:v1",
	})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(spec).To(SatisfyAll(
		HaveField("GVK.Kind", Equal("SyntheticModule")),
		HaveField("Name", Equal("synthetic-instance")),
		HaveField("Deployment.Name", Equal("synthetic-controller")),
		HaveField("Deployment.ContainerName", Equal("manager")),
		HaveField("Deployment.InitContainerName", Equal("init")),
		HaveField("ConfigMap.Name", Equal("odh-synthetic-config")),
		HaveField("Platform.Phase", Equal(moduletck.PhaseReady)),
		HaveField("Platform.Version", Equal("v2.20.0+dev")),
		HaveField("Platform.ApplicationsNamespace", Equal("applications")),
		HaveField("Platform.MonitoringNamespace", Equal("monitoring")),
		HaveField("Platform.Type", Equal("OpenDataHub")),
		HaveField("Images.Controller", Equal("quay.io/example/controller:v1")),
		HaveField("Images.InitContainer", Equal("quay.io/example/init:v1")),
		HaveField("Images.Related", HaveKeyWithValue("RELATED_IMAGE_OPERAND", "quay.io/example/operand:v1")),
	))
	g.Expect(spec.Ownership).NotTo(BeNil())
	g.Expect(spec.Ownership.GVK).To(Equal(toolApi.GroupVersion.WithKind(toolApi.Kind)))
	g.Expect(spec.Ownership.APIVersion).To(Equal(toolApi.APIVersion))
	g.Expect(spec.Ownership.Kind).To(Equal(toolApi.Kind))
	g.Expect(spec.Ownership.Name).To(Equal("synthetic"))
	g.Expect(spec.Ownership.Controller).NotTo(BeNil())
	g.Expect(*spec.Ownership.Controller).To(BeTrue())
}
