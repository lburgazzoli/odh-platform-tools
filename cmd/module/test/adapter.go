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
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/blang/semver/v4"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	toolApi "github.com/lburgazzoli/odh-platform-tools/pkg/module/api/v1alpha1"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/deployer/cluster"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/deployer/images"
	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/loader"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/validator"
	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
	"k8s.io/cli-runtime/pkg/genericclioptions"
)

// Action loads tools inputs and delegates all live TCK behavior to the neutral
// framework testing module. The tools-specific work here is limited to
// definition/default handling, image-source resolution, and Kubernetes client
// composition.
func Action(ctx context.Context, getter genericclioptions.RESTClientGetter, options Options) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := options.Validate(); err != nil {
		return Result{}, err
	}

	budget := options.Timeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < budget {
			budget = remaining
		}
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	namespace := options.Namespace
	if namespace == "" {
		resolved, err := cluster.ResolveNamespace(getter)
		if err != nil {
			return Result{}, moduleerrors.WrapStage("resolve the namespace", err)
		}
		namespace = resolved
	}
	result := Result{Namespace: namespace}

	if err := validator.ValidateNamespace(namespace); err != nil {
		return result, err
	}

	definition, err := loader.LoadFromPath(ctx, options.DefinitionFile)
	if err != nil {
		return result, moduleerrors.WrapStage("load the module definition", err)
	}
	selectors := validator.SelectorsFromDefinition(definition)
	if err := validator.ValidateSelectors(selectors, namespace); err != nil {
		return result, err
	}

	var fixture *unstructured.Unstructured
	if strings.TrimSpace(options.InstanceFile) != "" {
		fixture, err = moduletck.LoadFixture(options.InstanceFile)
		if err != nil {
			return result, wrapRunnerError("load the module instance fixture", err)
		}
	}

	var resolvedImages map[string]string
	if options.NudgeFile != "" {
		resolvedImages, err = images.SnapshotWithNudge(options.RelatedImagesFile, options.NudgeFile, definition)
	} else {
		resolvedImages, err = images.Snapshot(options.RelatedImagesFile, definition)
	}
	if err != nil {
		return result, err
	}

	restConfig, err := getter.ToRESTConfig()
	if err != nil {
		return result, moduleerrors.WrapStage("resolve the Kubernetes configuration", err)
	}
	config := rest.CopyConfig(restConfig)

	discoveryClient, err := discovery.NewDiscoveryClientForConfig(config)
	if err != nil {
		return result, moduleerrors.WrapStage("create the discovery client", err)
	}
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return result, moduleerrors.WrapStage("create the dynamic client", err)
	}
	kubeClient, err := kubernetes.NewForConfig(config)
	if err != nil {
		return result, moduleerrors.WrapStage("create the Kubernetes client", err)
	}

	platformVersion := options.ExpectedPlatformVersion
	if platformVersion == "" {
		platformVersion, err = currentPlatformVersion(ctx, kubeClient, namespace, selectors.ConfigMapName)
		if err != nil {
			return result, wrapRunnerError("resolve the current platform version", err)
		}
	}

	spec, err := specFromDefinition(definition, namespace, fixture, platformVersion,
		options.ExpectedPlatformType, options.ExpectedMonitoringNamespace, resolvedImages)
	if err != nil {
		return result, err
	}
	if fixture != nil {
		if err := moduletck.ValidateFixture(spec, fixture); err != nil {
			return result, wrapRunnerError("validate the module instance fixture", err)
		}
	}

	service := moduletck.NewService(discoveryClient, dynamicClient, kubeClient)
	tested, err := service.Run(ctx, spec, moduletck.RunOptions{
		Timeout:                     options.Timeout,
		Probes:                      options.Probes,
		ProbePlatformVersion:        options.ProbePlatformVersion,
		AllowExistingInstanceProbes: options.AllowExistingInstanceProbes,
		DiagnosticsDirectory:        options.DiagnosticsDirectory,
	})

	if options.OperandPartOf != "" {
		checks, operandErr := checkOperandImageDigests(ctx, kubeClient, namespace,
			options.OperandNamespace, options.OperandPartOf, definition.ControllerDeploymentName(), definition.Spec.RelatedImages, resolvedImages)
		appendOperandChecks(&tested, checks)
		if operandErr != nil && err == nil {
			err = operandErr
		}
	}

	if err != nil {
		return tested, wrapRunnerError("run the module TCK", err)
	}
	return tested, nil
}

func currentPlatformVersion(
	ctx context.Context,
	client kubernetes.Interface,
	namespace string,
	name string,
) (string, error) {
	configMap, err := client.CoreV1().ConfigMaps(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	value := configMap.Data["platformVersion"]
	parsed, err := semver.ParseTolerant(value)
	if err != nil {
		return "", fmt.Errorf("ConfigMap %s/%s has invalid data.platformVersion %q: %w", namespace, name, value, err)
	}
	return parsed.String(), nil
}

func specFromDefinition(
	definition toolApi.PlatformModuleDefinition,
	namespace string,
	fixture *unstructured.Unstructured,
	platformVersion string,
	platformType string,
	monitoringNamespace string,
	resolvedImages map[string]string,
) (moduletck.Spec, error) {
	container := definition.Spec.Controller.Deployment.Container
	if container == nil {
		return moduletck.Spec{}, moduleerrors.New(moduleerrors.ErrInvalidDefinition,
			"invalid module definition: controller container is not configured")
	}

	controllerImage := images.ResolveImage(container.Image, resolvedImages)
	if controllerImage == "" {
		return moduletck.Spec{}, moduleerrors.New(moduleerrors.ErrTestRuntime, fmt.Sprintf(
			"controller image %q could not be resolved from the configured image sources", container.Image))
	}

	spec := moduletck.Spec{
		GVK:       definition.Spec.Instance.Type.GroupVersionKind(),
		Name:      definition.Spec.Instance.Name,
		Namespace: namespace,
		Deployment: moduletck.DeploymentSpec{
			Name:              definition.ControllerDeploymentName(),
			ContainerName:     container.Name,
			InitContainerName: "",
		},
		ConfigMap: moduletck.ConfigMapSpec{
			Name:               validator.SelectorsFromDefinition(definition).ConfigMapName,
			PlatformVersionKey: "platformVersion",
		},
		Platform: moduletck.PlatformExpectations{
			Phase:                 moduletck.PhaseReady,
			Version:               platformVersion,
			ApplicationsNamespace: namespace,
			MonitoringNamespace:   monitoringNamespace,
			Type:                  platformType,
		},
		Images: moduletck.ImageExpectations{
			Controller: controllerImage,
			Related:    make(map[string]string, len(definition.Spec.RelatedImages)),
		},
		Ownership: &moduletck.OwnerExpectation{
			GVK:        toolApi.GroupVersion.WithKind(toolApi.Kind),
			APIVersion: toolApi.APIVersion,
			Kind:       toolApi.Kind,
			Name:       definition.Name,
			Controller: boolPointer(true),
		},
		Fixture: fixture,
	}

	// Image source expansion intentionally happens through the same tools
	// resolver used by deploy, so fidelity compares the exact values that were
	// available at deployment time.
	if init := definition.Spec.Controller.Deployment.InitContainer; init != nil {
		spec.Deployment.InitContainerName = init.Name
		initImage := init.Image
		if initImage == "" {
			initImage = container.Image
		}
		spec.Images.InitContainer = images.ResolveImage(initImage, resolvedImages)
		if spec.Images.InitContainer == "" {
			return moduletck.Spec{}, moduleerrors.New(moduleerrors.ErrTestRuntime, fmt.Sprintf(
				"init container image %q could not be resolved from the configured image sources", initImage))
		}
	}

	for _, name := range definition.Spec.RelatedImages {
		spec.Images.Related[name] = resolvedImages[name]
	}

	return spec, nil
}

func boolPointer(value bool) *bool { return &value }

func wrapRunnerError(stage string, err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, moduletck.ErrInvalidOptions):
		return moduleerrors.New(moduleerrors.ErrInvalidTestOptions, err.Error(), moduleerrors.WithCause(err))
	case errors.Is(err, moduletck.ErrFixture):
		return moduleerrors.New(moduleerrors.ErrTestFixture, err.Error(), moduleerrors.WithCause(err))
	case errors.Is(err, moduletck.ErrOwnership):
		return moduleerrors.New(moduleerrors.ErrTestOwnership, err.Error(), moduleerrors.WithCause(err))
	case errors.Is(err, moduletck.ErrInvalidSpec):
		return moduleerrors.New(moduleerrors.ErrInvalidDefinition, err.Error(), moduleerrors.WithCause(err))
	case errors.Is(err, moduletck.ErrRuntime):
		return moduleerrors.New(moduleerrors.ErrTestRuntime, err.Error(), moduleerrors.WithCause(err))
	default:
		return moduleerrors.WrapStage(stage, err)
	}
}
