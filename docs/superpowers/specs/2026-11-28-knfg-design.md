# knfg design

Status: draft for approval, 2026-11-28

## Intent

Named kubeconfig stores for the command line. You load a kubeconfig once, give it a
short name, and from then on `knfg GKE1-prod` is the switch that points every kubectl
call in that shell at that cluster. `knfg GKE1-prod:apps` picks one context inside a
store that holds several.

Why: the machine carries eight kubeconfig files in `~/.kube` (2 to 15 contexts each) and
`~/.bashrc` hardcodes one of them into `KUBECONFIG`. Every other cluster needs a manual
`export` or a `--kubeconfig` flag, and nothing remembers which cluster a shell is on.

## Goals

- One command to switch cluster, with no `eval` and no subshell.
- Stores survive a new shell: the choice is a file on disk, not an environment change.
- Any tool that reads `KUBECONFIG` follows automatically (kubectl, k9s, helm, argocd, stern).
- Context names in kubectl say which store they came from.
- Tab completion for store names and `store:context` pairs, in bash and zsh.
- Ship through Homebrew, with the same release shape as `s2t` and `seshr`.

## Non-goals

- No subshell isolation (that is `kubie`), no environment scrubbing per shell.
- No credential management, rotation, or cluster provisioning.
- No namespace switching (that is `kubens`); contexts carry their own namespace.
- No Windows builds in v0.1 (linux and darwin, amd64 and arm64).
- No self-`upgrade` command in v0.1 (`seshr` has one; Homebrew covers it here).

## Anti-goals

- Editing `~/.kube/config`, `~/.bashrc`, or the user's source kubeconfig files. knfg reads
  them and writes only under `~/.config/knfg/`, plus printing the lines the user pastes.
- Making kubectl behave differently from stock. knfg changes which context is current in
  one file that kubectl already understands. Nothing else.
- Silent data loss on load. A kubeconfig that round-trips through knfg must lose nothing.

## Approaches considered

**A. One merged file, knfg owns it.** Every store is merged into
`~/.config/knfg/knfg.yaml` with contexts named `store` or `store:context`, and
`KUBECONFIG` points at that file once, forever. Switching rewrites only `current-context`.
Instant, inherited by new shells, every kubeconfig-aware tool follows, source files never
touched, cross-store `kubectl --context other:ctx` works in one shell. Cost: kubectl shows
every cluster's contexts at once and all credentials sit in one file.

**B. Swap `~/.kube/config` per switch.** Only the selected store is written there, with the
source file's context names untouched. Cost: names change meaning as you switch, cross-store
access disappears, `kubectl config use-context` drifts from knfg's view, and an unplanned
crash mid-switch leaves kubectl on the wrong cluster.

**C. Per-shell export, `eval "$(knfg ...)"` or a shell function.** Names stay pristine and no
credentials are merged. Cost: shell integration in every profile, every new shell starts
unset, and the tool stops working the moment someone forgets the wrapper.

Picked: **A**. It is the only one that survives a new shell with zero shell integration and
keeps every tool following, and it never rewrites files the user owns. The two visible costs
(prefixed names, all credentials in one file) are the price of that and were accepted.

## Layout on disk

```
~/.config/knfg/
  knfg.yaml                 generated merged kubeconfig; KUBECONFIG points here
  stores/
    GKE1-prod/
      config                copy of the loaded file, relative paths made absolute
      meta.json             {"source": "/path/origin.yaml", "default": "ctx", "loaded": "..."}
    aks-prod/
      config
      meta.json
```

The stores directory is the only source of truth for what is loaded. `knfg.yaml` is derived
from it and safe to delete; any write regenerates it. The one piece of state that lives only
in `knfg.yaml` is `current-context`: that is the record of which store is active, so a plain
`kubectl config use-context` sticks, and deleting the file clears it. Regenerating copies the
current context through when its target still exists. Nothing under `stores/` records which
store is active.

Every file knfg writes is mode 0600 inside a 0700 directory, whatever mode the source file
had. These copies carry tokens and client keys, and two of the eight source files on this
machine are world readable.

The root is `~/.config/knfg` unless `KNFG_CONFIG_HOME` or `XDG_CONFIG_HOME` is set, so a
throwaway config directory is one environment variable away. Never `os.UserConfigDir()`, which
on macOS returns `~/Library/Application Support`.

Store names allow letters, digits, `.`, `_`, `-`. `:` and `/` are rejected because they are
the selector separator and the path separator. The merged file and the stores directory are
created by `knfg init`, so a pasted `KUBECONFIG` line never points at a missing file.

## Naming inside the merged file

- A store with one imported context: context, cluster, and user are all named `<store>`.
  `knfg GKE1-prod` selects it, and `kubectl config get-contexts` reads cleanly.
- A store with several: every imported context, cluster, and user is named `<store>:<ctx>`.
  Clusters and users are prefixed so two stores can never share one by accident, even when
  they point at the same server.
- Only imported contexts appear. Loading a 15-context file and keeping one context leaves
  the other 14 out of both the store and the merged file.

## Commands

```
knfg                              same as knfg ls
knfg ls [--all] [--json]          one row per store, the active one marked with *
knfg load <file> [-n name]        register a kubeconfig; asks about multi-context files
         [--all] [--context ctx] [-f]
knfg rm <name>                    remove a store, regenerate the merged file
knfg rename <old> <new>           rename a store, regenerate
knfg <name>[:<context>]           switch the active context
knfg init                         print the shell lines to install, check KUBECONFIG
knfg completion <bash|zsh|fish>   generate a completion script
knfg version | --version
```

`knfg ls` with no stores prints the two-line getting-started hint instead of an empty table.
Without `-n`, a store takes its name from the file's basename with the extension stripped and
anything outside the allowed set replaced by `-`: `config`, `config_2`, `homelab-talos`,
`ertiqa`, `hh`. The file's own context names are never used as store names, because three of
the eight files on this machine would all be called `default`.

Output shape, colour enabled only on a TTY:

```
* GKE1-prod     apps             ns hermes
  aks-prod      prod             ns default
  homelab       talos-default    ns argocd
  minikube      1 context
```

`--all` replaces the middle column with one indented row per context, marking the active
context with `*` and listing its namespace when it sets one. `--json` emits
`[{name, active, source, contexts: [{name, active, namespace, server}]}]`.

## Loading

1. Read the file, parse it as a kubeconfig. Fail with a plain message if it has no contexts.
2. Resolve every relative `certificate-authority`, `client-certificate`, and `client-key`
   path against the source file's directory, then store absolute paths. A merged file in
   `~/.config/knfg/` cannot resolve paths relative to the original location, so this happens
   at load time, not at merge time.
3. Decide which contexts to import:
   - one context: import it, no prompt;
   - several, and `--all` or `--context` given: obey the flag, no prompt;
   - several, on a TTY: ask `GKE1-prod has 3 contexts. Import all? [Y/n]`. On `n`, list them
     numbered and ask which one to keep;
   - several, not a TTY, no flag: import the file's `current-context` (or the first context
     when it sets none) and print which one, so a script never hangs on a prompt.
4. Write `stores/<name>/config` and `meta.json` (files 0600, directory 0700), then regenerate
   `knfg.yaml`. `meta.json.default` is the source file's `current-context` when that context was
   imported, else the first imported context, stored in source-name space so renaming a store
   or re-prefixing its contexts cannot invalidate it.
5. Do not switch, with one exception: when the merged file has no `current-context` yet, adopt
   the context just loaded. That is the first-run case, and leaving kubectl with no context
   after a load that reported success reads as broken. Otherwise print
   `run: knfg GKE1-prod[:ctx]`, because a load in the middle of a session should not move the
   user's kubectl without them saying so. `-f` replaces an existing store; without it, a name
   collision is an error naming the existing source. With `-f` and no `--all` or `--context`,
   import the set the old store already had, so a scripted refresh of a 7-context store cannot
   collapse it to one context and break every saved `store:context`.

## Selecting

`knfg <arg>` resolves in this order, and stops at the first hit:

1. Exact `store:context` among imported contexts.
2. Exact store name, when it has one context.
3. Exact store name with several contexts: keep the active context if it belongs to that
   store, else use the store's `default` from `meta.json`, else fail listing the candidates.
4. Exact context name that is unique across all stores (so `knfg apps` works when only one
   store has `apps`).
5. Otherwise fail, and print near matches (stores whose name contains the argument, contexts
   ending in it) with the `store:context` spelling to retype.

Switching rewrites `current-context` in `knfg.yaml` only, written temp-file-then-rename so a
killed process cannot leave a truncated file. `knfg rm` of the active store clears
`current-context` and says so; kubectl then has no context, exactly as if the file were fresh.

Every `switch`, `ls`, and `load` also checks `$KUBECONFIG`. When it is set and is not the knfg
path, print one line to stderr: `warning: KUBECONFIG points at ~/.kube/homelab-talos, so kubectl
is not reading knfg's file`. Warn, never refuse, and never touch the shell. Before migration
this machine hits that warning on every call, which is the honest signal; silently switching a
file kubectl ignores is the exact failure knfg exists to prevent.

## Completion

The root command, and the store arguments of `rm` and `rename`, each get a `ValidArgsFunction`
that reads the stores directory and returns:

- every store name, described with its context count;
- every `store:context` for stores with several contexts, described with namespace and server host.

Both are plain `Completion` entries, so bash and zsh get them through cobra's generated
script, which shells back into `knfg __complete` at tab time. That means completion always
reflects what is on disk, including stores added minutes ago. Static scripts are generated by
`knfg completion` and committed to `completions/` so Homebrew can install them without a Go
toolchain, and `make completions` regenerates them after the command surface changes.

## Preservation

The parse and write path must not lose anything a kubeconfig can carry: exec credential
plugins with their env and args, `auth-provider` blocks, `extensions` on clusters, contexts,
and users, and unknown top-level keys. `preferences` is the one field that cannot survive the
merge, because it is single-instance and eight stores cannot share it: the merged file always
writes `preferences: {}` while each store's own copy keeps the original. Round-trip equality is
therefore asserted per store copy, and the merge is tested for everything except that field. Typed structs in `yaml.v3` with a
catch-all for unrecognized keys on each entity, not `map[string]any`, so ordering and
comments are the only accepted loss.

The library choice is hand-rolled structs rather than `client-go/clientcmd`. `client-go`
is correct by construction but drags in the API machinery for what is six small structs,
against a 6 MB binary and a fast build in the same shape as `s2t` and `seshr`. The risk that
buys is silent field loss, so it is paid for with round-trip tests: load each fixture,
write it, re-read it, and assert semantic equality, including the eight real files in
`~/.kube` on this machine when present (skipped in CI, never committed).

## Package layout

Single `package main`, split by concern, matching `s2t` and `seshr`:

```
main.go        cobra root, ls, version, init
load.go        load, context selection prompt, path resolution
store.go       store directory CRUD, meta.json, name validation
merge.go       kubeconfig parse, rename, merge, atomic write
resolve.go     selector resolution and near-miss suggestions
prompt.go      TTY detection, ask, pick-one
complete.go    ValidArgsFunction
*_test.go      one per file
```

## Release

Same as `seshr`: module `github.com/alialjaffer/knfg`, `-X main.version`, `Makefile` with
`build test install brew completions clean`, `Formula/knfg.rb` in-repo, tag push runs CI,
builds four targets, generates checksums and notes from the commit range, cuts the release,
and pushes the formula into `alialjaffer/homebrew-tap`. `ci.yml` runs vet, gofmt, and tests.
CHANGELOG in Keep a Changelog form. MIT license.

## Migration on this machine

```
knfg load ~/.kube/homelab-talos  -n homelab        --all
knfg load ~/.kube/config_aks     -n aks-prod       --all
knfg load ~/.kube/config_mk      -n minikube       --all
knfg load ~/.kube/config         -n kube-config    --all
knfg load ~/.kube/config_2       -n kube-config-2  --all
knfg load ~/.kube/hh             -n hh             --all
knfg load ~/.kube/homelab        -n homelab-legacy --all
knfg load ~/.kube/ertiqa.yml     -n ertiqa         --all
knfg homelab
```

Then `~/.bashrc` line 39 becomes:

```
export KUBECONFIG=$HOME/.config/knfg/knfg.yaml
```

`knfg init` creates `~/.config/knfg/` and a valid empty `knfg.yaml` first, so pasting the export
line before the first load never points kubectl at a missing file. It then prints exactly that
line plus the completion line, and warns when `KUBECONFIG` points somewhere else. It never edits
a shell file.

## Performance

No hot path. Each invocation reads a handful of small YAML files and writes one, all well
under a millisecond; the cost is process start. No concurrency, no batching, no benchmark
warranted.

## Additions after 0.1.0

- `knfg pick` lists every context numbered and activates a choice. It is its own
  command, not the default, so `knfg` and `knfg ls` stay read-only and safe to pipe.
  No TUI dependency: a numbered prompt reuses the reader `load` already has.
- `knfg ns` stores a per-store, per-context namespace override in `meta.json` and applies
  it at merge time, because the merged file is regenerated and would otherwise lose it.
- `knfg refresh` re-reads `meta.source`, keeps the imported context set, and rewrites the
  store copy.
- Subcommand names are reserved store names.

## What is left to the builder

- Exact struct field sets and the catch-all mechanism for unknown YAML keys.
- Prompt wording beyond the two lines quoted above.
- Test fixture design covering exec plugins, auth-providers, relative cert paths, extensions,
  duplicate names across stores, and a store whose name collides with a context name.
- Whether `knfg ls` colour is forced off when `NO_COLOR` is set (it should be).
