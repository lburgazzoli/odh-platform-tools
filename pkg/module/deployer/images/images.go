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

// Package images resolves requested image sources from YAML and the environment.
package images

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/lburgazzoli/odh-platform-tools/pkg/module/api"
	toolApi "github.com/lburgazzoli/odh-platform-tools/pkg/module/api/v1alpha1"
	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
	"github.com/lburgazzoli/odh-platform-tools/pkg/util/config"
	"sigs.k8s.io/yaml"
)

// Load resolves requested names case-sensitively. Environment values override the
// optional YAML file, and explicitly empty environment values mask file values.
// The result contains only nonempty values.
func Load(path string, keys []string) (map[string]string, error) {
	return load(path, keys, nil)
}

func load(path string, keys []string, defaults map[string]string) (map[string]string, error) {
	fileValues := make(map[string]string, len(defaults))
	maps.Copy(fileValues, defaults)

	var file api.RelatedImagesConfig
	if path != "" {
		if err := config.LoadFromPath(path, &file); err != nil {
			return nil, imageFileFailure(path, err)
		}
	}
	for _, entry := range file.RelatedImages {
		fileValues[entry.Name] = entry.Value
	}

	return resolveSources(fileValues, keys), nil
}

// ValidateNudgeCoverage verifies that every human-maintained related-image
// name has a nonempty value in the automatically maintained nudge map. Extra
// nudge entries are allowed because a release nudge file can cover multiple
// modules.
func ValidateNudgeCoverage(nudgePath, relatedImagesPath string) error {
	nudgeData, err := os.ReadFile(nudgePath)
	if err != nil {
		return imageFileFailure(nudgePath, err)
	}
	var nudge map[string]string
	if err := yaml.Unmarshal(nudgeData, &nudge); err != nil {
		return imageFileFailure(nudgePath, err)
	}

	var related api.RelatedImagesConfig
	if err := config.LoadFromPath(relatedImagesPath, &related); err != nil {
		return imageFileFailure(relatedImagesPath, err)
	}

	seen := make(map[string]struct{}, len(related.RelatedImages))
	missing := make([]string, 0)
	for _, entry := range related.RelatedImages {
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			return moduleerrors.New(moduleerrors.ErrImageSource,
				"related images file "+relatedImagesPath+" contains an empty image name")
		}
		if _, found := seen[name]; found {
			return moduleerrors.New(moduleerrors.ErrImageSource,
				fmt.Sprintf("related images file %s contains duplicate image name %q", relatedImagesPath, name))
		}
		seen[name] = struct{}{}

		if strings.TrimSpace(nudge[name]) == "" {
			missing = append(missing, name)
		}
	}

	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return moduleerrors.New(moduleerrors.ErrImageSource,
		fmt.Sprintf("related images missing from nudge file %s: %s", nudgePath, strings.Join(missing, ", ")))
}

// Snapshot resolves related images and tokens in both controller image fields.
// Only RelatedImages controls which values are injected as environment variables.
func Snapshot(path string, definition toolApi.PlatformModuleDefinition) (map[string]string, error) {
	return load(path, snapshotKeys(definition), definition.Spec.Deploy.ImageValues)
}

// snapshotKeys collects the names a snapshot resolves: the definition's
// related images plus both controller image tokens.
func snapshotKeys(definition toolApi.PlatformModuleDefinition) []string {
	keys := make([]string, 0, len(definition.Spec.RelatedImages)+2)
	keys = append(keys, definition.Spec.RelatedImages...)

	if container := definition.Spec.Controller.Deployment.Container; container != nil {
		if key, ok := ImageSourceKey(container.Image); ok {
			keys = append(keys, key)
		}
	}
	if init := definition.Spec.Controller.Deployment.InitContainer; init != nil {
		if key, ok := ImageSourceKey(init.Image); ok {
			keys = append(keys, key)
		}
	}

	return keys
}

// imageFileFailure classifies an unreadable related images file.
func imageFileFailure(path string, err error) error {
	return moduleerrors.New(
		moduleerrors.ErrImageSource,
		"invalid related images file "+path,
		moduleerrors.WithCause(err),
	)
}

// resolveSources merges file values with environment precedence.
func resolveSources(fileValues map[string]string, keys []string) map[string]string {
	values := make(map[string]string, len(keys))
	for _, key := range keys {
		value, present := os.LookupEnv(key)
		if !present {
			value = fileValues[key]
		}

		if value != "" {
			values[key] = value
		}
	}

	return values
}

var imageTokenPattern = regexp.MustCompile(`^\{\{([A-Za-z_][A-Za-z0-9_]*)\}\}$`)

// ImageSourceKey extracts a portable variable name from a whole {{NAME}} token.
func ImageSourceKey(image string) (string, bool) {
	match := imageTokenPattern.FindStringSubmatch(image)
	if match == nil {
		return "", false
	}

	return match[1], true
}

// ResolveImage expands a whole {{NAME}} token once; other values stay literal.
// Missing or empty sources return an empty string.
func ResolveImage(image string, values map[string]string) string {
	key, ok := ImageSourceKey(image)
	if !ok {
		return image
	}

	return values[key]
}
