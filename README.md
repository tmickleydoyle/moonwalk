<p align="center">
  <img src="assets/logo.svg" alt="moonwalk: every file from here back to /" width="640">
</p>

<p align="center">
  <a href="https://github.com/tmickleydoyle/moonwalk/actions/workflows/ci.yml"><img src="https://github.com/tmickleydoyle/moonwalk/actions/workflows/ci.yml/badge.svg?branch=default" alt="CI"></a>
  <a href="https://github.com/tmickleydoyle/moonwalk/releases"><img src="https://img.shields.io/github/v/release/tmickleydoyle/moonwalk?sort=semver" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/tmickleydoyle/moonwalk/slide"><img src="https://pkg.go.dev/badge/github.com/tmickleydoyle/moonwalk/slide.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT"></a>
</p>

`moonwalk` lists the files in every directory from where you are up to the filesystem root. It answers "which config, `.env`, `go.mod` or `TODO` is in scope from here?" without a series of `ls ..` commands.

- **Walks up, not down:** the entries of the start directory, then its parent, and so on up to `/` (or `C:\`)
- **Filter** by extension (`-ext go`, `-ext tar.gz`) and limit how far up to go (`-depth`)
- **Search** file contents with matching lines. Streaming and binary-aware, and it never blocks on FIFOs or devices
- **Output** as text, JSON or CSV, or as a summary
- **Interactive TUI** with live filtering
- A small Go library, [`slide`](https://pkg.go.dev/github.com/tmickleydoyle/moonwalk/slide), for building your own

## Install

Prebuilt binaries for Linux, macOS and Windows (amd64/arm64) are on the [releases page](https://github.com/tmickleydoyle/moonwalk/releases).

```bash
go install github.com/tmickleydoyle/moonwalk@latest
```

## Usage

```bash
moonwalk                         # from the current directory to /
moonwalk ~/src/app -depth 2      # start elsewhere; visit 2 parents
moonwalk -ext go -size           # only .go files, with sizes
moonwalk -search TODO            # files containing TODO, with line numbers
moonwalk -summary                # counts, sizes, extensions
moonwalk -format json | jq .     # machine-readable
moonwalk -tui                    # browse interactively
```

From `~/projects/moonapp` with `-depth 2 -size`:

```text
[File] /home/ada/projects/moonapp/README.md (1.8 KB)
[File] /home/ada/projects/moonapp/go.mod (36 B)
[Directory] /home/ada/projects/moonapp/internal
[File] /home/ada/projects/moonapp/main.go (83 B)
[Directory] /home/ada/projects/moonapp
[File] /home/ada/projects/notes.md (29 B)
[File] /home/ada/.bashrc (28 B)
[Directory] /home/ada/projects
[File] /home/ada/todo.txt (30 B)
```

With `-search TODO`:

```text
[File] /home/ada/projects/moonapp/main.go
   Matches for "TODO":
   - Line 6: // TODO: add flags
[File] /home/ada/projects/notes.md
   Matches for "TODO":
   - Line 2: - TODO: try moonwalk
[File] /home/ada/todo.txt
   Matches for "TODO":
   - Line 2: TODO: renew passport
```

Entries are listed per directory in name order; `depth` is 0 for the start directory, 1 for its parent, and so on. Directories that can't be read (such as permission-protected folders on macOS) are skipped with a warning on stderr, and the walk continues.

### Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-path` | current directory | Start directory. May also be given as the first argument; flags can come before or after it. |
| `-depth` | `-1` | Parents to visit: `0` = start directory only, `-1` = all the way to the root |
| `-ext` | | Only files with this extension, case-insensitive, with or without the dot (`go`, `.GO`, `tar.gz`). Directories are always listed. |
| `-search` | | Only files containing this text. Shows up to 5 matching lines per file, each clipped to 200 characters. |
| `-format` | `text` | `text`, `json` or `csv` |
| `-size` | | Show file sizes |
| `-summary` | | Totals, largest file and extension counts instead of the listing (`text` or `json`) |
| `-tui` | | Interactive browser |
| `-version` | | Print the version |

Exit codes: `0` success, `1` runtime error (for example, the start directory doesn't exist), `2` invalid usage. Colors are used only on a terminal and respect [`NO_COLOR`](https://no-color.org).

### Search details

- Only regular files are read, so symlinks, FIFOs, sockets and devices are never opened.
- Files with a NUL byte in their first 8 KB are treated as binary and skipped, as git does.
- Files are streamed line by line, so memory stays flat on large files. A line longer than 1 MiB ends the search of that file.
- Matching is plain, case-sensitive substring search.

### TUI

| Key | Action |
| --- | --- |
| `↑`/`↓`, `j`/`k` | Move |
| `PgUp`/`PgDn`, `g`/`G` | Page, top, bottom |
| `/` | Filter by name as you type (`Enter` keeps the filter, `Esc` clears it) |
| `d` | Toggle stats and sizes |
| `p` | Toggle the full path of the selected entry |
| `r` | Rescan |
| `h`, `?` | Help |
| `q`, `Ctrl+C` | Quit |

### JSON

```json
[
  {
    "path": "/home/ada/projects/moonapp/main.go",
    "type": "file",
    "size": 83,
    "modified_time": "2026-12-17T07:30:00-05:00",
    "depth": 0,
    "search_hit": true,
    "matches": [{ "line": 6, "text": "// TODO: add flags" }]
  }
]
```

`type` is `file`, `directory`, `symlink` or `other`. With `-summary`, the output is an object with `total_files`, `total_directories`, `total_size_bytes`, `average_file_size_bytes`, `largest_file`, `largest_file_size_bytes`, `extension_count` and `search_matches`.

## Library

```go
import (
	"fmt"
	"io/fs"
	"os"

	slide "github.com/tmickleydoyle/moonwalk/slide"
)

err := slide.Slide(".", func(path string, info os.FileInfo, depth int, err error) error {
	if err != nil {
		return nil // unreadable entry; keep walking
	}
	if info.Name() == "go.mod" {
		fmt.Println("module root:", path)
		return fs.SkipAll // stop at the nearest one
	}
	return nil
}, "", -1)
```

Returning `fs.SkipDir` moves on to the parent directory, `fs.SkipAll` stops cleanly, and any other error stops the walk and is returned.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and the [Code of Conduct](CODE_OF_CONDUCT.md). To report a security issue, see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE) © Thomas Mickley-Doyle. Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss).
