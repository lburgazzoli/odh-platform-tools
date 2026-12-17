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

// Package configdir resolves conventional module configuration files.
package configdir

import (
	"os"
	"path/filepath"
)

const (
	// DefinitionFile is the conventional module definition filename.
	DefinitionFile = "module.yaml"
	// InstanceFile is the conventional module fixture filename.
	InstanceFile = "instance.yaml"
	// RelatedImagesFile is the conventional related-image filename.
	RelatedImagesFile = "related-images.yaml"
	// NudgeFile is the conventional release nudge filename.
	NudgeFile = "release-nudge.yaml"
	// DependenciesFile is the conventional prerequisite resource filename.
	DependenciesFile = "dependencies.yaml"
)

// Paths contains the resolved module configuration paths. Explicit paths take
// precedence over files discovered in Dir. Optional files are empty when the
// conventional file is absent.
type Paths struct {
	DefinitionFile    string
	InstanceFile      string
	RelatedImagesFile string
	NudgeFile         string
	DependenciesFile  string
}

// Resolve fills omitted paths from Dir. DefinitionFile is always resolved when
// Dir is set; the other files are resolved only when their conventional file
// exists. This preserves existing commands' optional-file behavior.
func Resolve(dir, definitionFile, instanceFile, relatedImagesFile, nudgeFile, dependenciesFile string) Paths {
	return Paths{
		DefinitionFile:    resolveRequired(dir, definitionFile, DefinitionFile),
		InstanceFile:      resolveOptional(dir, instanceFile, InstanceFile),
		RelatedImagesFile: resolveOptional(dir, relatedImagesFile, RelatedImagesFile),
		NudgeFile:         resolveNudge(dir, nudgeFile),
		DependenciesFile:  resolveOptional(dir, dependenciesFile, DependenciesFile),
	}
}

func resolveRequired(dir, explicit, name string) string {
	if explicit != "" || dir == "" {
		return explicit
	}
	return filepath.Join(dir, name)
}

func resolveNudge(dir, explicit string) string {
	if explicit != "" || dir == "" {
		return explicit
	}

	// Release nudge files conventionally live at repository root while the
	// module configuration directory is commonly nested under l3/ or ci/.
	if _, err := os.Stat(NudgeFile); err == nil {
		return NudgeFile
	}
	return resolveOptional(dir, "", NudgeFile)
}

func resolveOptional(dir, explicit, name string) string {
	if explicit != "" || dir == "" {
		return explicit
	}

	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}
