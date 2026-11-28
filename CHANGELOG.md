# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
