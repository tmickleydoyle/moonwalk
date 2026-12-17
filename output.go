package main

import (
	"bufio"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/tmickleydoyle/moonwalk/internal/scan"
)

// write renders res to w in the configured format. Output is buffered;
// write flushes before returning.
func write(w io.Writer, c config, res scan.Result) error {
	bw := bufio.NewWriter(w)
	var err error
	switch {
	case c.format == "json" && c.summary:
		err = writeJSON(bw, res.Stats)
	case c.format == "json":
		err = writeJSON(bw, res.Hits(c.search != ""))
	case c.format == "csv":
		err = writeCSV(bw, c, res.Hits(c.search != ""))
	case c.summary:
		writeSummary(bw, c, res.Stats)
	default:
		writeText(bw, w, c, res.Hits(c.search != ""))
	}
	if err != nil {
		return err
	}
	return bw.Flush()
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeCSV(w io.Writer, c config, entries []scan.Entry) error {
	cw := csv.NewWriter(w)
	header := []string{"Path", "Type", "Depth"}
	if c.showSize {
		header = append(header, "Size")
	}
	if c.search != "" {
		header = append(header, "SearchMatch")
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, e := range entries {
		row := []string{e.Path, e.Type, strconv.Itoa(e.Depth)}
		if c.showSize {
			row = append(row, strconv.FormatInt(e.Size, 10))
		}
		if c.search != "" {
			row = append(row, strconv.FormatBool(e.SearchHit))
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

type textStyles struct{ dir, file, match lipgloss.Style }

// newTextStyles colors output only when tty is a terminal and NO_COLOR is
// unset (https://no-color.org).
func newTextStyles(tty io.Writer) textStyles {
	r := lipgloss.NewRenderer(tty)
	if os.Getenv("NO_COLOR") != "" {
		r.SetColorProfile(termenv.Ascii)
	}
	return textStyles{
		dir:   r.NewStyle().Foreground(lipgloss.Color("6")),
		file:  r.NewStyle().Foreground(lipgloss.Color("2")),
		match: r.NewStyle().Foreground(lipgloss.Color("3")),
	}
}

func writeText(w io.Writer, tty io.Writer, c config, entries []scan.Entry) {
	s := newTextStyles(tty)
	for _, e := range entries {
		if e.Type == scan.TypeDir {
			fmt.Fprintln(w, s.dir.Render("[Directory] "+sanitize(e.Path)))
			continue
		}
		line := "[File] " + sanitize(e.Path)
		if c.showSize {
			line += " (" + formatSize(e.Size) + ")"
		}
		fmt.Fprintln(w, s.file.Render(line))
		if e.SearchHit {
			fmt.Fprintln(w, s.match.Render(fmt.Sprintf("   Matches for %q:", c.search)))
			for _, m := range e.Matches {
				fmt.Fprintln(w, s.match.Render(fmt.Sprintf("   - Line %d: %s", m.Line, sanitize(m.Text))))
			}
		}
	}
}

func writeSummary(w io.Writer, c config, st scan.Stats) {
	fmt.Fprintf(w, "Summary:\nTotal Files: %d\nTotal Directories: %d\nTotal Size: %s\nAverage File Size: %s\n",
		st.TotalFiles, st.TotalDirs, formatSize(st.TotalSize), formatSize(st.AverageFileSize))
	if st.LargestFile != "" {
		fmt.Fprintf(w, "Largest File: %s (%s)\n", sanitize(st.LargestFile), formatSize(st.LargestFileSize))
	}

	if len(st.ExtensionCount) > 0 {
		exts := make([]string, 0, len(st.ExtensionCount))
		for ext := range st.ExtensionCount {
			exts = append(exts, ext)
		}
		slices.SortFunc(exts, func(a, b string) int {
			if c := cmp.Compare(st.ExtensionCount[b], st.ExtensionCount[a]); c != 0 {
				return c
			}
			return strings.Compare(a, b)
		})
		fmt.Fprintln(w, "\nFile Extensions:")
		for _, ext := range exts {
			fmt.Fprintf(w, ".%s: %s\n", sanitize(ext), plural(st.ExtensionCount[ext], "file"))
		}
	}

	if c.search != "" {
		fmt.Fprintf(w, "\nSearch Results:\nFound %q in %s\n", c.search, plural(st.SearchMatches, "file"))
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// formatSize renders bytes with binary units: 512 B, 1.5 KB, 3.0 MB.
func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(div), "KMGTPE"[exp])
}

// sanitize makes untrusted text (file names, file contents) safe to print
// to a terminal: control characters, invalid UTF-8 and invisible formatting
// runes such as bidi overrides are replaced with Go escape sequences, so a
// crafted file name can't move the cursor or recolor the screen.
func sanitize(s string) string {
	clean := true
	for _, r := range s {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}

	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size <= 1:
			fmt.Fprintf(&b, "\\x%02x", s[i])
		case unicode.IsPrint(r):
			b.WriteRune(r)
		default:
			q := strconv.QuoteRuneToASCII(r)
			b.WriteString(q[1 : len(q)-1])
		}
		i += size
	}
	return b.String()
}
