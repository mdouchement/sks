package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mdouchement/sks/internal"
	"github.com/mdouchement/sks/internal/sync"
	"github.com/spf13/cobra"
)

const ConfigName = "sks.yml"

type flags struct {
	configPath string
	dryRun     bool
	verbose    bool
	timeout    time.Duration
}

func New() *cobra.Command {
	f := &flags{}
	root := &cobra.Command{
		Use:           "sks",
		Short:         "Synchronize local folders with remote git repositories",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       internal.Version(),
	}
	root.PersistentFlags().StringVarP(&f.configPath, "config", "c", defaultConfigPath(), "path to sks.yml")
	root.PersistentFlags().BoolVar(&f.dryRun, "dry-run", false, "show actions without changing files")
	root.PersistentFlags().BoolVarP(&f.verbose, "verbose", "v", false, "print every file written or deleted")
	root.PersistentFlags().DurationVar(&f.timeout, "timeout", 60*time.Second, "per-command git timeout (negative disables)")

	root.AddCommand(&cobra.Command{
		Use:   "sync",
		Short: "Sync pinned revisions into destinations",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, f, false)
		},
	})
	root.AddCommand(&cobra.Command{
		Use:   "update",
		Short: "Resolve latest revisions, sync, then update the sum",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, f, true)
		},
	})
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Version for sks",
		Args:  cobra.NoArgs,
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Println(root.Version)
		},
	})

	return root
}

func run(cmd *cobra.Command, f *flags, update bool) error {
	cfgPath := f.configPath

	return sync.Run(cmd.Context(), sync.Options{
		ConfigPath: cfgPath,
		Update:     update,
		DryRun:     f.dryRun,
		Verbose:    f.verbose,
		Timeout:    f.timeout,
		Stdout:     cmd.OutOrStdout(),
		Stderr:     cmd.ErrOrStderr(),
	})
}

func defaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}

	return filepath.Join(dir, "sks", ConfigName)
}
