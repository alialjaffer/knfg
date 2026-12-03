package knfg

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const emptyConfig = `apiVersion: v1
kind: Config
preferences: {}
clusters: []
contexts: []
users: []
`

func runInit(a *app) error {
	if err := os.MkdirAll(storesDir(a.root), 0o700); err != nil {
		return err
	}
	path := mergedPath(a.root)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := writeFileAtomic(path, []byte(emptyConfig)); err != nil {
			return err
		}
	}

	shown := path
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+string(os.PathSeparator)) {
		shown = "$HOME" + strings.TrimPrefix(path, home)
	}
	fmt.Fprintf(a.out, `knfg keeps its state in %s

Add this to your shell profile:

  export KUBECONFIG=%s

Then load a kubeconfig:

  knfg load ~/.kube/config -n <name>

Completion:

  bash:  source <(knfg completion bash)   # needs the bash-completion package
  zsh:   source <(knfg completion zsh)

Agent skill:

  knfg skill > ~/.claude/skills/knfg/SKILL.md

`, a.root, shown)

	warnKubeconfig(a.err, path)
	return nil
}

func warnKubeconfig(w io.Writer, merged string) {
	env := os.Getenv("KUBECONFIG")
	if env == "" {
		return
	}
	want := filepath.Clean(merged)
	for _, p := range filepath.SplitList(env) {
		if filepath.Clean(p) == want {
			return
		}
	}
	fmt.Fprintf(w, "warning: KUBECONFIG points at %s, so kubectl is not reading %s\n", env, merged)
}
