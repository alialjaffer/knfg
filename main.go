package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var version = "dev"

type app struct {
	root  string
	out   io.Writer
	err   io.Writer
	in    io.Reader
	isTTY bool
}

func main() {
	a := &app{root: configRoot(), out: os.Stdout, err: os.Stderr, in: os.Stdin, isTTY: isTTY(os.Stdout)}
	if err := newRootCmd(a).Execute(); err != nil {
		fmt.Fprintln(a.err, err)
		os.Exit(1)
	}
}

// configRoot avoids os.UserConfigDir, which on darwin returns
// ~/Library/Application Support rather than ~/.config.
func configRoot() string {
	if v := os.Getenv("KNFG_CONFIG_HOME"); v != "" {
		return v
	}
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, "knfg")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "knfg")
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func newRootCmd(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:           "knfg",
		Short:         "Manage kubeconfigs as named stores",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate("knfg version {{.Version}}\n")
	root.SetOut(a.out)
	root.SetErr(a.err)
	var (
		loadName    string
		loadAll     bool
		loadContext string
		loadForce   bool
	)
	loadCmd := &cobra.Command{
		Use:   "load <kubeconfig>",
		Short: "Register a kubeconfig as a named store",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.runLoad(args[0], loadOptions{Name: loadName, All: loadAll, Context: loadContext, Force: loadForce})
		},
	}
	loadCmd.Flags().StringVarP(&loadName, "name", "n", "", "store name (default: file basename)")
	loadCmd.Flags().BoolVar(&loadAll, "all", false, "import every context in the file")
	loadCmd.Flags().StringVar(&loadContext, "context", "", "import only this context")
	loadCmd.Flags().BoolVarP(&loadForce, "force", "f", false, "replace an existing store")
	root.AddCommand(loadCmd)

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		Run: func(*cobra.Command, []string) {
			fmt.Fprintf(a.out, "knfg version %s\n", version)
		},
	})
	return root
}
