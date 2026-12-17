# CRUSH.md - moonwalk agent guide

## Commands
```bash
make build                  # ./moonwalk
make test                   # go test -race ./...
go test -run TestName ./slide
make lint                   # golangci-lint v2
make fuzz bench
```

## Layout
- `slide/`: public library; keep the `Slide` signature stable.
- `internal/scan/`: shared scanner (entries, stats, search).
- `main.go`, `output.go`: CLI. `tui.go`: Bubble Tea model.

## Style
- Standard Go: gofmt/goimports, MixedCaps (including constants), small focused functions.
- Return errors; don't log.Fatal outside main. Warnings go to stderr, never stdout.
- Escape untrusted text (file names, contents) with `sanitize` before printing to a terminal.
- Add table-driven tests. For the TUI, test `Update` and `View` directly.
- Update CHANGELOG.md under Unreleased for user-visible changes.
