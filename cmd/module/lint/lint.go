// Package lint provides the module lint command and reports.
package lint

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	toolApi "github.com/lburgazzoli/odh-platform-tools/pkg/module/api/v1alpha1"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/configdir"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/deployer/images"
	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/linter"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/linter/checks"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/loader"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/renderer"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/source"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/source/git"
	"github.com/lburgazzoli/odh-platform-tools/pkg/util/exit"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Process exit statuses.
const (
	ExitSuccess = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// DefaultTimeout is the overall lint budget unless overridden.
const DefaultTimeout = 5 * time.Minute

// Run is the command's local lint action.
type Run func(ctx context.Context, options linter.Options) (linter.Result, error)

// Action composes local loading, rendering, and the default manifest
// checks, and runs one lint pass. The render boundary carries the
// invocation's acquisition resolver, so a definition authoring a
// self-contained manifest locator — a portable remote-generated
// document, for example — acquires its tree instead of failing on a
// literal local path.
func Action(ctx context.Context, options linter.Options) (linter.Result, error) {
	resolver := source.NewResolver(source.WithGitTree(git.TreeFunc()))
	action := linter.NewAction(
		linter.DefinitionLoad(loader.LoadFromPath),
		func(ctx context.Context, definition toolApi.PlatformModuleDefinition, file string, opts ...renderer.RenderOption) ([]unstructured.Unstructured, error) {
			return renderer.Render(ctx, definition, file, append(opts, renderer.WithSourceResolver(resolver))...)
		},
		checks.Default(),
	)

	result, err := action.Run(ctx, options)
	if err != nil {
		return result, moduleerrors.WrapStage("run the lint pass", err)
	}

	return result, nil
}

// Classified execution failure categories of one lint invocation.
const (
	FailureCancelled      = "cancelled"
	FailureInvalidOptions = "invalid-options"
	FailureSourceInput    = "source-input"
	FailureImageSource    = "image-source"
	FailureAcquisition    = "acquisition"
	FailureDefinition     = "definition"
	FailureRender         = "render"
)

// classify handles execution errors; findings use Result.HasErrors.
// Cancellation and deadline identity takes precedence over the input,
// source, and backend categories.
func classify(err error) (string, int) {
	switch {
	case err == nil:
		return "", ExitSuccess
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return FailureCancelled, ExitFailure
	case errors.Is(err, moduleerrors.ErrInvalidLintOptions):
		return FailureInvalidOptions, ExitUsage
	case errors.Is(err, moduleerrors.ErrInvalidSourceInput):
		return FailureSourceInput, ExitUsage
	case errors.Is(err, moduleerrors.ErrImageSource):
		return FailureImageSource, ExitUsage
	case errors.Is(err, moduleerrors.ErrSourceAcquisition):
		return FailureAcquisition, ExitFailure
	case errors.Is(err, moduleerrors.ErrInvalidDefinition):
		return FailureDefinition, ExitUsage
	default:
		return FailureRender, ExitFailure
	}
}

// lintOptions holds the parsed `module lint` flag values of one
// execution.
type lintOptions struct {
	config            string
	nudgeFile         string
	relatedImagesFile string
	format            outputFormat
	timeout           time.Duration
	configDir         string
}

// NewLintCommand binds flags to the supplied actions and formats their result.
func NewLintCommand(run Run) *cobra.Command {
	options := lintOptions{
		format:  FormatText,
		timeout: DefaultTimeout,
	}

	command := &cobra.Command{
		Use:           "lint",
		Short:         "Lint one module definition and its rendered manifests",
		Long:          "Render and lint the module described by a local definition file.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			return options.execute(command, run)
		},
	}

	flags := command.Flags()
	flags.StringVar(&options.config, "config", "",
		"local module definition file (required unless --config-dir is used)")
	flags.StringVar(&options.configDir, "config-dir", "",
		"directory containing conventional module.yaml, instance.yaml, and related-images.yaml files; root release-nudge.yaml is discovered when present")
	flags.StringVar(&options.nudgeFile, "nudge-file", "",
		"automatically maintained nudge YAML; checked with --related-images-file when both are provided")
	flags.StringVar(&options.relatedImagesFile, "related-images-file", "",
		"human-maintained related-images YAML; checked with --nudge-file when both are provided")
	flags.Var(&options.format, "output",
		"report format: text or json (default text)")
	flags.DurationVar(&options.timeout, "timeout", DefaultTimeout,
		"overall invocation budget, including acquisition, and rendering; positive, and shortened by any earlier caller deadline")

	return command
}

func (o lintOptions) execute(command *cobra.Command, run Run) error {
	resolved := configdir.Resolve(o.configDir, o.config, "", o.relatedImagesFile, o.nudgeFile, "")
	o.config = resolved.DefinitionFile
	o.relatedImagesFile = resolved.RelatedImagesFile
	o.nudgeFile = resolved.NudgeFile

	if o.timeout <= 0 {
		return moduleerrors.New(
			moduleerrors.ErrInvalidLintOptions,
			fmt.Sprintf("invalid lint options: --timeout must be positive, got %s", o.timeout),
		)
	}

	if o.config == "" {
		return moduleerrors.New(moduleerrors.ErrInvalidLintOptions,
			"invalid lint options: --config or --config-dir is required")
	}

	identity := source.SafeDisplay(o.config)
	var result linter.Result
	var err error
	switch {
	case o.nudgeFile != "" && o.relatedImagesFile != "":
		err = images.ValidateNudgeCoverage(o.nudgeFile, o.relatedImagesFile)
	case o.nudgeFile != "":
		_, _ = fmt.Fprintf(command.ErrOrStderr(),
			"module lint %s: related-image checking skipped: --related-images-file was not provided\n", identity)
	case o.relatedImagesFile != "":
		_, _ = fmt.Fprintf(command.ErrOrStderr(),
			"module lint %s: related-image checking skipped: --nudge-file was not provided\n", identity)
	}
	if err == nil {
		if source.IsURI(o.config) {
			err = moduleerrors.New(moduleerrors.ErrInvalidLintOptions, "--config requires a local definition file")
		} else {
			result, err = run(command.Context(), linter.Options{DefinitionFile: o.config, Timeout: o.timeout})
		}
	}

	category, code := classify(err)

	var failure *Failure
	if err != nil {
		failure = &Failure{Category: category, Message: err.Error()}
	}

	report := newReport(identity, result, failure)

	// Preserve the action error if writing its report also fails.
	if writeErr := writeReport(command.OutOrStdout(), o.format.String(), report); writeErr != nil {
		return &exit.Error{
			Code: ExitFailure,
			Err:  errors.Join(err, fmt.Errorf("write report: %w", writeErr)),
		}
	}

	// Execution failures are also summarized on stderr; findings are
	// report content only.
	if failure != nil {
		if _, writeErr := fmt.Fprintf(command.ErrOrStderr(), "module lint %s: %s: %s\n",
			identity, category, err); writeErr != nil {
			return &exit.Error{
				Code: ExitFailure,
				Err:  errors.Join(err, fmt.Errorf("write failure summary: %w", writeErr)),
			}
		}
	}

	if code == ExitSuccess && result.HasErrors() {
		code = ExitFailure
	}

	if code == ExitSuccess {
		return nil
	}

	return &exit.Error{Code: code, Err: err}
}
