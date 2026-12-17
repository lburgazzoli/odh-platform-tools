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
	"strings"
	"testing"

	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kubeFake "k8s.io/client-go/kubernetes/fake"

	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
)

func TestCheckOperandImageDigests(t *testing.T) {
	t.Parallel()

	const (
		namespace  = "modules"
		partOf     = "sample"
		controller = "sample-operator"
	)
	digest := strings.Repeat("a", 64)
	client := kubeFake.NewSimpleClientset(
		deployment(controller, namespace, partOf, "quay.io/example/operator@sha256:"+strings.Repeat("b", 64)),
		deployment("sample-ui", namespace, partOf, "quay.io/example/ui@sha256:"+digest),
	)

	g := NewWithT(t)
	checks, err := checkOperandImageDigests(
		context.Background(), client, namespace, "", partOf, controller,
		[]string{"RELATED_IMAGE_SAMPLE_UI"},
		map[string]string{"RELATED_IMAGE_SAMPLE_UI": "quay.io/example/ui@sha256:" + digest},
	)

	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(checks).To(HaveLen(1))
	g.Expect(checks[0].Status).To(Equal(moduletck.StatusPass))
	g.Expect(checks[0].Message).To(ContainSubstring("RELATED_IMAGE_SAMPLE_UI"))
}

func TestCheckOperandImageDigestsRejectsUnknownDigest(t *testing.T) {
	t.Parallel()

	client := kubeFake.NewSimpleClientset(
		deployment("sample-ui", "modules", "sample", "quay.io/example/ui@sha256:"+strings.Repeat("b", 64)),
	)
	g := NewWithT(t)
	checks, err := checkOperandImageDigests(
		context.Background(), client, "modules", "", "sample", "sample-operator",
		[]string{"RELATED_IMAGE_SAMPLE_UI"},
		map[string]string{"RELATED_IMAGE_SAMPLE_UI": "quay.io/example/ui@sha256:" + strings.Repeat("a", 64)},
	)

	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(checks).To(HaveLen(1))
	g.Expect(checks[0].Status).To(Equal(moduletck.StatusFail))
	g.Expect(checks[0].Message).To(ContainSubstring("absent from release-nudge.yaml"))
}

func TestCheckOperandImageDigestsRequiresMatchingDeployment(t *testing.T) {
	t.Parallel()

	client := kubeFake.NewSimpleClientset()
	g := NewWithT(t)
	checks, err := checkOperandImageDigests(
		context.Background(), client, "modules", "", "sample", "sample-operator",
		[]string{"RELATED_IMAGE_SAMPLE_UI"},
		map[string]string{"RELATED_IMAGE_SAMPLE_UI": "quay.io/example/ui@sha256:" + strings.Repeat("a", 64)},
	)

	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(checks).To(HaveLen(1))
	g.Expect(checks[0].Status).To(Equal(moduletck.StatusFail))
	g.Expect(checks[0].Message).To(ContainSubstring("no non-controller Deployments matched"))
}

func deployment(name string, namespace string, partOf string, image string) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				operandPartOfLabelKey: partOf,
			},
		},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": name}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": name}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "manager", Image: image}}},
			},
		},
	}
}
