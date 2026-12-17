# Contributing to moonwalk

Thanks for helping! Bug reports, ideas, docs and code are all welcome.

- Be kind: this project follows the [Code of Conduct](CODE_OF_CONDUCT.md).
- For anything bigger than a small fix, open an issue first so we can agree on the approach.

## Development

You need Go 1.24 or newer. [golangci-lint](https://golangci-lint.run/) v2 and [GoReleaser](https://goreleaser.com/) are optional.

```bash
make test    # go test -race ./...
make lint    # golangci-lint run
make fuzz    # 30s of fuzzing on terminal escaping
make bench   # walker and search benchmarks
make build   # ./moonwalk
```

| Path | Purpose |
| --- | --- |
| `slide/` | Public library: the upward walk (`slide.Slide`) |
| `internal/scan/` | Entries, stats and streaming search, shared by the CLI and the TUI |
| `main.go`, `output.go` | Flags, validation, text/JSON/CSV rendering, terminal escaping |
| `tui.go` | Bubble Tea model |

Keep `slide.Slide`'s signature stable. It's a public API.

## Pull requests

1. Branch from `default` and add tests: table-driven tests for logic, and model tests (`Update` and `View`) for the TUI.
2. Run `make test lint`.
3. Add an entry under **Unreleased** in [CHANGELOG.md](CHANGELOG.md) for any user-visible change.

## Releasing (maintainers)

Move the **Unreleased** entries under a new version, then run `git tag -a vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z`. The release workflow publishes binaries with GoReleaser.
