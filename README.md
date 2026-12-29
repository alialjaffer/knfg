<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo/dark.png">
    <img src="docs/logo/light.png" alt="knfg" width="660">
  </picture>
</h1>

Kubeconfigs as named stores. Load a kubeconfig once, name it, then change clusters
with one word.

```sh
knfg load ~/.kube/gke-prod.yaml -n gke-prod   # register it
knfg gke-prod                                 # activate it
knfg gke-prod:apps                            # a context inside the store
knfg                                          # list stores, * marks the active one
```

Everything lives in `~/.config/knfg/`. `KUBECONFIG` points at the generated
`knfg.yaml`, so kubectl, k9s, helm and every new shell follow along. Switching rewrites
one line in that file.


![Switch clusters with one word](docs/screenshots/overview.webp)

*The picture uses made-up data.*

## Install

```sh
brew install alialjaffer/tap/knfg
knfg init        # create the config and print the setup lines
```

Add what `init` prints to your shell profile:

```sh
export KUBECONFIG=$HOME/.config/knfg/knfg.yaml
source <(knfg completion zsh)     # bash needs the bash-completion package
```

## Agent skill

`knfg skill` prints a skill file that teaches a coding agent to drive knfg: read state
first, switch, load with the flags that never hang on a prompt, and keep out of the
store files. Install it wherever your agent looks for skills:

```sh
mkdir -p ~/.claude/skills/knfg && knfg skill > ~/.claude/skills/knfg/SKILL.md
mkdir -p ~/.agents/skills/knfg && knfg skill > ~/.agents/skills/knfg/SKILL.md
```

Or hand the job to the agent with this prompt:

> Run `knfg skill` and save the output to `~/.claude/skills/knfg/SKILL.md` (or your own
> skills directory). Use that skill whenever I ask about kubeconfigs, contexts or
> switching clusters.

The skill is embedded from [internal/skill/knfg/SKILL.md](internal/skill/knfg/SKILL.md),
so it always matches the binary.

## Commands

| Command | What it does |
|---|---|
| `knfg [selector]` | Activate a store or context |
| `knfg ls [store...]` | List stores; `--all`, `--json`, `--wide` |
| `knfg load <file\|dir>...` | Register kubeconfigs; `-n`, `--all`, `--context`, `-f`, `-y` |
| `knfg current [-l]` | Print the active context; `-l` adds identity and role |
| `knfg ns [namespace]` | Show or set the active namespace; `--clear` drops it |
| `knfg pick` | Numbered list, type a number to activate |
| `knfg refresh [store...]` | Re-import from source files, after credentials rotate |
| `knfg rename <old> <new>` | Rename a store |
| `knfg rm <store> --yes` | Remove a store |
| `knfg upgrade` | `brew upgrade` under Homebrew, verified download otherwise |
| `knfg skill` | Print the agent skill as markdown |

## Selectors

`knfg <selector>` tries three spellings in order:

| Selector | Meaning |
|---|---|
| `gke-prod:apps` | the `apps` context inside the `gke-prod` store |
| `gke-prod` | a single-context store, or that store's remembered context |
| `apps` | any context name that is unique across all stores |

## Loading

```sh
knfg load ~/.kube/config -n home                    # one context, no prompt
knfg load ~/.kube/a.yaml ~/.kube/b.yaml             # several files
knfg load ~/handover/kubeconfigs                    # every file in a directory
knfg load ~/.kube/all.yaml -n cloud --all           # every context in the file
knfg load ~/.kube/all.yaml -n cloud --context prod  # exactly one
knfg load -f ~/.kube/config -n home                 # replace an existing store
knfg load ~/.kube -y                                # all contexts, replace, no prompts
```

A file with several contexts asks which to import. Store names come from the file
basename, so pass `-n` for a single file. A directory load skips files that are not
kubeconfigs with a warning and exits zero; a file you name explicitly that is not one is
an error.

## Output

```
  aks-prod        devops...-admin   admin
  ertiqa          214006...a57b3b   system:users
* homelab         admin@...omelab   admin          ns argocd
  homelab-talos   7 contexts
```

Identity and role come from the client certificate subject, read locally, so listing
never calls a cluster: `system:masters` shows as `admin`, other groups as they are, and
exec, token and basic-auth users say so. Long context names keep six characters at each
end; `--wide` shows them whole.

`knfg ls --json` is the machine-readable form: one object per store with `name`,
`active`, `source`, and a `contexts` array of `name`, `active`, `namespace`, `server`,
`identity`, `role`.

## How it works

`~/.config/knfg/stores/<name>/config` holds a copy of each source kubeconfig, next to a
`meta.json` with its source path, imported contexts and namespaces. Source files are
never modified. Copies are 0600 in a 0700 directory because they carry keys and tokens.

`knfg.yaml` is generated from those copies, with contexts renamed `<store>` or
`<store>:<context>`. Since the active context is just `current-context` there,
`kubectl config use-context` agrees with knfg.

The config root is `~/.config/knfg`, or `$KNFG_CONFIG_HOME`, or `$XDG_CONFIG_HOME/knfg`.
That is how tests and probes avoid the real one.

Design: [docs/superpowers/specs/2026-11-28-knfg-design.md](docs/superpowers/specs/2026-11-28-knfg-design.md).

## Build

```sh
make build     # vet, test, then bin/knfg
make install   # symlink into ~/.local/bin plus completions
```

Layout:

```
cmd/knfg/        entry point, 12 lines
internal/knfg/   command tree, stores, merging, rendering
internal/skill/  embedded agent skill
completions/     bash and zsh completion scripts
```
