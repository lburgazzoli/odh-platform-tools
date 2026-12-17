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
	"fmt"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"

	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
)

const (
	operandPartOfLabelKey    = "platform.opendatahub.io/part-of"
	CheckOperandImageDigests = "OPERAND_IMAGE_DIGESTS"
)

func checkOperandImageDigests(
	ctx context.Context,
	client kubernetes.Interface,
	controllerNamespace string,
	operandNamespace string,
	partOf string,
	controllerDeployment string,
	relatedImageNames []string,
	resolvedImages map[string]string,
) ([]moduletck.Check, error) {
	deploymentGVK := schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"}
	identity := func(namespace string, name string) moduletck.Check {
		return moduletck.Check{
			ID:        CheckOperandImageDigests,
			GVK:       deploymentGVK,
			Namespace: namespace,
			Name:      name,
			Field:     "spec.template.spec.containers[].image",
		}
	}

	expectedByDigest := make(map[string][]string, len(relatedImageNames))
	for _, name := range relatedImageNames {
		digest, ok := imageDigest(resolvedImages[name])
		if !ok {
			check := identity(controllerNamespace, controllerDeployment)
			check.Status = moduletck.StatusError
			check.Message = fmt.Sprintf("related image %q is not resolved to a sha256 digest", name)
			return []moduletck.Check{check}, fmt.Errorf("%w: %s", moduletck.ErrRuntime, check.Message)
		}
		expectedByDigest[digest] = append(expectedByDigest[digest], name)
	}

	if len(expectedByDigest) == 0 {
		check := identity(controllerNamespace, controllerDeployment)
		check.Status = moduletck.StatusError
		check.Message = "no related-image digests were supplied"
		return []moduletck.Check{check}, fmt.Errorf("%w: %s", moduletck.ErrRuntime, check.Message)
	}

	list, err := client.AppsV1().Deployments(operandNamespace).List(ctx, metav1.ListOptions{
		LabelSelector: labels.Set{operandPartOfLabelKey: partOf}.AsSelector().String(),
	})
	if err != nil {
		check := identity(controllerNamespace, controllerDeployment)
		check.Status = moduletck.StatusError
		check.Message = fmt.Sprintf("list Deployments with %s=%q: %v", operandPartOfLabelKey, partOf, err)
		return []moduletck.Check{check}, fmt.Errorf("%w: %s", moduletck.ErrRuntime, check.Message)
	}

	deployments := make([]int, 0, len(list.Items))
	for i := range list.Items {
		if list.Items[i].Name != controllerDeployment || list.Items[i].Namespace != controllerNamespace {
			deployments = append(deployments, i)
		}
	}
	sort.Slice(deployments, func(i, j int) bool {
		return list.Items[deployments[i]].Name < list.Items[deployments[j]].Name
	})

	if len(deployments) == 0 {
		check := identity(controllerNamespace, controllerDeployment)
		check.Status = moduletck.StatusFail
		check.Message = fmt.Sprintf("no non-controller Deployments matched %s=%q in namespace %q", operandPartOfLabelKey, partOf, operandNamespace)
		return []moduletck.Check{check}, nil
	}

	checks := make([]moduletck.Check, 0, len(deployments))
	for _, index := range deployments {
		deployment := &list.Items[index]
		check := identity(deployment.Namespace, deployment.Name)
		var findings []string
		var matches []string

		containers := make([]corev1.Container, 0,
			len(deployment.Spec.Template.Spec.InitContainers)+len(deployment.Spec.Template.Spec.Containers))
		containers = append(containers, deployment.Spec.Template.Spec.InitContainers...)
		containers = append(containers, deployment.Spec.Template.Spec.Containers...)
		if len(containers) == 0 {
			findings = append(findings, "Deployment has no containers")
		}

		for _, container := range containers {
			digest, ok := imageDigest(container.Image)
			if !ok {
				findings = append(findings, fmt.Sprintf("container %q image %q is not sha256 digest-pinned", container.Name, container.Image))
				continue
			}
			keys := expectedByDigest[digest]
			if len(keys) == 0 {
				findings = append(findings, fmt.Sprintf("container %q uses digest %s, which is absent from release-nudge.yaml", container.Name, digest))
				continue
			}
			matches = append(matches, fmt.Sprintf("%s=%s (%s)", container.Name, digest, strings.Join(keys, ",")))
		}

		if len(findings) > 0 {
			check.Status = moduletck.StatusFail
			check.Message = strings.Join(findings, "; ")
		} else {
			check.Status = moduletck.StatusPass
			check.Message = "all workload container images match resolved related-image digests: " + strings.Join(matches, ", ")
		}
		checks = append(checks, check)
	}

	return checks, nil
}

func imageDigest(image string) (string, bool) {
	marker := "@sha256:"
	index := strings.LastIndex(image, marker)
	if index < 0 {
		return "", false
	}
	digest := strings.ToLower(image[index+len(marker):])
	if len(digest) != 64 {
		return "", false
	}
	for _, character := range digest {
		if !((character >= '0' && character <= '9') || (character >= 'a' && character <= 'f')) {
			return "", false
		}
	}
	return digest, true
}

func appendOperandChecks(result *Result, checks []moduletck.Check) {
	if len(checks) == 0 {
		return
	}
	for i := range result.Cases {
		if result.Cases[i].Name != CaseDeploymentFidelity {
			continue
		}
		result.Cases[i].Checks = append(result.Cases[i].Checks, checks...)
		for _, check := range checks {
			if check.Status != moduletck.StatusPass {
				result.Cases[i].Status = moduletck.StatusFail
				result.Cases[i].Message = "deployment fidelity did not pass"
				return
			}
		}
		return
	}

	result.Cases = append(result.Cases, moduletck.CaseResult{
		Name:    CaseDeploymentFidelity,
		Status:  moduletck.StatusFail,
		Checks:  checks,
		Message: "deployment fidelity did not pass",
	})
}
