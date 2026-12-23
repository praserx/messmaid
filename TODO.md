# TODO

## Storage cleanup

- [x] Keep SQLite as the primary index.
- [x] Remove the unused Protocol Buffers index prototype and its code-generation dependencies.
- [x] Keep the SQLite index at `pkg/index` and remove the temporary `v0` package boundary.

## Product and correctness

- [x] Make `--similarity-score` an inclusive explore filter; scans retain all scored candidates.
- [x] Clarify duplicate confidence: distinguish sampled fingerprints from full-content hashes; keep perceptual image, video, and audio matching out of current scope.
- [x] Define scan behavior for symlinks, unreadable paths, cancellation, and process interruption; recover stale `running` scans.
- [x] Add scan-history retention and a command to prune old snapshots.
- [x] Review path identity and file-ID collision handling, including path moves and aliases.

## Scale and maintainability

- [ ] Bound candidate-pair memory and avoid quadratic work for large groups of similar files.
- [ ] Batch similarity writes and review SQLite indexes against real query patterns.
- [ ] Add a database close method and document the SQLite migration and backup policy.
- [ ] Add macOS and Windows release artifacts after choosing compatible native CGO runners.
- [x] Add continuous integration for formatting, tests, static analysis, and builds.

## Documentation and UX

- [x] Remove examples that called APIs that do not exist.
- [x] Correct the installation module path.
- [ ] Document supported CLI flags and the scoring rules with examples.
- [ ] Add accurate Go package examples if the library API is intended to be public.
