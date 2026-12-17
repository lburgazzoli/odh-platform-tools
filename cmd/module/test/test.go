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

// Package test provides the generic module TCK command and reports.
package test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"k8s.io/cli-runtime/pkg/genericclioptions"

	"github.com/lburgazzoli/odh-platform-tools/pkg/module/configdir"
	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
	"github.com/lburgazzoli/odh-platform-tools/pkg/util/exit"
	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
)

// Process exit statuses.
const (
	ExitSuccess = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// DefaultTimeout is the default overall TCK budget.
const DefaultTimeout = moduletck.DefaultTimeout

// Run is the command's injectable action boundary.
type Run func(
	ctx context.Context,
	getter genericclioptions.RESTClientGetter,
	options Options,
) (Result, error)

// Classified command failure categories.
const (
	FailureTimeout        = "timeout"
	FailureCancelled      = "cancelled"
	FailureInvalidOptions = "invalid-options"
	FailureDefinition     = "definition"
	FailureFixture        = "fixture"
	FailureOwnership      = "ownership"
	FailureRuntime        = "runtime"
)

func classify(err error) (string, int) {
	switch {
	case err == nil:
		return "", ExitSuccess
	case errors.Is(err, context.DeadlineExceeded):
		return FailureTimeout, ExitFailure
	case errors.Is(err, context.Canceled):
		return FailureCancelled, ExitFailure
	case errors.Is(err, moduleerrors.ErrInvalidTestOptions), errors.Is(err, moduletck.ErrInvalidOptions):
		return FailureInvalidOptions, ExitUsage
	case errors.Is(err, moduleerrors.ErrInvalidDefinition), errors.Is(err, moduletck.ErrInvalidSpec):
		return FailureDefinition, ExitUsage
	case errors.Is(err, moduleerrors.ErrTestFixture), errors.Is(err, moduletck.ErrFixture):
		return FailureFixture, ExitUsage
	case errors.Is(err, moduleerrors.ErrTestOwnership), errors.Is(err, moduletck.ErrOwnership):
		return FailureOwnership, ExitFailure
	default:
		return FailureRuntime, ExitFailure
	}
}

type commandOptions struct {
	config                      string
	instance                    string
	relatedImagesFile           string
	nudgeFile                   string
	operandPartOf               string
	operandNamespace            string
	timeout                     time.Duration
	expectedPlatformVersion     string
	expectedPlatformType        string
	expectedMonitoringNamespace string
	probes                      []string
	probePlatformVersion        string
	allowExistingInstanceProbes bool
	diagnosticsDirectory        string
	junitOutput                 string
	format                      outputFormat
	configDir                   string
}

// NewTestCommand binds TCK flags to action. Parent command wiring is
// intentionally left to cmd/module/module.go's owner.
func NewTestCommand(action Run, getter genericclioptions.RESTClientGetter) *cobra.Command {
	options := commandOptions{timeout: DefaultTimeout, format: FormatText}
	command := &cobra.Command{
		Use:           "test",
		Short:         "Run the generic module compatibility test kit",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			return options.execute(command, action, getter)
		},
	}

	flags := command.Flags()
	flags.StringVar(&options.config, "config", "", "module definition file (required unless --config-dir is used)")
	flags.StringVar(&options.configDir, "config-dir", "",
		"directory containing conventional module.yaml, instance.yaml, and related-images.yaml files")
	flags.StringVar(&options.instance, "instance", "", "optional single-object instance manifest; enables test-owned mode")
	flags.StringVar(&options.relatedImagesFile, "related-images-file", "",
		"YAML file of related image sources used for exact deployment-fidelity checks")
	flags.StringVar(&options.nudgeFile, "nudge-file", "",
		"raw release nudge YAML used to resolve related images")
	flags.StringVar(&options.operandPartOf, "operand-part-of", "",
		"optional platform.opendatahub.io/part-of label value for operand image checks")
	flags.StringVar(&options.operandNamespace, "operand-namespace", "",
		"optional namespace to scan for operand Deployments; empty scans all namespaces")
	flags.DurationVar(&options.timeout, "timeout", DefaultTimeout, "overall TCK budget; positive")
	flags.StringVar(&options.expectedPlatformVersion, "expected-platform-version", "",
		"expected platform ConfigMap semantic version; compared in normalized form")
	flags.StringVar(&options.expectedPlatformType, "expected-platform-type", "",
		"expected ODH_MODULE_OPERATOR_PLATFORM_TYPE value")
	flags.StringVar(&options.expectedMonitoringNamespace, "expected-monitoring-namespace", "",
		"expected MONITORING_NAMESPACE value")
	flags.StringArrayVar(&options.probes, "probe", nil,
		"repeatable probe: controller-restart, platform-version, or instance-recreate")
	flags.StringVar(&options.probePlatformVersion, "probe-platform-version", "",
		"semantic version used by the platform-version probe (required for that probe)")
	flags.BoolVar(&options.allowExistingInstanceProbes, "allow-existing-instance-probes", false,
		"allow controller-restart and platform-version probes in existing-instance mode")
	flags.StringVar(&options.diagnosticsDirectory, "diagnostics-dir", "",
		"best-effort failure diagnostics directory (never collects Secrets)")
	flags.StringVar(&options.junitOutput, "junit-output", "", "optional JUnit XML report file")
	flags.Var(&options.format, "output", "report format: text or json (default text)")

	return command
}

func (o commandOptions) execute(
	command *cobra.Command,
	action Run,
	getter genericclioptions.RESTClientGetter,
) error {
	paths := configdir.Resolve(o.configDir, o.config, o.instance, o.relatedImagesFile, "", "")
	o.config = paths.DefinitionFile
	o.instance = paths.InstanceFile
	o.relatedImagesFile = paths.RelatedImagesFile

	probes := make([]Probe, 0, len(o.probes))
	for _, probe := range o.probes {
		probes = append(probes, Probe(probe))
	}
	options := Options{
		DefinitionFile:              o.config,
		InstanceFile:                o.instance,
		RelatedImagesFile:           o.relatedImagesFile,
		NudgeFile:                   o.nudgeFile,
		OperandPartOf:               o.operandPartOf,
		OperandNamespace:            o.operandNamespace,
		Timeout:                     o.timeout,
		ExpectedPlatformVersion:     o.expectedPlatformVersion,
		ExpectedPlatformType:        o.expectedPlatformType,
		ExpectedMonitoringNamespace: o.expectedMonitoringNamespace,
		Probes:                      probes,
		ProbePlatformVersion:        o.probePlatformVersion,
		AllowExistingInstanceProbes: o.allowExistingInstanceProbes,
		DiagnosticsDirectory:        o.diagnosticsDirectory,
	}

	var result Result
	var err error
	if validationErr := options.Validate(); validationErr != nil {
		err = validationErr
	} else {
		result, err = action(command.Context(), getter, options)
	}

	category, code := classify(err)
	var failure *Failure
	if err != nil {
		failure = &Failure{Category: category, Message: err.Error()}
	}
	passed := err == nil && result.Passed()
	report := newReport(o.config, o.instance, result, failure, passed)

	var writeErrors []error
	if writeErr := writeReport(command.OutOrStdout(), o.format.String(), report); writeErr != nil {
		writeErrors = append(writeErrors, fmt.Errorf("write report: %w", writeErr))
	}
	if strings.TrimSpace(o.junitOutput) != "" {
		if writeErr := writeJUnitFile(o.junitOutput, report); writeErr != nil {
			writeErrors = append(writeErrors, fmt.Errorf("write JUnit report: %w", writeErr))
		}
	}
	if len(writeErrors) > 0 {
		outputErr := errors.Join(writeErrors...)
		summary := fmt.Sprintf(
			"module test %s: report output failed; verify the destination path and permissions: %v",
			o.config, outputErr)
		if failure != nil {
			summary += fmt.Sprintf("; test failure: %s: %s", failure.Category, failure.Message)
		}
		_, summaryErr := fmt.Fprintln(command.ErrOrStderr(), summary)
		if summaryErr != nil {
			summaryErr = fmt.Errorf("write report failure summary: %w", summaryErr)
		}
		return &exit.Error{Code: ExitFailure, Err: errors.Join(err, outputErr, summaryErr)}
	}

	if failure != nil {
		if _, writeErr := fmt.Fprintf(command.ErrOrStderr(), "module test %s: %s: %s\n",
			o.config, category, err); writeErr != nil {
			return &exit.Error{Code: ExitFailure, Err: errors.Join(err, fmt.Errorf("write failure summary: %w", writeErr))}
		}
	}

	switch {
	case code != ExitSuccess:
		return &exit.Error{Code: code, Err: err}
	case !passed:
		return &exit.Error{Code: ExitFailure}
	default:
		return nil
	}
}
