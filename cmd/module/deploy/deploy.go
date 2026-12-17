// Package deploy provides the module deploy command and reports.
package deploy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"k8s.io/cli-runtime/pkg/genericclioptions"

	"github.com/lburgazzoli/odh-platform-tools/pkg/module/configdir"
	deployer "github.com/lburgazzoli/odh-platform-tools/pkg/module/deployer"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/deployer/cluster"
	moduleerrors "github.com/lburgazzoli/odh-platform-tools/pkg/module/errors"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/source"
	"github.com/lburgazzoli/odh-platform-tools/pkg/module/source/git"
	"github.com/lburgazzoli/odh-platform-tools/pkg/util/exit"
)

// Process exit statuses.
const (
	ExitSuccess = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// Default flag values: the overall invocation budget and the shared
// rollout-wait budget.
const (
	DefaultTimeout     = 5 * time.Minute
	DefaultWaitTimeout = 30 * time.Second
)

// Run is the command's deployment action.
type Run func(
	ctx context.Context,
	getter genericclioptions.RESTClientGetter,
	options deployer.Options,
) (deployer.Result, error)

// Action validates settings, prepares the effective input, connects
// using the standard getter, and runs a fresh deployer. The overall
// timeout covers preparation and connection setup too: one budget,
// no fresh one after preparation.
func Action(
	ctx context.Context,
	getter genericclioptions.RESTClientGetter,
	options deployer.Options,
) (deployer.Result, error) {
	if err := ctx.Err(); err != nil {
		return deployer.Result{}, err
	}

	if err := options.ValidateSettings(); err != nil {
		return deployer.Result{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, options.Timeout)
	defer cancel()

	if options.SourceResolver == nil {
		options.SourceResolver = source.NewResolver(source.WithGitTree(git.TreeFunc()))
	}

	connection, err := cluster.Connect(ctx, getter)
	if err != nil {
		return deployer.Result{}, moduleerrors.WrapStage("connect to the cluster", err)
	}

	service := deployer.New(
		options,
		deployer.WithClient(connection.Client()),
	)

	result, err := service.Apply(ctx)
	if err != nil {
		// The partial result stays: attempted and completed stages
		// drive the failure report even when the pass fails.
		return result, moduleerrors.WrapStage("run the deploy pass", err)
	}

	return result, nil
}

// Classified execution failure categories of one deploy invocation.
const (
	FailureCancelled      = "cancelled"
	FailureInvalidOptions = "invalid-options"
	FailureDefinition     = "definition"
	FailureInstance       = "instance"
	FailureImageFile      = "image-file"
	FailureSourceInput    = "source-input"
	FailureSourceAccess   = "source-access"
	FailureRuntime        = "runtime"
)

// Cancellation takes precedence over usage and runtime failure categories.
func classify(err error) (string, int) {
	switch {
	case err == nil:
		return "", ExitSuccess
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return FailureCancelled, ExitFailure
	case errors.Is(err, moduleerrors.ErrInvalidDeployOptions):
		return FailureInvalidOptions, ExitUsage
	case errors.Is(err, moduleerrors.ErrInvalidDefinition):
		return FailureDefinition, ExitUsage
	case errors.Is(err, moduleerrors.ErrInvalidInstance):
		return FailureInstance, ExitUsage
	case errors.Is(err, moduleerrors.ErrInvalidSourceInput),
		errors.Is(err, moduleerrors.ErrSourceMetadataMissing):
		return FailureSourceInput, ExitUsage
	case errors.Is(err, moduleerrors.ErrSourceAcquisition):
		return FailureSourceAccess, ExitFailure
	case errors.Is(err, moduleerrors.ErrImageSource):
		return FailureImageFile, ExitUsage
	default:
		return FailureRuntime, ExitFailure
	}
}

// deployOptions holds the parsed `module deploy` flag values of one
// execution.
type deployOptions struct {
	config              string
	module              string
	instance            string
	platformVersion     string
	nudgeFile           string
	relatedImagesFile   string
	dependenciesFile    string
	monitoringNamespace string
	platformType        string
	fieldManager        string
	timeout             time.Duration
	wait                bool
	waitTimeout         time.Duration
	format              outputFormat
	configDir           string
}

// NewDeployCommand binds flags to the supplied action and formats its result.
func NewDeployCommand(action Run, getter genericclioptions.RESTClientGetter) *cobra.Command {
	options := deployOptions{
		format:      FormatText,
		timeout:     DefaultTimeout,
		waitTimeout: DefaultWaitTimeout,
	}

	command := &cobra.Command{
		Use:           "deploy",
		Short:         "Install one module definition and its controller package",
		Long:          "Render a local module definition in the target namespace and apply its controller package.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			return options.execute(command, action, getter)
		},
	}

	flags := command.Flags()
	flags.StringVar(&options.config, "config", "",
		"local module definition file (required unless --config-dir is used)")
	flags.StringVar(&options.module, "module", "",
		"alias for --config")
	flags.StringVar(&options.instance, "instance", "",
		"local module instance file; with --config-dir defaults to instance.yaml when present")
	flags.StringVar(&options.configDir, "config-dir", "",
		"directory containing conventional module.yaml, instance.yaml, related-images.yaml, and dependencies.yaml files; root release-nudge.yaml is discovered when present")
	flags.StringVar(&options.platformVersion, "platform-version", "",
		"platform version override (required when absent from the definition)")
	flags.StringVar(&options.nudgeFile, "nudge-file", "",
		"raw nudge YAML; resolves names from --related-images-file before injection")
	flags.StringVar(&options.relatedImagesFile, "related-images-file", "",
		"YAML file of related image names or values; defaults to definition names with --nudge-file")
	flags.StringVar(&options.dependenciesFile, "dependencies-file", "",
		"YAML file of prerequisite resources to apply before the module package")
	flags.StringVar(&options.monitoringNamespace, "monitoring-namespace", "",
		"monitoring namespace injected as MONITORING_NAMESPACE")
	flags.StringVar(&options.platformType, "platform-type", "",
		"platform identity injected as ODH_MODULE_OPERATOR_PLATFORM_TYPE (default: OpenDataHub)")
	flags.StringVar(&options.fieldManager, "field-manager", deployer.DefaultFieldManager,
		"server-side-apply field manager for the definition and ordinary payload writes; a nonempty Kubernetes label value of at most 63 characters")
	flags.DurationVar(&options.timeout, "timeout", DefaultTimeout,
		"overall invocation budget covering input preparation, connection, and the deploy; a longer --wait-timeout is capped by the remaining overall time (first deadline wins)")
	flags.BoolVar(&options.wait, "wait", false,
		"wait for the module controller Deployment rollout after the apply")
	flags.DurationVar(&options.waitTimeout, "wait-timeout", DefaultWaitTimeout,
		"shared rollout wait budget when --wait is enabled; positive, and never extending the remaining --timeout")
	flags.Var(&options.format, "output",
		"report format: text or json (default text)")

	return command
}

func (o deployOptions) execute(
	command *cobra.Command,
	action Run,
	getter genericclioptions.RESTClientGetter,
) error {
	var result deployer.Result

	var err error
	if o.config != "" && o.module != "" && o.config != o.module {
		err = moduleerrors.New(moduleerrors.ErrInvalidDeployOptions,
			"invalid deploy options: --config and --module identify different files")
	} else {
		if o.config == "" {
			o.config = o.module
		}
		paths := configdir.Resolve(o.configDir, o.config, o.instance, o.relatedImagesFile, o.nudgeFile, o.dependenciesFile)
		o.config = paths.DefinitionFile
		o.instance = paths.InstanceFile
		o.relatedImagesFile = paths.RelatedImagesFile
		o.nudgeFile = paths.NudgeFile
		o.dependenciesFile = paths.DependenciesFile
	}

	identity := o.config
	if source.IsURI(identity) {
		identity = source.SafeDisplay(identity)
	}

	// An empty flag is explicit invalid input; the Go API treats empty as default.
	if err == nil {
		if o.config == "" {
			err = moduleerrors.New(moduleerrors.ErrInvalidDeployOptions,
				"invalid deploy options: --config or --config-dir is required")
		} else if o.fieldManager == "" {
			err = moduleerrors.New(
				moduleerrors.ErrInvalidDeployOptions,
				"invalid deploy options: FieldManager must not be empty",
			)
		} else if o.config == "" || source.IsURI(o.config) {
			err = moduleerrors.New(moduleerrors.ErrInvalidDeployOptions, "--config requires a local definition file")
		} else if namespace, overridden, namespaceErr := cluster.ResolveNamespaceSelection(getter); namespaceErr != nil {
			err = namespaceErr
		} else {
			options := o.deployerOptions()
			if overridden {
				options.Namespace = namespace
			} else {
				options.ContextNamespace = namespace
			}
			result, err = action(command.Context(), getter, options)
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

	// Execution failures are also summarized on stderr.
	if failure != nil {
		if _, writeErr := fmt.Fprintf(command.ErrOrStderr(), "module deploy %s: %s: %s\n",
			identity, category, err); writeErr != nil {
			return &exit.Error{
				Code: ExitFailure,
				Err:  errors.Join(err, fmt.Errorf("write failure summary: %w", writeErr)),
			}
		}
	}

	if code == ExitSuccess {
		return nil
	}

	return &exit.Error{Code: code, Err: err}
}

func (o deployOptions) deployerOptions() deployer.Options {
	return deployer.Options{
		DefinitionFile:      o.config,
		InstanceFile:        o.instance,
		NudgeFile:           o.nudgeFile,
		RelatedImagesFile:   o.relatedImagesFile,
		DependenciesFile:    o.dependenciesFile,
		MonitoringNamespace: o.monitoringNamespace,
		PlatformType:        o.platformType,
		PlatformVersion:     o.platformVersion,
		FieldManager:        o.fieldManager,
		Timeout:             o.timeout,
		Wait:                o.wait,
		WaitTimeout:         o.waitTimeout,
	}
}
