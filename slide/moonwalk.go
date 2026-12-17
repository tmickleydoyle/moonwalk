// Package moonwalk walks from a directory up to the filesystem root,
// reporting the entries of every directory along the way.
//
// The package lives in the slide directory for historical reasons:
//
//	import slide "github.com/tmickleydoyle/moonwalk/slide"
package moonwalk

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// WalkFunc is called for each entry of each directory between the start
// directory and the filesystem root. depth is 0 for entries of the start
// directory, 1 for entries of its parent, and so on.
//
// When err is non-nil, info is nil and path names the entry or directory
// that could not be read. The return value controls the walk:
//
//   - nil continues;
//   - fs.SkipDir skips the rest of the current directory and moves to its parent;
//   - fs.SkipAll stops the walk, and Slide returns nil;
//   - any other error stops the walk, and Slide returns it.
type WalkFunc func(path string, info os.FileInfo, depth int, err error) error

var errNotDir = errors.New("not a directory")

// Slide walks from root up to the filesystem root, calling walkFn for every
// entry of every directory in lexical order. Entries are not followed into
// subdirectories, and symlinks are reported, not followed.
//
// root may be relative. It is made absolute, and parents are resolved
// lexically (like "cd .."), so a symlinked start directory walks up through
// the path as written. If root does not exist or is not a directory, walkFn
// is called once with that error.
//
// extension, when non-empty, limits reported files (directories are always
// reported) to names ending in it, case-insensitively. The leading dot is
// optional, and multi-part extensions such as ".tar.gz" work.
//
// maxDepth limits how many parents are visited: 0 reports only the entries
// of root, and a negative value means no limit.
func Slide(root string, walkFn WalkFunc, extension string, maxDepth int) error {
	dir, err := startDir(root)
	if err != nil {
		return stopResult(walkFn(root, nil, 0, err))
	}

	ext := normalizeExt(extension)
	for depth := 0; maxDepth < 0 || depth <= maxDepth; depth++ {
		if err := walkDir(dir, depth, ext, walkFn); err != nil {
			return stopResult(err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break // filesystem root: "/" on Unix, a volume such as C:\ on Windows
		}
		dir = parent
	}
	return nil
}

func startDir(root string) (string, error) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", &fs.PathError{Op: "slide", Path: dir, Err: errNotDir}
	}
	return dir, nil
}

// walkDir reports the entries of one directory. A nil return means "move on
// to the parent"; any other error ends the walk.
func walkDir(dir string, depth int, ext string, walkFn WalkFunc) error {
	// os.ReadDir returns the entries it read before failing, so report the
	// error and still visit what we got.
	entries, err := os.ReadDir(dir)
	if err != nil {
		if err := walkFn(dir, nil, depth, err); err != nil {
			return dirResult(err)
		}
	}

	for _, e := range entries {
		// Filter on the directory entry before Info, which costs an lstat.
		if ext != "" && !e.IsDir() && !strings.HasSuffix(strings.ToLower(e.Name()), ext) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			err = walkFn(path, nil, depth, err)
		} else {
			err = walkFn(path, info, depth, nil)
		}
		if err != nil {
			return dirResult(err)
		}
	}
	return nil
}

func normalizeExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return ext
}

func dirResult(err error) error {
	if errors.Is(err, fs.SkipDir) {
		return nil
	}
	return err
}

func stopResult(err error) error {
	if errors.Is(err, fs.SkipAll) || errors.Is(err, fs.SkipDir) {
		return nil
	}
	return err
}
