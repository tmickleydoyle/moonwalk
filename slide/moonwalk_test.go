package moonwalk

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
)

type visit struct {
	path  string
	depth int
	err   bool
}

// tree builds root/a/b with a few files and returns root.
func tree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, p := range []string{"a/b/one.go", "a/b/Two.GO", "a/b/notes.txt", "a/b/pkg.tar.gz", "a/three.go", "a/README.md", "four.go"} {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func collect(t *testing.T, start, ext string, depth int) []visit {
	t.Helper()
	var got []visit
	err := Slide(start, func(path string, info os.FileInfo, d int, err error) error {
		if err == nil && info == nil {
			t.Fatalf("nil info without error for %s", path)
		}
		got = append(got, visit{path, d, err != nil})
		return nil
	}, ext, depth)
	if err != nil {
		t.Fatalf("Slide: %v", err)
	}
	return got
}

func paths(root string, vs []visit) []string {
	var out []string
	for _, v := range vs {
		rel, _ := filepath.Rel(root, v.path)
		out = append(out, filepath.ToSlash(rel))
	}
	return out
}

func TestSlideOrderAndDepth(t *testing.T) {
	root := tree(t)
	got := collect(t, filepath.Join(root, "a", "b"), "", 2)
	want := []string{
		"a/b/Two.GO", "a/b/notes.txt", "a/b/one.go", "a/b/pkg.tar.gz",
		"a/README.md", "a/b", "a/three.go",
		"a", "four.go",
	}
	if p := paths(root, got); !slices.Equal(p, want) {
		t.Fatalf("got  %q\nwant %q", p, want)
	}
	depthOf := map[string]int{filepath.Join(root, "a", "b"): 0, filepath.Join(root, "a"): 1, root: 2}
	for _, v := range got {
		if want := depthOf[filepath.Dir(v.path)]; v.depth != want {
			t.Errorf("%s: depth %d, want %d", v.path, v.depth, want)
		}
	}
}

func TestSlideDepthZero(t *testing.T) {
	root := tree(t)
	if got := collect(t, filepath.Join(root, "a", "b"), "", 0); len(got) != 4 {
		t.Fatalf("depth 0 visited %d entries, want 4: %v", len(got), got)
	}
}

func TestSlideExtension(t *testing.T) {
	root := tree(t)
	start := filepath.Join(root, "a", "b")
	for _, tc := range []struct {
		ext  string
		want []string
	}{
		{"go", []string{"a/b/Two.GO", "a/b/one.go", "a/b", "a/three.go", "a", "four.go"}},
		{".GO", []string{"a/b/Two.GO", "a/b/one.go", "a/b", "a/three.go", "a", "four.go"}},
		{"tar.gz", []string{"a/b/pkg.tar.gz", "a/b", "a"}},
		{" .md ", []string{"a/README.md", "a/b", "a"}},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			if got := paths(root, collect(t, start, tc.ext, 2)); !slices.Equal(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSlideRelativeRoot(t *testing.T) {
	root := tree(t)
	t.Chdir(filepath.Join(root, "a"))
	got := collect(t, "b", "", 1)
	if len(got) == 0 || !filepath.IsAbs(got[0].path) {
		t.Fatalf("relative root produced %v", got)
	}
	// Resolve symlinks (macOS /var -> /private/var) before comparing.
	last, _ := filepath.EvalSymlinks(filepath.Dir(got[len(got)-1].path))
	want, _ := filepath.EvalSymlinks(filepath.Join(root, "a"))
	if last != want {
		t.Fatalf("did not walk past the relative path: last dir %s, want %s", last, want)
	}
}

func fsRoot(path string) string {
	return filepath.VolumeName(path) + string(filepath.Separator)
}

func TestSlideReachesFilesystemRoot(t *testing.T) {
	root := tree(t)
	var lastDir string
	err := Slide(root, func(path string, _ os.FileInfo, _ int, err error) error {
		if err == nil {
			lastDir = filepath.Dir(path)
		}
		return nil
	}, "", -1)
	if err != nil {
		t.Fatal(err)
	}
	if want := fsRoot(root); lastDir != want {
		t.Fatalf("last directory = %q, want filesystem root %q", lastDir, want)
	}
}

func TestSlideFromFilesystemRoot(t *testing.T) {
	r := fsRoot(t.TempDir())
	got := collect(t, r, "", 5)
	if len(got) == 0 {
		t.Fatal("no entries listed for the filesystem root")
	}
	for _, v := range got {
		if v.depth != 0 || filepath.Dir(v.path) != r {
			t.Fatalf("unexpected visit %+v", v)
		}
	}
}

func TestSlideControl(t *testing.T) {
	root := tree(t)
	start := filepath.Join(root, "a", "b")
	boom := errors.New("boom")

	t.Run("SkipDir moves to parent", func(t *testing.T) {
		var got []string
		err := Slide(start, func(path string, _ os.FileInfo, depth int, _ error) error {
			got = append(got, filepath.Base(path))
			if depth == 0 {
				return fs.SkipDir
			}
			return nil
		}, "", 1)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"Two.GO", "README.md", "b", "three.go"}; !slices.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
	t.Run("SkipAll stops cleanly", func(t *testing.T) {
		n := 0
		err := Slide(start, func(string, os.FileInfo, int, error) error { n++; return fs.SkipAll }, "", -1)
		if err != nil || n != 1 {
			t.Fatalf("err=%v visits=%d", err, n)
		}
	})
	t.Run("error stops and is returned", func(t *testing.T) {
		n := 0
		err := Slide(start, func(string, os.FileInfo, int, error) error { n++; return boom }, "", -1)
		if !errors.Is(err, boom) || n != 1 {
			t.Fatalf("err=%v visits=%d", err, n)
		}
	})
}

func TestSlideBadRoot(t *testing.T) {
	root := tree(t)
	for name, start := range map[string]string{
		"missing": filepath.Join(root, "nope"),
		"file":    filepath.Join(root, "four.go"),
	} {
		t.Run(name, func(t *testing.T) {
			var calls []visit
			err := Slide(start, func(path string, info os.FileInfo, d int, err error) error {
				if info != nil {
					t.Errorf("info should be nil on error")
				}
				calls = append(calls, visit{path, d, err != nil})
				return err
			}, "", -1)
			if err == nil || len(calls) != 1 || !calls[0].err || calls[0].path != start {
				t.Fatalf("err=%v calls=%v", err, calls)
			}
		})
	}
}

func TestSlideUnreadableParent(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permission bits are not enforced")
	}
	root := tree(t)
	a := filepath.Join(root, "a")
	// Traversable but not listable.
	if err := os.Chmod(a, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(a, 0o755) })

	got := collect(t, filepath.Join(a, "b"), "", 2)
	var sawErr, sawRoot bool
	for _, v := range got {
		sawErr = sawErr || (v.err && v.path == a)
		sawRoot = sawRoot || filepath.Dir(v.path) == root
	}
	if !sawErr || !sawRoot {
		t.Fatalf("want an error for %s and the walk to continue to %s: %v", a, root, got)
	}
}

func BenchmarkSlide(b *testing.B) {
	dir := b.TempDir()
	for i := range 1000 {
		name := filepath.Join(dir, "f"+strconv.Itoa(i)+".go")
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		_ = Slide(dir, func(string, os.FileInfo, int, error) error { return nil }, "", 0)
	}
}

func BenchmarkSlideFiltered(b *testing.B) {
	dir := b.TempDir()
	for i := range 1000 {
		name := filepath.Join(dir, "f"+strconv.Itoa(i)+".txt")
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		_ = Slide(dir, func(string, os.FileInfo, int, error) error { return nil }, ".go", 0)
	}
}
