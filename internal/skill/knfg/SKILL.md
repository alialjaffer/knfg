---
name: knfg
description: Manage kubeconfigs as named stores with knfg, so switching clusters is one word. Use when the user asks to switch/add/list/remove a kubeconfig, cluster, or context; when kubectl is pointing at the wrong cluster; when several kubeconfig files have piled up; when credentials rotated and a stored config must be re-imported; or when a script needs to read or set the active Kubernetes context without prompting.
---

# knfg

`knfg` keeps each kubeconfig as a named store and writes one merged file that
`KUBECONFIG` points at. Switching clusters rewrites `current-context` in that file.

Check that it is installed before anything else: `knfg --version`. If it is missing,
`brew install alialjaffer/tap/knfg`.

## State first

```sh
knfg ls --json        # stores, contexts, which is active, namespace, server, identity, role
knfg current -l       # active context, identity, role (tab separated)
```

`knfg ls` marks the active store with `*`. If it prints `no stores loaded`, run
`knfg load` before anything else. If stderr says
`warning: KUBECONFIG points at ...`, knfg works but kubectl is reading a different
file, so the user's switch has no effect until they fix the export.

## Switch

```sh
knfg <store>              # its only context, or the one it remembers
knfg <store>:<context>    # one context inside a multi-context store
knfg <context>            # a context name that is unique across all stores
```

Prints `now active: <name>`. Ambiguous context names are refused with the list of
qualified names; use one of those.

## Load

```sh
knfg load <file> -n <name>              # one context; prompts if the file has several
knfg load <file> -n <name> --all        # every context in the file
knfg load <file> -n <name> --context x  # exactly one context
knfg load -f <file> -n <name>           # replace an existing store
knfg load <dir> -y                      # every file, every context, replace, no prompts
knfg load <a.yaml> <b.yaml>             # several files; names come from the basenames
```

- A file with several contexts asks which to import when stdin is a terminal. Without
  one it takes the file's current context, so pass `--all` or `--context x` to be
  explicit and never wait on a prompt.
- `-n` names a single file. Without it the store takes the file basename.
- Store names cannot contain `:`, `/` or whitespace, and cannot be a knfg command name.
- A file named explicitly that is not a kubeconfig is an error. Inside a scanned
  directory it is a warning and the exit code stays zero.
- Relative `certificate-authority`, `client-certificate`, `client-key` and `tokenFile`
  paths are made absolute against the source file's directory.
- `note: X and Y both point at <server>` is informational: same cluster with different
  credentials is a normal setup.

## Other commands

```sh
knfg refresh [store...]     # re-read source files, keeping imported contexts and namespaces
knfg ns                     # active context's namespace (empty line if none)
knfg ns <namespace>         # override it; survives switches, refresh and rebuilds
knfg ns --clear             # back to the source file's value
knfg rename <old> <new>
knfg rm <store> --yes       # without --yes it asks, and an EOF at that prompt fails
knfg pick                   # numbered menu, needs a TTY
knfg init                   # create the config dir, print the profile lines
knfg skill                  # print this file, to install or read
knfg upgrade
```

## Scripting

- Add `--json` to any listing. `knfg ls --json [store...]` returns
  `[{name, active, source, contexts:[{name, active, namespace, server, identity, role}]}]`.
  `knfg ls <store>` expands just those stores' contexts.
- The active context alone: `knfg current`. `knfg current -l` appends identity and role as
  tab-separated fields when they are known, so the field count can be 1, 2 or 3.
- `rm` refuses without `--yes` when not on a terminal, and `pick` never runs off a TTY.
- Exit codes: a path you named that fails exits one, a scan that only skipped files exits
  zero, and a batch load that half succeeded loads what it can, lists the failures, then
  exits one.
- `KNFG_CONFIG_HOME` (or `XDG_CONFIG_HOME`) relocates the whole config root. Use it for a
  throwaway run so the user's real stores are untouched:

  ```sh
  export KNFG_CONFIG_HOME=$(mktemp -d)
  knfg load ./test.yaml -n t
  knfg ls --json
  ```

  Do not leave that export set for the user's real work; it hides their stores.
- Never edit `~/.config/knfg/knfg.yaml` or the store files. The merged file is
  regenerated from `stores/<name>/`, and `knfg refresh`/`rebuild` overwrites manual edits.
- `knfg` writes its own `current-context`, so `kubectl config use-context` and knfg agree.
  Prefer knfg for switching to keep the store memory consistent.

## Setup check

```sh
grep -q 'KUBECONFIG=.*knfg.yaml' ~/.zshrc ~/.bashrc
knfg --version
```

Needed profile line: `export KUBECONFIG=$HOME/.config/knfg/knfg.yaml`, plus
`source <(knfg completion zsh)` or `source <(knfg completion bash)`.
