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

## Install

```sh
brew install alialjaffer/tap/knfg
```

## Usage

### Choosing a cluster

```sh
knfg                     # list stores; * marks the active one
knfg ls --all            # every context, not one row per store
knfg ls --json           # for scripts and prompts
knfg ls --wide           # do not truncate long context names
knfg ls config_back      # that store's contexts, one per line
knfg pick                # numbered list, type a number to activate
knfg current             # print just the active context
knfg current --long      # context, identity and role, tab separated
```

```
  aks-prod        devops2-ali-aks-cluster              admin
  ertiqa          214006585663650...9f4bb90b0ba57b3b   system:users
* homelab         admin@k8s-homelab                    admin          ns argocd
  homelab-talos   7 contexts
```

The role column comes from the client certificate's subject, read locally: `system:masters`
shows as `admin`, any other group is shown as it is, and users that authenticate through an
exec plugin or a token show that instead. An organization containing spaces is the company
name a self-signed template filled in, so it shows as `user` rather than pretending to be a
group. No cluster call is made, so the listing works offline and instantly.

Long context names keep six characters at each end around `...`, because the part that tells
two generated names apart is usually the suffix. `--wide` shows them whole.

`knfg <selector>` activates a context. Three spellings, tried in this order:

| Selector | Meaning |
|---|---|
| `GKE1-prod:apps` | the `apps` context inside the `GKE1-prod` store |
| `GKE1-prod` | a single-context store, or that store's remembered context |
| `apps` | any context name that is unique across all stores |

Tab completion follows the same split: an empty line completes commands, a plain prefix
completes store names, and `store:` completes that store's contexts. Every completion is
labelled `store:` or `context:` so a mixed list never leaves you guessing.

`ls` takes store names to narrow it down and always expands their contexts; several names
work at once, and an unknown name is an error with suggestions. `ls --json` emits one object
per store with `name`, `active`, `source`, and a `contexts` array of `name`, `active`,
`namespace`, `server`, `identity`, `role`. In `pick`, type the number to activate, or `q` to
leave without changing anything.

### Loading and upkeep

```sh
knfg load ~/.kube/config -n home                    # one context, no prompt
knfg load ~/.kube/a.yaml ~/.kube/b.yaml             # several files at once
knfg load ~/handover/kubeconfigs                   # every file in a directory
knfg load ~/.kube/all.yaml -n cloud --all           # every context in the file
knfg load ~/.kube/all.yaml -n cloud --context prod  # exactly one
knfg load -f ~/.kube/config -n home                 # replace an existing store
knfg load ~/.kube -y                                # yes to everything: all contexts, replace
knfg refresh                                        # re-import every store from its source
knfg refresh cloud                                  # just one
knfg rename cloud cloud2
knfg rm cloud --yes                                 # -y skips the prompt
```

`rm` asks before removing and refuses outright when it is not on a terminal, so a script
has to pass `--yes`.

A directory load takes every regular file in it and skips the ones that are not
kubeconfigs, warning about each skip and still exiting zero, because a folder of configs
holds other things. A file you name explicitly that is not a kubeconfig is an error.
Store names come from the file basename, so use `-n` when loading a single file.

`-y` says yes to everything a load would ask: every context in each file, and replacing
stores that are already loaded. It prints each replacement with the file it came from.
It is the flag for scripting or for re-reading a directory in one shot.

Exit codes: a directory scan with skipped files exits zero, a file you named that failed
exits one, and a partial load loads what it can, lists what failed, then exits one.

`refresh` re-reads the file each store was loaded from, keeping the contexts you
imported and any namespace you set. Use it after credentials rotate.

Loading a second file that points at the same cluster as an existing store is allowed,
because the same cluster with different credentials is a normal setup. knfg prints a
note naming the other store so an accidental duplicate is visible.

### Namespaces

```sh
knfg ns          # print the active context's namespace
knfg ns apps     # set it; survives switches, refresh, and rebuilds
knfg ns --clear  # drop the override and use the source file's value
```

### Shell setup and upgrade

```sh
knfg init        # create the config dir and print the lines to add to your profile
knfg completion bash   # or zsh; Homebrew installs both
knfg upgrade     # brew upgrade under Homebrew, verified download otherwise
knfg version
```

`knfg init` prints two lines: the `KUBECONFIG` export pointing at knfg's merged file, and
the completion source line. It creates the merged file first, so pasting the export before
your first load does not leave kubectl pointing at nothing. It never edits a profile for
you. Bash completion needs the `bash-completion` package; zsh does not.

## How it works

`~/.config/knfg/knfg.yaml` is the file `KUBECONFIG` points at. It holds every loaded
store with contexts named `<store>` or `<store>:<context>`, and the active context is
just `current-context` in that file, so `kubectl config use-context` agrees with knfg.
The stores directory is the source of truth; the merged file is regenerated from it.

Source kubeconfigs are never modified. Copies live at 0600 in a 0700 directory because
they carry client keys and tokens.

The config root is `~/.config/knfg` unless `KNFG_CONFIG_HOME` or `XDG_CONFIG_HOME` is
set, which is how tests and probe runs avoid the real one.

Design: [docs/superpowers/specs/2026-11-28-knfg-design.md](docs/superpowers/specs/2026-11-28-knfg-design.md).

## Build

```sh
make build     # vet, test, then bin/knfg
make install   # symlink into ~/.local/bin plus completions
```
