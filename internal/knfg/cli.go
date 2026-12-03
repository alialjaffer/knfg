package knfg

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var version = "dev"

var reservedNames = map[string]bool{
	"completion": true,
	"current":    true,
	"help":       true,
	"init":       true,
	"load":       true,
	"ls":         true,
	"ns":         true,
	"pick":       true,
	"refresh":    true,
	"rename":     true,
	"rm":         true,
	"skill":      true,
	"upgrade":    true,
	"version":    true,
}

type app struct {
	root  string
	out   io.Writer
	err   io.Writer
	in    io.Reader
	isTTY bool
	ttyIn bool
}

// Main runs the CLI and returns the process exit code.
func Main() int {
	a := &app{
		root:  configRoot(),
		out:   os.Stdout,
		err:   os.Stderr,
		in:    os.Stdin,
		isTTY: isTTY(os.Stdout),
		ttyIn: isTTY(os.Stdin),
	}
	if err := newRootCmd(a).Execute(); err != nil {
		fmt.Fprintln(a.err, err)
		return 1
	}
	return 0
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

// isTTY asks the tty driver, rather than checking for a character device:
// /dev/null is a character device too, and counting it as a terminal made
// `knfg load < /dev/null` print a prompt and then fail on EOF.
func isTTY(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

func newRootCmd(a *app) *cobra.Command {
	var (
		lsAll   bool
		lsJSON  bool
		lsWide  bool
		lsAllC  bool
		lsJSONC bool
		lsWideC bool
	)
	root := &cobra.Command{
		Use:           "knfg [store[:context]]",
		Short:         "Manage kubeconfigs as named stores",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			stores, err := listStores(a.root)
			if err != nil {
				return err
			}
			warnKubeconfig(a.err, mergedPath(a.root))
			if len(args) == 0 {
				return a.runLs(stores, nil, lsAll, lsJSON, lsWide)
			}
			t, err := resolve(stores, activeContext(a.root), args[0])
			if err != nil {
				return err
			}
			active, err := rebuild(a.root, t.Name)
			if err != nil {
				return err
			}
			if active != t.Name {
				return fmt.Errorf("could not activate %s", t.Name)
			}
			fmt.Fprintf(a.out, "now active: %s\n", t.Name)
			return nil
		},
	}
	root.Flags().BoolVar(&lsAll, "all", false, "list every context")
	root.ValidArgsFunction = completeStores(a.root)
	root.Flags().BoolVar(&lsJSON, "json", false, "print JSON")
	root.Flags().BoolVar(&lsWide, "wide", false, "do not truncate context names")

	lsCmd := &cobra.Command{
		Use:   "ls [store...]",
		Short: "List stores, marking the active one",
		Args:  cobra.ArbitraryArgs,
		RunE: func(_ *cobra.Command, args []string) error {
			stores, err := listStores(a.root)
			if err != nil {
				return err
			}
			warnKubeconfig(a.err, mergedPath(a.root))
			return a.runLs(stores, args, lsAllC, lsJSONC, lsWideC)
		},
	}
	lsCmd.ValidArgsFunction = completeStoreNames(a.root)
	lsCmd.Flags().BoolVar(&lsAllC, "all", false, "list every context")
	lsCmd.Flags().BoolVar(&lsJSONC, "json", false, "print JSON")
	lsCmd.Flags().BoolVar(&lsWideC, "wide", false, "do not truncate context names")
	root.AddCommand(lsCmd)
	root.SetVersionTemplate("knfg version {{.Version}}\n")
	root.SetOut(a.out)
	root.SetErr(a.err)
	var (
		loadName    string
		loadAll     bool
		loadContext string
		loadForce   bool
		loadYes     bool
	)
	loadCmd := &cobra.Command{
		Use:   "load <file|dir>...",
		Short: "Register kubeconfigs as named stores",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.runLoad(args, loadOptions{Name: loadName, All: loadAll, Context: loadContext, Force: loadForce, Yes: loadYes})
		},
	}
	loadCmd.Flags().StringVarP(&loadName, "name", "n", "", "store name (default: file basename)")
	loadCmd.Flags().BoolVar(&loadAll, "all", false, "import every context in the file")
	loadCmd.Flags().StringVar(&loadContext, "context", "", "import only this context")
	loadCmd.Flags().BoolVarP(&loadForce, "force", "f", false, "replace an existing store")
	loadCmd.Flags().BoolVarP(&loadYes, "yes", "y", false, "import every context and replace existing stores")
	root.AddCommand(loadCmd)

	var rmYes bool
	rmCmd := &cobra.Command{
		Use:   "rm <store>",
		Short: "Remove a store",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.runRm(args[0], rmYes)
		},
	}
	rmCmd.Flags().BoolVarP(&rmYes, "yes", "y", false, "skip the confirmation")
	rmCmd.ValidArgsFunction = completeStoreNames(a.root)
	root.AddCommand(rmCmd)

	renameCmd := &cobra.Command{
		Use:   "rename <old> <new>",
		Short: "Rename a store",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.runRename(args[0], args[1])
		},
	}
	renameArgs := completeStoreNames(a.root)
	renameCmd.ValidArgsFunction = func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return renameArgs(cmd, args, toComplete)
	}
	root.AddCommand(renameCmd)

	var currentLong bool
	currentCmd := &cobra.Command{
		Use:   "current",
		Short: "Print the active context",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			active := activeContext(a.root)
			if active == "" {
				return fmt.Errorf("no active context")
			}
			if !currentLong {
				fmt.Fprintln(a.out, active)
				return nil
			}
			stores, err := listStores(a.root)
			if err != nil {
				return err
			}
			s, ctx, ok := activeTarget(stores, active)
			if !ok {
				fmt.Fprintln(a.out, active)
				return nil
			}
			cfg, err := readStoreConfig(s)
			if err != nil {
				return err
			}
			id := identOf(cfg, ctx)
			parts := []string{active}
			if id.Who != "" {
				parts = append(parts, id.Who)
			}
			if id.Role != "" {
				parts = append(parts, id.Role)
			}
			fmt.Fprintln(a.out, strings.Join(parts, "\t"))
			return nil
		},
	}
	currentCmd.Flags().BoolVarP(&currentLong, "long", "l", false, "also print the identity and role")
	root.AddCommand(currentCmd)

	var nsClear bool
	nsCmd := &cobra.Command{
		Use:   "ns [namespace]",
		Short: "Show or set the namespace of the active context",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			ns := ""
			if len(args) > 0 {
				ns = args[0]
			}
			return a.runNs(ns, nsClear)
		},
	}
	nsCmd.Flags().BoolVar(&nsClear, "clear", false, "remove the namespace override")
	root.AddCommand(nsCmd)

	root.AddCommand(&cobra.Command{
		Use:   "refresh [store...]",
		Short: "Re-import stores from their source files",
		RunE: func(_ *cobra.Command, args []string) error {
			return a.runRefresh(args)
		},
	})

	root.AddCommand(&cobra.Command{
		Use:   "pick",
		Short: "Choose a context from a numbered list",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return a.runPick()
		},
	})

	var upgradeYes bool
	upgradeCmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade to the latest release",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			if resolved, err := filepath.EvalSymlinks(exe); err == nil {
				exe = resolved
			}
			return a.runUpgrade(upgradeYes, version, exe)
		},
	}
	upgradeCmd.Flags().BoolVarP(&upgradeYes, "yes", "y", false, "upgrade without prompting")
	root.AddCommand(upgradeCmd)

	root.AddCommand(&cobra.Command{
		Use:   "init",
		Short: "Create the config directory and print the shell setup",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return runInit(a)
		},
	})

	root.AddCommand(&cobra.Command{
		Use:   "skill",
		Short: "Print the agent skill as markdown",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return runSkill(a.out, a.err)
		},
	})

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
