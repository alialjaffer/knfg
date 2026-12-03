# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.0] - 2026-12-03

### Added

- `knfg skill` prints the agent skill as markdown on stdout, so
  `mkdir -p ~/.claude/skills/knfg && knfg skill > ~/.claude/skills/knfg/SKILL.md`
  installs it. The skill is embedded from `internal/skill/knfg/SKILL.md`, so it always
  matches the binary, and `skill` is reserved as a store name.

### Changed

- Repository layout: `cmd/knfg` holds the entry point, all logic lives in
  `internal/knfg`, and the skill assets in `internal/skill`. The build flags that set
  the version now target `internal/knfg.version` in the Makefile, the release workflow
  and the Homebrew formula.

### Fixed

- `isTTY` asked the tty driver instead of testing for a character device. `/dev/null` is
  a character device, so `knfg load config.yaml </dev/null` treated a redirected stdin as
  a terminal, printed `Import all?` and then failed with `EOF`. `knfg rm` hit the same
  path. Redirected and non-interactive runs now take the documented fallbacks.

## [0.5.0] - 2026-11-28

### Added

- `knfg ls [store...]` narrows the listing to the named stores and always expands their
  contexts. Several names are accepted, and an unknown name errors with suggestions.

### Changed

- Long context names keep six characters at each end instead of fifteen, so the role and
  namespace columns stay visible on a narrow terminal.
- A certificate organization containing whitespace is treated as the company name a
  self-signed template fills in, so it renders as `user` instead of a fake group.

## [0.4.0] - 2026-11-28

### Added

- `knfg ls` shows the role behind each store's credentials, read from the client
  certificate subject with no cluster call: `system:masters` renders as `admin`, other
  groups render as they are, and exec, token and basic-auth users say so.
- `knfg ls --wide` turns off context-name truncation. Long names are shortened in the
  middle at 34 characters by default.
- `knfg current --long` prints context, identity and role as tab-separated fields.
- `ls --json` gains `identity` and `role` per context.

### Changed

- Client certificates stored as file paths are parsed too, not just inline certificate data.

## [0.3.1] - 2026-11-28

### Added

- `knfg load -y` answers every question a load would ask: it imports all contexts and
  replaces stores that already exist, naming the file each replacement came from.

### Changed

- A directory scan treats non-kubeconfig files as warnings and exits zero; a file named
  explicitly that is not a kubeconfig is still an error.

## [0.3.0] - 2026-11-28

### Added

- `knfg load` takes several files and directories in one call, skips files that are not
  kubeconfigs, names each skip, and exits non-zero when anything was skipped.
- Loading a store whose cluster and CA match an existing store prints a note naming the
  other store. It is a note, not a refusal: the same cluster with different credentials
  is legitimate.

### Changed

- Mass loads print one line per store plus a total, instead of a `run:` hint for each.

## [0.2.1] - 2026-11-28

### Changed

- Completion offers one kind of thing per prefix: commands on an empty line, store names
  for a plain prefix, and a store's contexts only after a colon. Entries are labelled
  `store:` or `context:`.

### Fixed

- Completion listed every context at position 0, which mixed fifteen selectors into the
  subcommand list with three different styles of description.

## [0.2.0] - 2026-11-28

### Added

- `knfg ns` shows, sets, or clears the namespace of the active context. The override
  lives in store metadata, so it survives switches, `refresh`, and rebuilds.
- `knfg refresh [store...]` re-imports stores from the files they were loaded from,
  keeping the imported context set, for credentials that have rotated.
- `knfg pick` lists every context numbered and activates the one you choose. It needs a
  terminal and refuses to run when piped.
- `knfg current` prints the active context and nothing else.
- README usage section covering every command and the three selector spellings.

### Fixed

- Store names that shadow a subcommand (`ls`, `load`, and the rest) are rejected
  instead of being accepted and then unreachable.

## [0.1.2] - 2026-11-28

### Fixed

- `knfg upgrade` reads the latest tag from the releases page redirect instead of the
  unauthenticated GitHub API, which answers 403 on shared egress IPs and made the upgrade
  check fail on both work and the home Mac.

## [0.1.1] - 2026-11-28

### Added

- `knfg upgrade` discovers how the binary was installed: Homebrew-managed binaries run
  `brew upgrade`, standalone release binaries download the matching asset and verify it
  against `checksums.txt` before replacing themselves, and development builds are refused.

### Changed

- Go directive raised to 1.27.4.

## [0.1.0] - 2026-11-28

### Added

- Named kubeconfig stores under `~/.config/knfg/stores/`, merged into one generated
  `~/.config/knfg/knfg.yaml` that `KUBECONFIG` points at.
- `knfg <store>` switches the active context; `knfg <store>:<context>` picks one of several.
- `knfg load` registers a kubeconfig, asking whether to import every context when the file
  holds more than one. Relative certificate paths are resolved at load time.
- `knfg` with no arguments lists stores and marks the active one; `--all` expands every
  context and `--json` emits machine-readable output.
- `rm`, `rename`, and `init`.
- Bash and zsh completion that reads the stores directory at tab time.
- Warning when `KUBECONFIG` points somewhere other than the knfg file.
- Homebrew formula in `alialjaffer/homebrew-tap`, built by a tag-driven release workflow.
