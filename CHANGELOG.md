# Changelog

All notable changes to seedprune are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.0.0] - 2026-12-01

### Added
- Initial public release
- Rule engine with recursive AND/OR/NOT conditions on 17 torrent fields
- 8 disk-space removal strategies (largest/smallest, oldest/newest, ratio, speed)
- Torrent filtering by category, tracker, status, and tags
- Actions: remove (with optional data deletion), pause, tag, notify-only
- Notifications via Discord, Gotify, and custom webhooks
- Scheduling: one-shot or daemon mode with configurable interval
- Environment variable substitution in config for secrets
- Docker image published to GHCR (`ghcr.io/cookog/seedprune`)
- `go install github.com/cookog/seedprune/cmd/seedprune@latest` support
- `--version`, `--view`, `--test-notify`, `--dry-run` CLI flags
