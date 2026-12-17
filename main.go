// Command moonwalk lists the files in every directory from the working
// directory (or -path) up to the filesystem root, with filtering, content
// search, summaries, JSON/CSV output and an interactive TUI.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/mattn/go-isatty"

	"github.com/tmickleydoyle/moonwalk/internal/scan"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = ""

// maxWarnings is how many unreadable paths are listed on stderr.
const maxWarnings = 10

type config struct {
	path        string
	extension   string
	search      string
	format      string
	showSize    bool
	summary     bool
	maxDepth    int
	interactive bool
}

func (c config) options() scan.Options {
	return scan.Options{Extension: c.extension, MaxDepth: c.maxDepth, Search: c.search}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("moonwalk", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var c config
	var showVersion bool
	fs.StringVar(&c.path, "path", "", "directory to start from (default: current directory; may also be the first argument)")
	fs.StringVar(&c.extension, "ext", "", "only list files with this extension, e.g. .go or tar.gz")
	fs.StringVar(&c.search, "search", "", "only list files containing this text, with matching lines")
	fs.StringVar(&c.format, "format", "text", "output format: text, json or csv")
	fs.BoolVar(&c.showSize, "size", false, "show file sizes")
	fs.BoolVar(&c.summary, "summary", false, "show summary statistics instead of the listing")
	fs.IntVar(&c.maxDepth, "depth", -1, "how many parent directories to visit (0 = start directory only, -1 = all)")
	fs.BoolVar(&c.interactive, "tui", false, "browse the results in an interactive terminal UI")
	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), "Usage: moonwalk [flags] [path]\n\nList the files in every directory from path (default: the current directory)\nup to the filesystem root.\n\nFlags:\n")
		fs.PrintDefaults()
	}

	// Parse flags on both sides of the path: "moonwalk ~/src -depth 2".
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if showVersion {
		fmt.Fprintln(stdout, "moonwalk", resolveVersion())
		return 0
	}
	if err := c.resolve(positional); err != nil {
		fmt.Fprintf(stderr, "moonwalk: %v\n\n", err)
		fs.Usage()
		return 2
	}

	if c.interactive {
		if f, ok := stdout.(*os.File); !ok || !isatty.IsTerminal(f.Fd()) && !isatty.IsCygwinTerminal(f.Fd()) {
			fmt.Fprintln(stderr, "moonwalk: -tui needs an interactive terminal")
			return 1
		}
		if err := runTUI(c); err != nil {
			fmt.Fprintf(stderr, "moonwalk: %v\n", err)
			return 1
		}
		return 0
	}

	res, err := scan.Scan(c.path, c.options())
	if err != nil {
		fmt.Fprintf(stderr, "moonwalk: %v\n", err)
		return 1
	}
	if err := write(stdout, c, res); err != nil {
		fmt.Fprintf(stderr, "moonwalk: %v\n", err)
		return 1
	}
	reportWarnings(stderr, res.Warnings)
	return 0
}

// resolve fills defaults and rejects invalid flag combinations.
func (c *config) resolve(rest []string) error {
	if len(rest) > 0 {
		if c.path != "" || len(rest) > 1 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(rest, " "))
		}
		c.path = rest[0]
	}
	if c.path == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		c.path = wd
	}
	switch {
	case c.format != "text" && c.format != "json" && c.format != "csv":
		return fmt.Errorf("unknown -format %q (want text, json or csv)", c.format)
	case c.summary && c.format == "csv":
		return errors.New("-summary is not available with -format csv")
	case c.interactive && (c.summary || c.format != "text"):
		return errors.New("-tui can't be combined with -summary or -format")
	}
	return nil
}

func reportWarnings(w io.Writer, warnings []error) {
	for i, err := range warnings {
		if i == maxWarnings {
			fmt.Fprintf(w, "moonwalk: warning: %d more paths could not be read\n", len(warnings)-maxWarnings)
			return
		}
		fmt.Fprintf(w, "moonwalk: warning: %s\n", sanitize(err.Error()))
	}
}

func resolveVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
