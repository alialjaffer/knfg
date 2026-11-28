# knfg

Kubeconfigs as named stores. Load a kubeconfig once, give it a name, then switch
kubectl between clusters with one command.

```sh
knfg load ~/.kube/gke-prod.yaml -n GKE1-prod   # register it, asks about extra contexts
knfg GKE1-prod                                 # every kubectl call in this shell now uses it
knfg GKE1-prod:apps                            # pick a context inside a store
knfg                                           # list stores, * marks the active one
```

Everything lands in `~/.config/knfg/`: your source kubeconfigs are copied to
`stores/<name>/config` and merged into one generated `knfg.yaml`. Point `KUBECONFIG`
at that file and kubectl, k9s, helm, and anything else that reads kubeconfig follow.
Switching rewrites one line, so new shells inherit the choice.

```sh
knfg init      # prints the export line and completion setup
knfg upgrade   # brew upgrade under Homebrew, verified download otherwise
```

Design: [docs/superpowers/specs/2026-11-28-knfg-design.md](docs/superpowers/specs/2026-11-28-knfg-design.md).

## Install

```sh
brew install alialjaffer/tap/knfg
```

## Build

```sh
make build     # vet, test, then bin/knfg
make install   # symlink into ~/.local/bin plus completions
```
