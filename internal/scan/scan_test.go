package scan

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t testing.TB, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func entry(t *testing.T, res Result, name string) Entry {
	t.Helper()
	for _, e := range res.Entries {
		if filepath.Base(e.Path) == name {
			return e
		}
	}
	t.Fatalf("no entry %q", name)
	return Entry{}
}

func TestScanStats(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.go", "12345")
	write(t, dir, "b.GO", "1")
	write(t, dir, ".gitignore", "123")
	write(t, dir, "Makefile", "")
	write(t, dir, "x.tar.gz", "12")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := Scan(dir, Options{MaxDepth: 0})
	if err != nil {
		t.Fatal(err)
	}
	st := res.Stats
	if st.TotalFiles != 5 || st.TotalDirs != 1 || st.TotalSize != 11 || st.AverageFileSize != 2 {
		t.Fatalf("stats %+v", st)
	}
	if filepath.Base(st.LargestFile) != "a.go" || st.LargestFileSize != 5 {
		t.Fatalf("largest %s %d", st.LargestFile, st.LargestFileSize)
	}
	if want := map[string]int{"go": 2, "gz": 1}; !equalMaps(st.ExtensionCount, want) {
		t.Fatalf("extensions %v, want %v", st.ExtensionCount, want)
	}
	if e := entry(t, res, "sub"); e.Type != TypeDir || e.Size != 0 {
		t.Fatalf("dir entry %+v", e)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("warnings %v", res.Warnings)
	}
}

func TestScanEmptyFilesStillHaveLargest(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "empty", "")
	res, err := Scan(dir, Options{MaxDepth: 0})
	if err != nil || res.Stats.LargestFile == "" {
		t.Fatalf("err=%v stats=%+v", err, res.Stats)
	}
}

func equalMaps(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestScanSearch(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "hit.txt", "nope\nfind the needle\nnope\n  needle again  \r\n")
	write(t, dir, "miss.txt", "haystack only\n")
	write(t, dir, "binary.bin", "needle\x00needle")
	write(t, dir, "many.txt", strings.Repeat("needle\n", 20))
	write(t, dir, "wide.txt", "needle "+strings.Repeat("é", 500)+"\n")
	write(t, dir, "huge-line.txt", "needle first\n"+strings.Repeat("x", 2<<20)+"\nneedle after\n")

	res, err := Scan(dir, Options{MaxDepth: 0, Search: "needle"})
	if err != nil {
		t.Fatal(err)
	}

	hit := entry(t, res, "hit.txt")
	if !hit.SearchHit || len(hit.Matches) != 2 || hit.Matches[0] != (Match{2, "find the needle"}) || hit.Matches[1] != (Match{4, "needle again"}) {
		t.Fatalf("hit.txt %+v", hit)
	}
	if entry(t, res, "miss.txt").SearchHit || entry(t, res, "binary.bin").SearchHit {
		t.Fatal("miss.txt or binary.bin matched")
	}
	if m := entry(t, res, "many.txt").Matches; len(m) != DefaultMaxMatches {
		t.Fatalf("many.txt kept %d matches", len(m))
	}
	if m := entry(t, res, "wide.txt").Matches[0].Text; len([]rune(m)) != MaxMatchLen || !strings.HasSuffix(m, "…") {
		t.Fatalf("wide line not clipped to %d runes: %d", MaxMatchLen, len([]rune(m)))
	}
	if m := entry(t, res, "huge-line.txt").Matches; len(m) != 1 || m[0].Line != 1 {
		t.Fatalf("huge-line.txt %+v", m)
	}
	if res.Stats.SearchMatches != 4 {
		t.Fatalf("SearchMatches = %d, want 4", res.Stats.SearchMatches)
	}
	if hits := res.Hits(true); len(hits) != 4 {
		t.Fatalf("Hits(true) = %d entries", len(hits))
	}
	if all := res.Hits(false); len(all) != len(res.Entries) {
		t.Fatal("Hits(false) should return everything")
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("warnings %v", res.Warnings)
	}
}

func TestScanMaxMatches(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "many.txt", strings.Repeat("needle\n", 5))
	res, _ := Scan(dir, Options{MaxDepth: 0, Search: "needle", MaxMatches: 2})
	if m := entry(t, res, "many.txt").Matches; len(m) != 2 {
		t.Fatalf("kept %d matches, want 2", len(m))
	}
}

func TestScanSymlink(t *testing.T) {
	dir := t.TempDir()
	target := write(t, dir, "target.txt", "needle")
	if err := os.Symlink(target, filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	res, err := Scan(dir, Options{MaxDepth: 0, Search: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	if e := entry(t, res, "link"); e.Type != TypeSymlink || e.SearchHit {
		t.Fatalf("symlink entry %+v", e)
	}
}

func TestScanUnreadableFileWarns(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permission bits are not enforced")
	}
	dir := t.TempDir()
	p := write(t, dir, "secret.txt", "needle")
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	res, err := Scan(dir, Options{MaxDepth: 0, Search: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0].Error(), "secret.txt") {
		t.Fatalf("warnings %v", res.Warnings)
	}
	if e := entry(t, res, "secret.txt"); e.SearchHit {
		t.Fatal("unreadable file matched")
	}
}

func TestScanBadRoot(t *testing.T) {
	dir := t.TempDir()
	file := write(t, dir, "f", "")
	for _, root := range []string{filepath.Join(dir, "missing"), file} {
		if _, err := Scan(root, Options{}); err == nil {
			t.Errorf("Scan(%q): expected error", root)
		}
	}
}

func TestClip(t *testing.T) {
	for _, tc := range []struct {
		in   string
		n    int
		want string
	}{
		{"  short  ", 10, "short"},
		{"abcdef", 4, "abc…"},
		{"ééééé", 3, "éé…"},
		{"abc", 3, "abc"},
	} {
		if got := clip(tc.in, tc.n); got != tc.want {
			t.Errorf("clip(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}

func TestExtension(t *testing.T) {
	for in, want := range map[string]string{
		"/a/b.GO": "go", "/a/.gitignore": "", "/a/.env.local": "local", "/a/Makefile": "", "/a/x.tar.gz": "gz",
	} {
		if got := extension(in); got != want {
			t.Errorf("extension(%q) = %q, want %q", in, got, want)
		}
	}
}

func BenchmarkSearchFile(b *testing.B) {
	dir := b.TempDir()
	var buf bytes.Buffer
	for buf.Len() < 8<<20 {
		buf.WriteString("the quick brown fox jumps over the lazy dog\n")
	}
	buf.WriteString("needle\n")
	p := write(b, dir, "big.txt", buf.String())
	b.SetBytes(int64(buf.Len()))
	for b.Loop() {
		if m, err := searchFile(p, []byte("needle"), 5); err != nil || len(m) != 1 {
			b.Fatal(m, err)
		}
	}
}
