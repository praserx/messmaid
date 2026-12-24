# Changelog

Notable changes to MessMaid are recorded here. Releases before 1.0 use `v0.y.z`
tags and are published as GitHub pre-releases.

## [Unreleased]

### Added

- Scan history and path-based diffs between completed snapshots.
- Minimum file size filtering for similarity results.
- Bounded similarity candidate generation and batched finding writes.
- Query-focused SQLite indexes and a close method for the SQLite connection pool.
- Serialized SQLite writes and configured a lock wait to prevent scan-time
  `database is locked` failures.
- Self-contained HTML reports with connected match groups, searchable findings,
  copyable per-file removal commands, and sortable size filters.
- GitHub Actions checks for tests, vet, and builds, plus tagged Linux, macOS, and Windows releases.

### Changed

- SQLite is the single index backend, with versioned schema migrations.
- Existing SQLite indexes are upgraded automatically; backup guidance is documented.
- The CLI is the documented entry point while the Go package API settles.
- CLI help now clarifies scan arguments and the data-clearing behavior of `flush`;
  README documents supported flags and scoring examples.

### Removed

- The unused Protocol Buffers index prototype and its code-generation setup.
