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
	"fmt"
	"strings"
	"time"

	"github.com/blang/semver/v4"

	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
)

// Probe identifies one opt-in disruptive TCK case.
type Probe = moduletck.Probe

// Supported probes.
const (
	ProbeControllerRestart Probe = moduletck.ProbeControllerRestart
	ProbePlatformVersion   Probe = moduletck.ProbePlatformVersion
	ProbeInstanceRecreate  Probe = moduletck.ProbeInstanceRecreate
)

// Result and case types are aliases so the reporting adapter exposes the
// neutral runner's result without copying its behavior or data model.
type Result = moduletck.Result

// CaseResult is one ordered result from the shared module TCK.
type CaseResult = moduletck.CaseResult

const (
	// CaseDeploymentFidelity identifies the deployment fidelity case.
	CaseDeploymentFidelity = moduletck.CaseDeploymentFidelity
	// CaseBaseline identifies the neutral platform contract case.
	CaseBaseline = moduletck.CaseBaseline
)

// Options contains the CLI-facing inputs that are specific to the tools
// adapter. The shared runner receives the translated Spec and RunOptions.
type Options struct {
	DefinitionFile              string
	InstanceFile                string
	RelatedImagesFile           string
	NudgeFile                   string
	OperandPartOf               string
	OperandNamespace            string
	Namespace                   string
	Timeout                     time.Duration
	ExpectedPlatformVersion     string
	ExpectedPlatformType        string
	ExpectedMonitoringNamespace string
	Probes                      []Probe
	ProbePlatformVersion        string
	AllowExistingInstanceProbes bool
	DiagnosticsDirectory        string
}

// Validate checks invocation settings before file or cluster access.
func (o Options) Validate() error {
	if strings.TrimSpace(o.DefinitionFile) == "" {
		return invalidOptions("module test requires a definition file (--config)")
	}
	if o.Timeout <= 0 {
		return invalidOptions(fmt.Sprintf("module test timeout must be positive, got %s", o.Timeout))
	}
	if o.ExpectedPlatformVersion != "" {
		if _, err := semver.ParseTolerant(o.ExpectedPlatformVersion); err != nil {
			return invalidOptions(fmt.Sprintf(
				"expected platform version %q is not a semantic version", o.ExpectedPlatformVersion))
		}
	}

	seen := make(map[Probe]struct{}, len(o.Probes))
	hasPlatformVersion := false
	for _, probe := range o.Probes {
		switch probe {
		case ProbeControllerRestart:
		case ProbePlatformVersion:
			hasPlatformVersion = true
		case ProbeInstanceRecreate:
			if strings.TrimSpace(o.InstanceFile) == "" {
				return invalidOptions("instance-recreate requires a test-owned instance (--instance)")
			}
		default:
			return invalidOptions(fmt.Sprintf("unsupported probe %q", probe))
		}

		if _, found := seen[probe]; found {
			return invalidOptions(fmt.Sprintf("probe %q may be requested only once", probe))
		}
		seen[probe] = struct{}{}
	}

	if strings.TrimSpace(o.InstanceFile) == "" && len(o.Probes) > 0 && !o.AllowExistingInstanceProbes {
		return invalidOptions("probes against an existing instance require --allow-existing-instance-probes")
	}

	switch {
	case hasPlatformVersion && strings.TrimSpace(o.ProbePlatformVersion) == "":
		return invalidOptions("platform-version probe requires --probe-platform-version")
	case !hasPlatformVersion && strings.TrimSpace(o.ProbePlatformVersion) != "":
		return invalidOptions("--probe-platform-version requires the platform-version probe")
	case hasPlatformVersion:
		if _, err := semver.ParseTolerant(o.ProbePlatformVersion); err != nil {
			return invalidOptions(fmt.Sprintf("probe platform version %q is not a semantic version", o.ProbePlatformVersion))
		}
	}

	return nil
}

func invalidOptions(message string) error {
	return moduleerrors.New(moduleerrors.ErrInvalidTestOptions, message)
}
