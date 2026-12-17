// Package scan collects the entries, statistics and search matches of a
// moonwalk from a directory to the filesystem root. The CLI and the TUI
// both render its Result.
package scan

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	slide "github.com/tmickleydoyle/moonwalk/slide"
)

// Entry types.
const (
	TypeDir     = "directory"
	TypeFile    = "file"
	TypeSymlink = "symlink"
	TypeOther   = "other" // devices, FIFOs, sockets
)

const (
	// DefaultMaxMatches is the number of matching lines kept per file.
	DefaultMaxMatches = 5
	// MaxMatchLen is the longest matched line kept, in runes.
	MaxMatchLen = 200
	// maxLineLen caps the bytes read for one line; a longer line ends the
	// search of that file.
	maxLineLen = 1 << 20
	// sniffLen bytes are checked for NUL to detect binary files, as git does.
	sniffLen = 8000
)

// Options configures Scan.
type Options struct {
	// Extension limits files to this extension (see slide.Slide).
	Extension string
	// MaxDepth limits how many parent directories are visited; negative means
	// no limit.
	MaxDepth int
	// Search, when non-empty, records which regular text files contain it.
	Search string
	// MaxMatches is the number of matching lines kept per file; 0 means
	// DefaultMaxMatches.
	MaxMatches int
}

// Match is one line of a file that contains the search text.
type Match struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Entry is one file or directory found on the walk.
type Entry struct {
	Path      string    `json:"path"`
	Type      string    `json:"type"`
	Size      int64     `json:"size"`
	ModTime   time.Time `json:"modified_time"`
	Depth     int       `json:"depth"`
	SearchHit bool      `json:"search_hit,omitempty"`
	Matches   []Match   `json:"matches,omitempty"`
}

// Stats summarizes a walk. Everything that is not a directory counts as a
// file.
type Stats struct {
	TotalFiles      int            `json:"total_files"`
	TotalDirs       int            `json:"total_directories"`
	TotalSize       int64          `json:"total_size_bytes"`
	AverageFileSize int64          `json:"average_file_size_bytes"`
	LargestFile     string         `json:"largest_file"`
	LargestFileSize int64          `json:"largest_file_size_bytes"`
	ExtensionCount  map[string]int `json:"extension_count"`
	SearchMatches   int            `json:"search_matches"`
}

// Result is the outcome of Scan.
type Result struct {
	Entries []Entry
	Stats   Stats
	// Warnings are entries or directories that could not be read. They do
	// not stop the walk.
	Warnings []error
}

// Hits returns the entries to display: every entry, or only search hits
// when a search was requested.
func (r Result) Hits(searching bool) []Entry {
	if !searching {
		return r.Entries
	}
	hits := make([]Entry, 0, r.Stats.SearchMatches)
	for _, e := range r.Entries {
		if e.SearchHit {
			hits = append(hits, e)
		}
	}
	return hits
}

// Scan walks from root to the filesystem root. It fails only if root is not
// a readable directory; problems further up are reported as warnings.
func Scan(root string, opts Options) (Result, error) {
	if info, err := os.Stat(root); err != nil {
		return Result{}, err
	} else if !info.IsDir() {
		return Result{}, fmt.Errorf("%s is not a directory", root)
	}

	maxMatches := opts.MaxMatches
	if maxMatches <= 0 {
		maxMatches = DefaultMaxMatches
	}
	var needle []byte
	if opts.Search != "" {
		needle = []byte(opts.Search)
	}

	res := Result{Stats: Stats{ExtensionCount: map[string]int{}}}
	st := &res.Stats
	err := slide.Slide(root, func(path string, info os.FileInfo, depth int, err error) error {
		if err != nil {
			res.Warnings = append(res.Warnings, err)
			return nil
		}

		e := Entry{Path: path, Depth: depth, ModTime: info.ModTime(), Type: entryType(info.Mode())}
		if e.Type == TypeDir {
			st.TotalDirs++
			res.Entries = append(res.Entries, e)
			return nil
		}

		e.Size = info.Size()
		st.TotalFiles++
		st.TotalSize += e.Size
		if e.Size > st.LargestFileSize || st.LargestFile == "" {
			st.LargestFile, st.LargestFileSize = path, e.Size
		}
		if ext := extension(path); ext != "" {
			st.ExtensionCount[ext]++
		}

		// Only regular files are searched: opening a FIFO or device could
		// block forever.
		if needle != nil && info.Mode().IsRegular() {
			matches, err := searchFile(path, needle, maxMatches)
			if err != nil {
				res.Warnings = append(res.Warnings, err)
			} else if len(matches) > 0 {
				e.SearchHit, e.Matches = true, matches
				st.SearchMatches++
			}
		}
		res.Entries = append(res.Entries, e)
		return nil
	}, opts.Extension, opts.MaxDepth)

	if st.TotalFiles > 0 {
		st.AverageFileSize = st.TotalSize / int64(st.TotalFiles)
	}
	return res, err
}

// extension returns the lowercased extension of path without its dot.
// Dotfiles such as .gitignore have no extension.
func extension(path string) string {
	name := strings.TrimPrefix(filepath.Base(path), ".")
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
}

func entryType(m fs.FileMode) string {
	switch {
	case m.IsDir():
		return TypeDir
	case m.IsRegular():
		return TypeFile
	case m&fs.ModeSymlink != 0:
		return TypeSymlink
	default:
		return TypeOther
	}
}

// searchFile streams path and returns up to limit lines containing needle.
// Binary files (a NUL byte in the first 8000 bytes) never match.
func searchFile(path string, needle []byte, limit int) ([]Match, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only

	br := bufio.NewReaderSize(f, 64<<10)
	head, err := br.Peek(sniffLen)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, &fs.PathError{Op: "read", Path: path, Err: err}
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return nil, nil
	}

	sc := bufio.NewScanner(br)
	sc.Buffer(make([]byte, 0, 64<<10), maxLineLen)
	var matches []Match
	for line := 1; sc.Scan(); line++ {
		if bytes.Contains(sc.Bytes(), needle) {
			matches = append(matches, Match{Line: line, Text: clip(sc.Text(), MaxMatchLen)})
			if len(matches) == limit {
				break
			}
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, bufio.ErrTooLong) {
		return matches, &fs.PathError{Op: "read", Path: path, Err: err}
	}
	return matches, nil
}

// clip trims surrounding whitespace and shortens s to at most n runes.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}
