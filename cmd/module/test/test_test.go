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
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	"k8s.io/cli-runtime/pkg/genericclioptions"

	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
	"github.com/lburgazzoli/odh-platform-tools/pkg/util/exit"
	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
)

type failingWriter struct{}

func (failingWriter) Write(_ []byte) (int, error) {
	return 0, errors.New("output sink unavailable")
}

type recordingRun struct {
	calls   int
	ctx     context.Context
	getter  genericclioptions.RESTClientGetter
	options Options
	result  Result
	err     error
}

func (r *recordingRun) run(
	ctx context.Context,
	getter genericclioptions.RESTClientGetter,
	options Options,
) (Result, error) {
	r.calls++
	r.ctx = ctx
	r.getter = getter
	r.options = options
	return r.result, r.err
}

func TestClassify(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		err      error
		category string
		code     int
	}{
		{name: "success", code: ExitSuccess},
		{name: "timeout", err: context.DeadlineExceeded, category: FailureTimeout, code: ExitFailure},
		{name: "cancelled", err: context.Canceled, category: FailureCancelled, code: ExitFailure},
		{name: "options", err: moduleerrors.New(moduleerrors.ErrInvalidTestOptions, "bad"), category: FailureInvalidOptions, code: ExitUsage},
		{name: "definition", err: moduleerrors.New(moduleerrors.ErrInvalidDefinition, "bad"), category: FailureDefinition, code: ExitUsage},
		{name: "fixture", err: moduleerrors.New(moduleerrors.ErrTestFixture, "bad"), category: FailureFixture, code: ExitUsage},
		{name: "ownership", err: moduleerrors.New(moduleerrors.ErrTestOwnership, "bad"), category: FailureOwnership, code: ExitFailure},
		{name: "runtime", err: moduleerrors.New(moduleerrors.ErrTestRuntime, "bad"), category: FailureRuntime, code: ExitFailure},
		{name: "plain", err: errors.New("bad"), category: FailureRuntime, code: ExitFailure},
	}

	for i := range tests {
		test := tests[i]
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			category, code := classify(test.err)
			g.Expect(category).To(Equal(test.category))
			g.Expect(code).To(Equal(test.code))
		})
	}
}

func TestCommandForwardsOptions(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	ctx := t.Context()
	getter := genericclioptions.NewConfigFlags(true)
	junit := filepath.Join(t.TempDir(), "report.xml")
	recorder := &recordingRun{result: Result{
		RunID:     "run-123",
		Namespace: "modules",
		Owned:     true,
		Cases: []CaseResult{{
			Name: CaseBaseline, Status: moduletck.StatusPass,
		}},
	}}

	command := NewTestCommand(recorder.run, getter)
	var stdout, stderr bytes.Buffer
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SetArgs([]string{
		"--config", "definition.yaml",
		"--instance", "instance.yaml",
		"--related-images-file", "related-images.yaml",
		"--nudge-file", "release-nudge.yaml",
		"--operand-part-of", "sample",
		"--timeout", "2m",
		"--expected-platform-version", "v2.20.0+dev",
		"--expected-platform-type", "OpenDataHub",
		"--expected-monitoring-namespace", "monitoring",
		"--probe", "controller-restart",
		"--probe", "platform-version",
		"--probe-platform-version", "2.21.0",
		"--allow-existing-instance-probes",
		"--diagnostics-dir", "artifacts/diagnostics",
		"--junit-output", junit,
		"--output", "json",
	})

	g.Expect(command.ExecuteContext(ctx)).To(Succeed())
	g.Expect(recorder.calls).To(Equal(1))
	g.Expect(recorder.ctx).To(BeIdenticalTo(ctx))
	g.Expect(recorder.getter).To(BeIdenticalTo(getter))
	g.Expect(recorder.options).To(Equal(Options{
		DefinitionFile:              "definition.yaml",
		InstanceFile:                "instance.yaml",
		RelatedImagesFile:           "related-images.yaml",
		NudgeFile:                   "release-nudge.yaml",
		OperandPartOf:               "sample",
		Timeout:                     2 * time.Minute,
		ExpectedPlatformVersion:     "v2.20.0+dev",
		ExpectedPlatformType:        "OpenDataHub",
		ExpectedMonitoringNamespace: "monitoring",
		Probes:                      []Probe{ProbeControllerRestart, ProbePlatformVersion},
		ProbePlatformVersion:        "2.21.0",
		AllowExistingInstanceProbes: true,
		DiagnosticsDirectory:        "artifacts/diagnostics",
	}))
	g.Expect(stdout.String()).To(ContainSubstring(`"status":"pass"`))
	g.Expect(stderr.String()).To(BeEmpty())
	g.Expect(junit).To(BeAnExistingFile())
}

func TestCommandHelpListsFidelityFlags(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	command := NewTestCommand((&recordingRun{}).run, nil)
	var stdout bytes.Buffer
	command.SetOut(&stdout)
	command.SetArgs([]string{"--help"})

	g.Expect(command.ExecuteContext(t.Context())).To(Succeed())
	g.Expect(stdout.String()).To(SatisfyAll(
		ContainSubstring("--related-images-file"),
		ContainSubstring("--expected-platform-version"),
		ContainSubstring("--expected-platform-type"),
		ContainSubstring("--expected-monitoring-namespace"),
		ContainSubstring("exact deployment-fidelity checks"),
	))
}

func TestCommandRejectsInvalidOptionsBeforeAction(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	recorder := &recordingRun{}
	command := NewTestCommand(recorder.run, nil)
	command.SetOut(&bytes.Buffer{})
	command.SetErr(&bytes.Buffer{})
	command.SetArgs([]string{"--config", "definition.yaml", "--probe", "platform-version"})

	err := command.ExecuteContext(t.Context())
	g.Expect(err).To(HaveOccurred())
	g.Expect(recorder.calls).To(Equal(0))
	var classified *exit.Error
	g.Expect(errors.As(err, &classified)).To(BeTrue())
	g.Expect(classified.ExitCode()).To(Equal(ExitUsage))
	g.Expect(errors.Is(err, moduleerrors.ErrInvalidTestOptions)).To(BeTrue())
}

func TestCommandPrintsActionableReportWriteFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		configure  func(*testing.T, *cobra.Command)
		wantStderr string
	}{
		{
			name: "primary report",
			configure: func(_ *testing.T, command *cobra.Command) {
				command.SetOut(failingWriter{})
			},
			wantStderr: "write report",
		},
		{
			name: "JUnit report",
			configure: func(t *testing.T, command *cobra.Command) {
				command.SetOut(&bytes.Buffer{})
				command.SetArgs([]string{
					"--config", "definition.yaml", "--junit-output", t.TempDir(),
				})
			},
			wantStderr: "write JUnit report",
		},
	}

	for i := range tests {
		test := tests[i]
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			recorder := &recordingRun{result: Result{Cases: []CaseResult{{
				Name: CaseBaseline, Status: moduletck.StatusPass,
			}}}}
			command := NewTestCommand(recorder.run, nil)
			var stderr bytes.Buffer
			command.SetErr(&stderr)
			command.SetArgs([]string{"--config", "definition.yaml"})
			test.configure(t, command)

			err := command.ExecuteContext(t.Context())
			g := NewWithT(t)
			g.Expect(err).To(HaveOccurred())
			var classified *exit.Error
			g.Expect(errors.As(err, &classified)).To(BeTrue())
			g.Expect(classified.ExitCode()).To(Equal(ExitFailure))
			g.Expect(stderr.String()).To(SatisfyAll(
				ContainSubstring("module test definition.yaml: report output failed"),
				ContainSubstring("verify the destination path and permissions"),
				ContainSubstring(test.wantStderr),
			))
		})
	}
}

func TestCommandClassifiesActionFailureAndRetainsPartialResult(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)
	recorder := &recordingRun{
		result: Result{
			Namespace: "modules",
			Cases: []CaseResult{{
				Name: CaseBaseline, Status: moduletck.StatusFail, Message: "not ready",
			}},
		},
		err: moduleerrors.New(moduleerrors.ErrTestRuntime, "probe failed"),
	}
	command := NewTestCommand(recorder.run, nil)
	var stdout, stderr bytes.Buffer
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SetArgs([]string{"--config", "definition.yaml"})

	err := command.ExecuteContext(t.Context())
	g.Expect(err).To(HaveOccurred())
	var classified *exit.Error
	g.Expect(errors.As(err, &classified)).To(BeTrue())
	g.Expect(classified.ExitCode()).To(Equal(ExitFailure))
	g.Expect(stdout.String()).To(ContainSubstring("baseline: fail - not ready"))
	g.Expect(stdout.String()).To(ContainSubstring("runtime: probe failed"))
	g.Expect(stderr.String()).To(ContainSubstring("module test definition.yaml: runtime: probe failed"))
}
