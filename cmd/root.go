package cmd

import (
	"os"

	"github.com/duynhlab/gh-patcher/internal/app"
	"github.com/duynhlab/gh-patcher/internal/worker"
	"github.com/duynhlab/gh-patcher/pkg/logger/log"
	"github.com/spf13/cobra"
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use: "gh-patcher",
	Run: func(cmd *cobra.Command, args []string) {
		app.Invoke(worker.Start).Run()
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	defer log.Infod()("execution time")
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
