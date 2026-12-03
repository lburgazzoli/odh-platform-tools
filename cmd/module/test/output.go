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
	"fmt"
	"io"
	"os"
	"strings"

	jsonv2 "encoding/json/v2"

	moduletck "github.com/opendatahub-io/odh-platform-utilities/framework/testing/module"
)

// Report statuses and instance modes.
const (
	StatusPass   = "pass"
	StatusFailed = "failed"
	ModeExisting = "existing"
	ModeOwned    = "owned"
)

// Report is the stable CLI projection of a TCK result.
type Report struct {
	Definition  string   `json:"definition"`
	Instance    string   `json:"instance,omitzero"`
	Namespace   string   `json:"namespace"`
	RunID       string   `json:"runID,omitzero"`
	Mode        string   `json:"mode"`
	Status      string   `json:"status"`
	Cases       []Case   `json:"cases"`
	Diagnostics string   `json:"diagnosticsDirectory,omitzero"`
	Failure     *Failure `json:"failure,omitzero"`
}

// Case is one baseline or probe result in execution order.
type Case struct {
	Name    string  `json:"name"`
	Status  string  `json:"status"`
	Checks  []Check `json:"checks"`
	Message string  `json:"message,omitzero"`
}

// Check is one strict validator check.
type Check struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Group     string `json:"group,omitzero"`
	Version   string `json:"version,omitzero"`
	Kind      string `json:"kind,omitzero"`
	Namespace string `json:"namespace,omitzero"`
	Name      string `json:"name,omitzero"`
	Field     string `json:"field,omitzero"`
	Message   string `json:"message,omitzero"`
}

// Failure is one classified invocation failure.
type Failure struct {
	Category string `json:"category"`
	Message  string `json:"message"`
}

func newReport(
	definition string,
	instance string,
	result moduletck.Result,
	failure *Failure,
	passed bool,
) Report {
	report := Report{
		Definition:  definition,
		Instance:    instance,
		Namespace:   result.Namespace,
		RunID:       result.RunID,
		Mode:        ModeExisting,
		Cases:       make([]Case, 0, len(result.Cases)),
		Diagnostics: result.DiagnosticsDirectory,
		Failure:     failure,
		Status:      StatusFailed,
	}
	if result.Owned || instance != "" {
		report.Mode = ModeOwned
	}
	if passed {
		report.Status = StatusPass
	}

	for i := range result.Cases {
		source := result.Cases[i]
		item := Case{
			Name:    source.Name,
			Status:  source.Status,
			Checks:  make([]Check, 0, len(source.Checks)),
			Message: source.Message,
		}
		for j := range source.Checks {
			check := source.Checks[j]
			item.Checks = append(item.Checks, Check{
				ID:        check.ID,
				Status:    check.Status,
				Group:     check.GVK.Group,
				Version:   check.GVK.Version,
				Kind:      check.GVK.Kind,
				Namespace: check.Namespace,
				Name:      check.Name,
				Field:     check.Field,
				Message:   check.Message,
			})
		}
		report.Cases = append(report.Cases, item)
	}
	return report
}

func writeReport(w io.Writer, format string, report Report) error {
	switch format {
	case FormatText:
		return writeTextReport(w, report)
	case FormatJSON:
		return writeJSONReport(w, report)
	default:
		return fmt.Errorf("unsupported output format %q", format)
	}
}

func writeJSONReport(w io.Writer, report Report) error {
	encoded, err := jsonv2.Marshal(report)
	if err != nil {
		return fmt.Errorf("encode json report: %w", err)
	}
	if _, err := w.Write(append(encoded, '\n')); err != nil {
		return fmt.Errorf("write json report: %w", err)
	}
	return nil
}

func writeTextReport(w io.Writer, report Report) error {
	var builder strings.Builder
	fmt.Fprintf(&builder, "module test %s: %s\n", report.Definition, report.Status)
	fmt.Fprintf(&builder, "mode: %s\n", report.Mode)
	if report.Namespace != "" {
		fmt.Fprintf(&builder, "namespace: %s\n", report.Namespace)
	}
	if report.RunID != "" {
		fmt.Fprintf(&builder, "run ID: %s\n", report.RunID)
	}
	for i := range report.Cases {
		item := report.Cases[i]
		fmt.Fprintf(&builder, "%s: %s", item.Name, item.Status)
		if item.Message != "" {
			fmt.Fprintf(&builder, " - %s", item.Message)
		}
		builder.WriteByte('\n')
		for j := range item.Checks {
			check := item.Checks[j]
			fmt.Fprintf(&builder, "  %s: %s", check.ID, check.Status)
			if check.Field != "" {
				fmt.Fprintf(&builder, " (%s)", check.Field)
			}
			if check.Message != "" {
				fmt.Fprintf(&builder, " - %s", check.Message)
			}
			builder.WriteByte('\n')
		}
	}
	if report.Diagnostics != "" && report.Status == StatusFailed {
		fmt.Fprintf(&builder, "diagnostics: %s\n", report.Diagnostics)
	}
	if report.Failure != nil {
		fmt.Fprintf(&builder, "%s: %s\n", report.Failure.Category, report.Failure.Message)
	}
	if _, err := io.WriteString(w, builder.String()); err != nil {
		return fmt.Errorf("write text report: %w", err)
	}
	return nil
}

type junitSuite struct {
	XMLName  xml.Name    `xml:"testsuite"`
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Cases    []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	Classname string        `xml:"classname,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
	SystemOut string        `xml:"system-out,omitempty"`
}

type junitFailure struct {
	Type    string `xml:"type,attr,omitempty"`
	Message string `xml:"message,attr,omitempty"`
	Body    string `xml:",chardata"`
}

func writeJUnitFile(path string, report Report) error {
	suite := junitSuite{Name: "module-tck"}
	hasFailedCase := false
	for i := range report.Cases {
		item := report.Cases[i]
		unit := junitCase{
			Name:      item.Name,
			Classname: report.Definition,
			SystemOut: junitChecks(item.Checks),
		}
		if item.Status != moduletck.StatusPass {
			unit.Failure = &junitFailure{Type: "validation", Message: item.Message, Body: junitChecks(item.Checks)}
			suite.Failures++
			hasFailedCase = true
		}
		suite.Cases = append(suite.Cases, unit)
	}
	if report.Failure != nil && !hasFailedCase {
		suite.Cases = append(suite.Cases, junitCase{
			Name:      "invocation",
			Classname: report.Definition,
			Failure: &junitFailure{
				Type: report.Failure.Category, Message: report.Failure.Message, Body: report.Failure.Message,
			},
		})
		suite.Failures++
	} else if len(suite.Cases) == 0 {
		suite.Cases = append(suite.Cases, junitCase{Name: "invocation", Classname: report.Definition})
	}
	suite.Tests = len(suite.Cases)

	encoded, err := xml.MarshalIndent(suite, "", "  ")
	if err != nil {
		return fmt.Errorf("encode JUnit XML: %w", err)
	}
	content := append([]byte(xml.Header), encoded...)
	content = append(content, '\n')
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func junitChecks(checks []Check) string {
	var builder strings.Builder
	for i := range checks {
		builder.WriteString(checks[i].ID)
		builder.WriteString(": ")
		builder.WriteString(checks[i].Status)
		if checks[i].Message != "" {
			builder.WriteString(" - ")
			builder.WriteString(checks[i].Message)
		}
		builder.WriteByte('\n')
	}
	return builder.String()
}
