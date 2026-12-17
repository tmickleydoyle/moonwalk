package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/tmickleydoyle/moonwalk/internal/scan"
)

func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// fixture creates tmp/proj/src with a few files and returns src.
func fixture(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "proj", "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"src/main.go":   "package main\n// TODO: fix\n",
		"src/util.go":   "package main\n",
		"README.md":     "# proj\nTODO: docs\n",
		"data.json":     strings.Repeat("x", 2048),
		"src/notes.txt": "nothing here\n",
	} {
		if err := os.WriteFile(filepath.Join(filepath.Dir(src), filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return src
}

func TestRunText(t *testing.T) {
	src := fixture(t)
	code, out, errOut := runCLI(t, "-path", src, "-depth", "1", "-size")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, want := range []string{
		"[File] " + filepath.Join(src, "main.go") + " (",
		"[Directory] " + src,
		"[File] " + filepath.Join(filepath.Dir(src), "data.json") + " (2.0 KB)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Error("colors written to a non-terminal")
	}
}

func TestRunPositionalPathWithTrailingFlags(t *testing.T) {
	src := fixture(t)
	code, out, errOut := runCLI(t, src, "-depth", "0", "-ext", "md")
	if code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("exit %d, out %q, err %s", code, out, errOut)
	}
}

func TestRunSearch(t *testing.T) {
	src := fixture(t)
	code, out, _ := runCLI(t, src, "-search", "TODO", "-depth", "1")
	if code != 0 {
		t.Fatal(code)
	}
	if strings.Contains(out, "[Directory]") || strings.Contains(out, "util.go") {
		t.Errorf("search output should list only hits:\n%s", out)
	}
	for _, want := range []string{"main.go", "README.md", "- Line 2: // TODO: fix", "- Line 2: TODO: docs"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestRunJSON(t *testing.T) {
	src := fixture(t)
	_, out, _ := runCLI(t, src, "-format", "json", "-search", "TODO", "-depth", "1")
	var entries []scan.Entry
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(entries) != 2 || entries[0].Matches[0].Line != 2 {
		t.Fatalf("entries %+v", entries)
	}

	_, out, _ = runCLI(t, src, "-format", "json", "-summary", "-depth", "1")
	var st scan.Stats
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatal(err)
	}
	if st.TotalFiles != 5 || st.ExtensionCount["go"] != 2 {
		t.Fatalf("stats %+v", st)
	}

	_, out, _ = runCLI(t, src, "-format", "json", "-search", "absent", "-depth", "0")
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("no hits should encode as [], got %q", out)
	}
}

func TestRunCSV(t *testing.T) {
	src := fixture(t)
	_, out, _ := runCLI(t, src, "-format", "csv", "-size", "-depth", "0")
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(rows[0], ",") != "Path,Type,Depth,Size" || len(rows) != 4 {
		t.Fatalf("rows %q", rows)
	}
}

func TestRunSummary(t *testing.T) {
	src := fixture(t)
	_, out, _ := runCLI(t, src, "-summary", "-depth", "1", "-search", "TODO")
	for _, want := range []string{"Total Files: 5", "Total Directories: 1", ".go: 2 files\n.json: 1 file\n.md: 1 file\n.txt: 1 file", "Found \"TODO\" in 2 files"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestRunErrors(t *testing.T) {
	src := fixture(t)
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"bad format", []string{"-format", "xml"}, 2, "unknown -format"},
		{"summary csv", []string{"-summary", "-format", "csv"}, 2, "not available with -format csv"},
		{"tui and format", []string{"-tui", "-format", "json"}, 2, "-tui can't be combined"},
		{"two paths", []string{src, src}, 2, "unexpected arguments"},
		{"path twice", []string{"-path", src, src}, 2, "unexpected arguments"},
		{"unknown flag", []string{"-nope"}, 2, "flag provided but not defined"},
		{"missing dir", []string{filepath.Join(src, "missing")}, 1, "missing"},
		{"file as root", []string{filepath.Join(src, "main.go")}, 1, "not a directory"},
		{"tui without tty", []string{"-tui", src}, 1, "needs an interactive terminal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runCLI(t, tc.args...)
			if code != tc.code || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d (want %d), stderr:\n%s", code, tc.code, errOut)
			}
		})
	}
}

func TestRunVersionAndHelp(t *testing.T) {
	if code, out, _ := runCLI(t, "-version"); code != 0 || out != "moonwalk dev\n" {
		t.Fatalf("version: %d %q", code, out)
	}
	if code, _, errOut := runCLI(t, "-h"); code != 0 || !strings.Contains(errOut, "Usage: moonwalk") {
		t.Fatalf("help: %d %q", code, errOut)
	}
}

func TestReportWarningsCaps(t *testing.T) {
	var warnings []error
	for range maxWarnings + 3 {
		warnings = append(warnings, os.ErrPermission)
	}
	var b bytes.Buffer
	reportWarnings(&b, warnings)
	if lines := strings.Count(b.String(), "\n"); lines != maxWarnings+1 || !strings.Contains(b.String(), "3 more") {
		t.Fatalf("got:\n%s", b.String())
	}
}

func TestFormatSize(t *testing.T) {
	for in, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 1536: "1.5 KB", 5 << 20: "5.0 MB", 1 << 40: "1.0 TB"} {
		if got := formatSize(in); got != want {
			t.Errorf("formatSize(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestSanitize(t *testing.T) {
	for in, want := range map[string]string{
		"plain/path.go":     "plain/path.go",
		"héllo wörld 🌙":     "héllo wörld 🌙",
		"evil\x1b[31mred":   "evil\\x1b[31mred",
		"new\nline\ttab":    "new\\nline\\ttab",
		"bidi\u202eexe.txt": "bidi\\u202eexe.txt",
		"bad\xffbyte":       "bad\\xffbyte",
	} {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzSanitize(f *testing.F) {
	for _, s := range []string{"", "ok", "\x1b]0;title\x07", "a\u202eb", "\xff\xfe", "\r\n\t"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := sanitize(s)
		if !utf8.ValidString(out) {
			t.Fatalf("invalid UTF-8 from %q", s)
		}
		for _, r := range out {
			if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
				t.Fatalf("control rune %U survived in %q", r, out)
			}
		}
	})
}

// TUI model tests drive Update directly with synthetic scan results.

func entries(n int) []scan.Entry {
	out := make([]scan.Entry, n)
	for i := range out {
		out[i] = scan.Entry{Path: filepath.Join("/x", "file"+strings.Repeat("a", i%5)+".go"), Type: scan.TypeFile}
	}
	return out
}

func loaded(t *testing.T, c config, es []scan.Entry, w, h int) tuiModel {
	t.Helper()
	m := newTUIModel(c)
	m = step(m, tea.WindowSizeMsg{Width: w, Height: h})
	return step(m, scanDoneMsg{gen: m.gen, res: scan.Result{Entries: es}})
}

func step(m tuiModel, msg tea.Msg) tuiModel {
	next, _ := m.Update(msg)
	return next.(tuiModel)
}

func key(s string) tea.KeyMsg {
	switch s {
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "pgdown":
		return tea.KeyMsg{Type: tea.KeyPgDown}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func checkView(t *testing.T, m tuiModel) {
	t.Helper()
	lines := strings.Split(m.View(), "\n")
	if len(lines) > m.height {
		t.Fatalf("view has %d lines for height %d", len(lines), m.height)
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > m.width {
			t.Fatalf("line wider than %d (%d): %q", m.width, w, l)
		}
	}
	if len(m.visible) > 0 && (m.cursor < m.offset || m.cursor >= m.offset+m.listRows()) {
		t.Fatalf("cursor %d outside window [%d,%d)", m.cursor, m.offset, m.offset+m.listRows())
	}
}

func TestTUINavigationStaysOnScreen(t *testing.T) {
	m := loaded(t, config{path: "/x"}, entries(50), 40, 12)
	checkView(t, m)
	for range 30 {
		m = step(m, key("down"))
		checkView(t, m)
	}
	m = step(m, key("d")) // details shrink the list; the cursor must stay visible
	checkView(t, m)
	m = step(m, key("h"))
	checkView(t, m)
	m = step(m, key("G"))
	if m.cursor != 49 {
		t.Fatalf("G: cursor %d", m.cursor)
	}
	checkView(t, m)
	m = step(m, key("pgdown"))
	if m.cursor != 49 {
		t.Fatalf("pgdown past end: cursor %d", m.cursor)
	}
	m = step(m, key("g"))
	if m.cursor != 0 || m.offset != 0 {
		t.Fatalf("g: cursor %d offset %d", m.cursor, m.offset)
	}
}

func TestTUIEmptyAndTiny(t *testing.T) {
	m := loaded(t, config{path: "/x"}, nil, 20, 3)
	m = step(m, key("G"))
	m = step(m, key("down"))
	if m.cursor != 0 {
		t.Fatalf("cursor %d on empty list", m.cursor)
	}
	if !strings.Contains(m.View(), "No matching files") {
		t.Fatal("empty state not shown")
	}
}

func TestTUILiveFilter(t *testing.T) {
	es := []scan.Entry{
		{Path: "/x/main.go", Type: scan.TypeFile},
		{Path: "/x/café.md", Type: scan.TypeFile},
		{Path: "/x/README.md", Type: scan.TypeFile},
	}
	m := loaded(t, config{path: "/x"}, es, 60, 20)
	m = step(m, key("/"))
	m = step(m, key("q")) // typed into the filter, not quit
	if string(m.query) != "q" || len(m.visible) != 0 {
		t.Fatalf("query %q visible %d", string(m.query), len(m.visible))
	}
	m = step(m, key("backspace"))
	m = step(m, key("caf"))
	m = step(m, key("é"))
	if len(m.visible) != 1 {
		t.Fatalf("live filter: %d visible", len(m.visible))
	}
	m = step(m, key("backspace")) // removes the whole rune é
	if string(m.query) != "caf" {
		t.Fatalf("backspace left %q", string(m.query))
	}
	m = step(m, key("enter"))
	if m.searching || len(m.visible) != 1 {
		t.Fatal("enter should keep the filter")
	}
	m = step(m, key("/"))
	m = step(m, key("esc"))
	if len(m.visible) != 3 || len(m.query) != 0 {
		t.Fatal("esc should clear the filter")
	}
}

func TestTUICtrlCQuitsWhileSearching(t *testing.T) {
	m := loaded(t, config{path: "/x"}, entries(3), 40, 10)
	m = step(m, key("/"))
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c returned no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("ctrl+c did not quit")
	}
}

func TestTUIStaleScanIgnoredAndErrorShown(t *testing.T) {
	m := loaded(t, config{path: "/x"}, entries(3), 40, 10)
	m = step(m, key("r"))
	if !m.loading {
		t.Fatal("r should rescan")
	}
	m = step(m, scanDoneMsg{gen: m.gen - 1, res: scan.Result{Entries: entries(9)}})
	if !m.loading {
		t.Fatal("stale scan result was applied")
	}
	m = step(m, scanDoneMsg{gen: m.gen, err: os.ErrPermission})
	if v := m.View(); !strings.Contains(v, "Error: permission denied") || !strings.Contains(v, "r: retry") {
		t.Fatalf("error view:\n%s", v)
	}
}

func TestTUISearchFlagShowsOnlyHits(t *testing.T) {
	es := []scan.Entry{
		{Path: "/x/a.go", Type: scan.TypeFile, SearchHit: true},
		{Path: "/x/b.go", Type: scan.TypeFile},
		{Path: "/x", Type: scan.TypeDir},
	}
	m := loaded(t, config{path: "/x", search: "TODO"}, es, 60, 20)
	if len(m.visible) != 1 {
		t.Fatalf("%d visible", len(m.visible))
	}
}
