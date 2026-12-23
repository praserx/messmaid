# Changelog

Notable changes to MessMaid are recorded here. Releases before 1.0 use `v0.y.z`
tags and are published as GitHub pre-releases.

## [Unreleased]

### Added

- Scan history and path-based diffs between completed snapshots.
- Minimum file size filtering for similarity results.
- GitHub Actions checks for tests, vet, and builds, plus tagged Linux releases.

### Changed

- SQLite is the single index backend, with versioned schema migrations.
- The CLI is the documented entry point while the Go package API settles.

### Removed

- The unused Protocol Buffers index prototype and its code-generation setup.
