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
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	jsonv2 "encoding/json/v2"

	. "github.com/onsi/gomega"

	"k8s.io/apimachinery/pkg/runtime/schema"

	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
)

func reportResult() moduletck.Result {
	return moduletck.Result{
		RunID:                "run-123",
		Namespace:            "modules",
		Owned:                true,
		DiagnosticsDirectory: "artifacts/diagnostics",
		Cases: []moduletck.CaseResult{
			{
				Name:   moduletck.CaseDeploymentFidelity,
				Status: moduletck.StatusPass,
				Checks: []moduletck.Check{{
					ID: "DEFINITION_PERSISTED", Status: moduletck.StatusPass,
					GVK: schema.GroupVersionKind{Group: "config.opendatahub.io", Version: "v1alpha1",
						Kind: "PlatformModuleDefinition"},
					Message: "persisted definition has a server UID",
				}},
			},
			{
				Name:   moduletck.CaseBaseline,
				Status: moduletck.StatusPass,
				Checks: []moduletck.Check{{
					ID: moduletck.CheckModuleAPI, Status: moduletck.StatusPass,
					GVK:     schema.GroupVersionKind{Group: "sample.io", Version: "v1", Kind: "Sample"},
					Message: "api is discoverable",
				}},
			},
			{
				Name: string(moduletck.ProbeControllerRestart), Status: moduletck.StatusFail,
				Message: "replacement did not become ready",
			},
		},
	}
}

func TestReportProjectionAndFormats(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	failure := &Failure{Category: FailureRuntime, Message: "probe failed"}
	report := newReport("definition.yaml", "instance.yaml", reportResult(), failure, false)
	g.Expect(report.Status).To(Equal(StatusFailed))
	g.Expect(report.Mode).To(Equal(ModeOwned))
	g.Expect(report.Cases).To(HaveLen(3))
	g.Expect(report.Cases[0].Checks).To(Equal([]Check{{
		ID: "DEFINITION_PERSISTED", Status: moduletck.StatusPass,
		Group: "config.opendatahub.io", Version: "v1alpha1", Kind: "PlatformModuleDefinition",
		Message: "persisted definition has a server UID",
	}}))

	var text strings.Builder
	g.Expect(writeTextReport(&text, report)).To(Succeed())
	g.Expect(text.String()).To(Equal(`module test definition.yaml: failed
mode: owned
namespace: modules
run ID: run-123
deployment-fidelity: pass
  DEFINITION_PERSISTED: pass - persisted definition has a server UID
baseline: pass
  MODULE_API: pass - api is discoverable
controller-restart: fail - replacement did not become ready
diagnostics: artifacts/diagnostics
runtime: probe failed
`))

	var document strings.Builder
	g.Expect(writeJSONReport(&document, report)).To(Succeed())
	var decoded map[string]any
	g.Expect(jsonv2.Unmarshal([]byte(document.String()), &decoded)).To(Succeed())
	g.Expect(decoded["status"]).To(Equal(StatusFailed))
	cases, ok := decoded["cases"].([]any)
	g.Expect(ok).To(BeTrue())
	g.Expect(cases).To(HaveLen(3))
}

func TestReportCasesAreAlwaysArrays(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	report := newReport("definition.yaml", "", moduletck.Result{}, nil, false)
	g.Expect(report.Cases).NotTo(BeNil())
	var document strings.Builder
	g.Expect(writeJSONReport(&document, report)).To(Succeed())
	g.Expect(document.String()).To(ContainSubstring(`"cases":[]`))
}

func TestJUnitFile(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	path := filepath.Join(t.TempDir(), "report.xml")
	report := newReport("definition.yaml", "instance.yaml", reportResult(),
		&Failure{Category: FailureRuntime, Message: "probe failed"}, false)
	g.Expect(writeJUnitFile(path, report)).To(Succeed())
	content, err := os.ReadFile(path)
	g.Expect(err).NotTo(HaveOccurred())

	var suite junitSuite
	g.Expect(xml.Unmarshal(content, &suite)).To(Succeed())
	g.Expect(suite.Tests).To(Equal(3))
	g.Expect(suite.Failures).To(Equal(1))
	g.Expect(suite.Cases[0].Name).To(Equal(moduletck.CaseDeploymentFidelity))
	g.Expect(suite.Cases[1].Name).To(Equal(moduletck.CaseBaseline))
	g.Expect(suite.Cases[2].Failure).NotTo(BeNil())
	g.Expect(suite.Cases).NotTo(ContainElement(HaveField("Name", "invocation")),
		"a failed case already represents the invocation failure")
}

func TestJUnitAddsInvocationFailureWhenCasesPassed(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	path := filepath.Join(t.TempDir(), "report.xml")
	result := reportResult()
	result.Cases = result.Cases[:2]
	report := newReport("definition.yaml", "instance.yaml", result,
		&Failure{Category: FailureRuntime, Message: "cleanup failed"}, false)
	g.Expect(writeJUnitFile(path, report)).To(Succeed())
	content, err := os.ReadFile(path)
	g.Expect(err).NotTo(HaveOccurred())

	var suite junitSuite
	g.Expect(xml.Unmarshal(content, &suite)).To(Succeed())
	g.Expect(suite.Tests).To(Equal(3))
	g.Expect(suite.Failures).To(Equal(1))
	g.Expect(suite.Cases[2]).To(SatisfyAll(
		HaveField("Name", "invocation"),
		HaveField("Failure", Not(BeNil())),
	))
}
