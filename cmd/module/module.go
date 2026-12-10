// Package module wires the lint, deploy, generate, mock, test, validate, and undeploy subcommands to their actions.
package module

import (
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"k8s.io/cli-runtime/pkg/genericclioptions"

	"github.com/lburgazzoli/odh-platform-tools/cmd/module/deploy"
	"github.com/lburgazzoli/odh-platform-tools/cmd/module/generate"
	"github.com/lburgazzoli/odh-platform-tools/cmd/module/lint"
	"github.com/lburgazzoli/odh-platform-tools/cmd/module/mock"
	testcli "github.com/lburgazzoli/odh-platform-tools/cmd/module/test"
	"github.com/lburgazzoli/odh-platform-tools/cmd/module/undeploy"
	"github.com/lburgazzoli/odh-platform-tools/cmd/module/validate"
)

// NewModuleCommand wires the standard Kubernetes getter to deploy, mock, test, validate, and undeploy.
func NewModuleCommand(
	lintRun lint.Run,
	deployRun deploy.Run,
	mockRun mock.Run,
	generateRun generate.Run,
	validateRun validate.Run,
	testRun testcli.Run,
	undeployRun undeploy.Run,
	getter genericclioptions.RESTClientGetter,
) *cobra.Command {
	group := &cobra.Command{
		Use:   "module",
		Short: "Manage platform modules",
		Long: "Lint checks a module definition and its rendered manifests offline. " +
			"Deploy installs one module definition and its controller package. " +
			"Generate infers a module definition from local Helm or Kustomize " +
			"manifests. Mock runs a status-only controller for a compatible " +
			"module resource. Validate checks a running module against the " +
			"platform contract, read-only. Test runs the generic module TCK " +
			"with optional owned-instance lifecycle probes. Undeploy tears down " +
			"one module installation.",
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return command.Help()
		},
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	deployCommand := deploy.NewDeployCommand(deployRun, getter)
	mockCommand := mock.NewMockCommand(mockRun, getter)
	testCommand := testcli.NewTestCommand(testRun, getter)

	// Namespace is a deploy/mock/test placement input. The flag object
	// binds to the shared getter's own standard value, so the explicit
	// override, kubeconfig context, and default precedence is
	// unchanged; validate and undeploy never see the flag.
	if namespace := standardNamespaceFlag(getter); namespace != nil {
		deployCommand.Flags().AddFlag(namespace)
		mockCommand.Flags().AddFlag(namespace)
		testCommand.Flags().AddFlag(namespace)
	}

	group.AddCommand(lint.NewLintCommand(lintRun))
	group.AddCommand(deployCommand)
	group.AddCommand(generate.NewGenerateCommand(generateRun))
	group.AddCommand(mockCommand)
	group.AddCommand(testCommand)
	group.AddCommand(validate.NewValidateCommand(validateRun, getter))
	group.AddCommand(undeploy.NewUndeployCommand(undeployRun, getter))

	return group
}

// standardNamespaceFlag derives the standard --namespace/-n flag bound
// to the getter's own value when the getter is the standard
// ConfigFlags, nil otherwise. Registering the derived flag on a
// subcommand shares the getter's value, so parsing the local flag
// updates the standard override the same root-level registration
// would have.
func standardNamespaceFlag(getter genericclioptions.RESTClientGetter) *pflag.Flag {
	flags, ok := getter.(*genericclioptions.ConfigFlags)
	if !ok {
		return nil
	}

	set := pflag.NewFlagSet("kubernetes", pflag.ContinueOnError)
	flags.AddFlags(set)

	return set.Lookup("namespace")
}
