# TODO

## Storage cleanup

- [x] Keep SQLite as the primary index.
- [x] Remove the unused Protocol Buffers index prototype and its code-generation dependencies.
- [x] Keep the SQLite index at `pkg/index` and remove the temporary `v0` package boundary.

## Product and correctness

- [x] Make `--similarity-score` an inclusive explore filter and document bounded scan candidate generation.
- [x] Clarify duplicate confidence: distinguish sampled fingerprints from full-content hashes; keep perceptual image, video, and audio matching out of current scope.
- [x] Define scan behavior for symlinks, unreadable paths, cancellation, and process interruption; recover stale `running` scans.
- [x] Add scan-history retention and a command to prune old snapshots.
- [x] Review path identity and file-ID collision handling, including path moves and aliases.

## Scale and maintainability

- [x] Bound candidate-pair memory and avoid quadratic work for large groups of similar files.
- [x] Batch similarity writes and review SQLite indexes against real query patterns.
- [x] Add a database close method and document the SQLite migration and backup policy.
- [x] Add macOS and Windows release artifacts using native CGO runners.
- [x] Add continuous integration for formatting, tests, static analysis, and builds.

## Documentation and UX

- [x] Remove examples that called APIs that do not exist.
- [x] Correct the installation module path.
- [x] Document supported CLI commands, flags, and scoring rules with examples.
- [x] State that the CLI is supported and defer Go package examples until a stable public API contract exists.
