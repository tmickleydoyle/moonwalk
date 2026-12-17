# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.2] - 2026-12-17

### Added
- Content search (`-search`) with matching line numbers, extension filter (`-ext`), `-depth`, `-size`, `-summary`, and JSON/CSV output.
- Interactive TUI (`-tui`) with live name filtering.
- The path can be given as a positional argument, with flags before or after it. New `-version` flag.
- Exit codes: 1 for runtime errors, 2 for usage errors. Unreadable paths are reported as warnings on stderr.
- `slide.Slide` honors `fs.SkipDir` and `fs.SkipAll`, and reports read errors to the callback.
- Prebuilt binaries via GoReleaser. CI on Linux, macOS and Windows; golangci-lint; Dependabot.
- Tests (about 90% coverage), a fuzz test for terminal escaping, and benchmarks.
- Logo.

### Changed
- Output is buffered, and colors are used only on a terminal (`NO_COLOR` is respected).
- JSON `matches` are objects (`{"line", "text"}`). With `-search`, JSON lists only matching files.
- Summary extensions are sorted by count. Dotfiles such as `.gitignore` no longer count as an extension.
- The extension filter is case-insensitive, accepts multi-part extensions (`tar.gz`), and skips non-matching files without stat-ing them (about 7.5× faster).
- One shared scanner powers both the CLI and the TUI.
- Requires Go 1.24. Removed `fatih/color`.

### Fixed
- Infinite loop on Windows: the walk never recognized `C:\` as the root.
- The filesystem root's own entries were never listed. Starting at `/` listed nothing.
- Relative start paths stopped at `.` instead of walking to the root.
- A nil-pointer panic when a file disappeared mid-walk.
- One unreadable directory aborted the whole walk.
- Search read whole files into memory, scanned binaries, and could hang forever on a FIFO.
- File names and file contents with escape sequences could manipulate the terminal.
- Walk errors were printed to stdout, corrupting JSON/CSV. Errors exited with status 0. An unknown `-format` was silently ignored.
- TUI:
  - The cursor could scroll off screen.
  - `Ctrl+C` didn't work while searching, and backspace split multi-byte characters.
  - Scan errors quit silently.
  - Mouse capture blocked text selection.
  - Long paths wrapped.
  - `G` on an empty list set the cursor to -1.

### Removed
- A committed build binary, and the `demo.sh`/`test.sh` scripts, which only echoed "SUCCESS".

## [0.1.1] - 2020-03-19

### Changed
- README updates.

## [0.1.0] - 2020-03-18

- First release: walk from a directory to the root, listing every entry along the way.

[Unreleased]: https://github.com/tmickleydoyle/moonwalk/compare/v0.1.2...HEAD
[0.1.2]: https://github.com/tmickleydoyle/moonwalk/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/tmickleydoyle/moonwalk/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/tmickleydoyle/moonwalk/releases/tag/v0.1.0
