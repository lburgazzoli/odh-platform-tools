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

// Package deployer coordinates Load, Render, Deploy, and optional rollout waiting.
package deployer

import (
	"cmp"
	"context"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	crclient "sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/blang/semver/v4"
	"github.com/operator-framework/api/pkg/lib/version"

	"github.com/opendatahub-io/odh-platform-utilities/framework/api"

	toolApi "github.com/lburgazzoli/odh-platform-tools/pkg/module/api/v1alpha1"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/deployer/adapt"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/deployer/images"
	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/loader"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/renderer"
	"github.com/lburgazzoli/odh-platform-tools/pkg/util/retry"
)

// Deployer holds one invocation's state and is not safe for concurrent use.
type Deployer struct {
	options Options
	client  crclient.Client

	definition *toolApi.PlatformModuleDefinition
	instance   *unstructured.Unstructured
	images     map[string]string
	release    api.Release

	resources    []unstructured.Unstructured
	dependencies []unstructured.Unstructured

	owner   *toolApi.PlatformModuleDefinition
	applied bool

	payloadRetryOptions retry.Options
	waitCompleted       bool
	waitTargets         []types.NamespacedName
}

// New applies options in order and resolves defaults. The supplied client is
// used unchanged; cluster access begins in Deploy.
func New(opts ...DeployerOption) *Deployer {
	resolved := Options{}
	for _, opt := range opts {
		if opt != nil {
			opt.ApplyTo(&resolved)
		}
	}

	// Resolve defaults once; leave invalid values for validation.
	if resolved.PlatformType == "" {
		resolved.PlatformType = DefaultPlatformType
	}
	if resolved.FieldManager == "" {
		resolved.FieldManager = DefaultFieldManager
	}
	if resolved.WaitTimeout == 0 {
		resolved.WaitTimeout = DefaultWaitTimeout
	}
	if resolved.WaitPollInterval == 0 {
		resolved.WaitPollInterval = DefaultWaitPollInterval
	}

	return &Deployer{
		options:             resolved,
		client:              resolved.Client,
		payloadRetryOptions: defaultPayloadRetryOptions(),
	}
}

// load reads the definition and resolves image sources locally.
func (r *Deployer) load(ctx context.Context) error {
	definition, err := loader.LoadFromPath(ctx, r.options.DefinitionFile)
	if err != nil {
		return err
	}

	defaults := definition.Spec.Deploy
	r.options.Namespace = cmp.Or(r.options.Namespace, defaults.Namespace, r.options.ContextNamespace)
	if r.options.Namespace == "" {
		return moduleerrors.New(moduleerrors.ErrInvalidDeployOptions, "invalid deploy options: Namespace is required")
	}

	platformVersion := cmp.Or(r.options.PlatformVersion, defaults.PlatformVersion)
	if platformVersion == "" {
		return moduleerrors.New(moduleerrors.ErrInvalidDeployOptions, "invalid deploy options: PlatformVersion is required")
	}

	parsed, err := semver.ParseTolerant(platformVersion)
	if err != nil {
		return moduleerrors.New(
			moduleerrors.ErrInvalidDeployOptions,
			"invalid deploy options: parsing platform version: "+err.Error(),
			moduleerrors.WithCause(err),
		)
	}

	var snapshot map[string]string
	if r.options.NudgeFile != "" {
		snapshot, err = images.SnapshotWithNudge(r.options.RelatedImagesFile, r.options.NudgeFile, definition)
	} else {
		snapshot, err = images.Snapshot(r.options.RelatedImagesFile, definition)
	}
	if err != nil {
		return err
	}

	r.release = api.Release{
		Name:    api.ReleasePlatform,
		Version: version.OperatorVersion{Version: parsed},
	}
	r.definition = &definition
	if r.options.InstanceFile != "" {
		r.instance, err = loadInstance(r.options.InstanceFile, &definition)
		if err != nil {
			return err
		}
	}
	r.images = snapshot
	if r.options.DependenciesFile != "" {
		dependencies, err := loadDependencies(r.options.DependenciesFile, definition)
		if err != nil {
			return err
		}
		r.dependencies = dependencies
	}

	return nil
}

// render builds and adapts the payload before any cluster writes.
func (r *Deployer) render(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	env := &adapt.EnvInjector{
		Definition:          r.definition,
		Images:              r.images,
		Namespace:           r.options.Namespace,
		MonitoringNamespace: r.options.MonitoringNamespace,
		PlatformType:        r.options.PlatformType,
	}
	config := &adapt.PlatformConfigInjector{
		Definition:      r.definition,
		Namespace:       r.options.Namespace,
		PlatformVersion: r.release.Version.String(),
	}

	resources, err := renderer.Render(ctx, *r.definition, r.options.DefinitionFile,
		renderer.WithNamespace(r.options.Namespace),
		renderer.WithSourceResolver(r.options.SourceResolver),
		renderer.WithPostRenderer(env.Run),
		renderer.WithPostRenderer(config.Run),
	)

	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	r.resources = append(r.dependencies, resources...)

	return nil
}

// deploy writes a completed settings snapshot only after the payload succeeds.
func (r *Deployer) deploy(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	record, err := r.buildDeploymentRecord()
	if err != nil {
		return moduleerrors.New(moduleerrors.ErrDeployPrepare, recordBuildFailureMessage, moduleerrors.WithCause(err))
	}

	owner, err := r.publishDefinition(ctx)
	if err != nil {
		return err
	}
	r.owner = owner

	if err := r.writeDeploymentRecord(ctx, nil); err != nil {
		return err
	}
	if err := r.applyDependencies(ctx); err != nil {
		return err
	}
	if err := r.applyResources(ctx); err != nil {
		return err
	}
	if err := r.applyInstance(ctx); err != nil {
		return err
	}
	r.applied = true

	return r.writeDeploymentRecord(ctx, record)
}
