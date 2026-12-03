package cmd

import (
	"github.com/spf13/cobra"
)

var Root = &cobra.Command{
	Use:               "marauderctl <install|query|start|uninstall|list|update|search|library> [subcommands] [flags]",
	Version:           Version,
	Short:             "The CLI backend for Marauder Launcher",
	SilenceErrors:     true,
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
}
