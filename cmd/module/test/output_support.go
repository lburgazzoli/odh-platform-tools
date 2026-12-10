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

import "fmt"

// Report output formats.
const (
	FormatText = "text"
	FormatJSON = "json"
)

type outputFormat string

func (f *outputFormat) String() string { return string(*f) }

func (f *outputFormat) Set(value string) error {
	switch value {
	case FormatText, FormatJSON:
		*f = outputFormat(value)
		return nil
	default:
		return fmt.Errorf("output must be %q or %q", FormatText, FormatJSON)
	}
}

func (f *outputFormat) Type() string { return "format" }
