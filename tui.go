package main

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/tmickleydoyle/moonwalk/internal/scan"
)

// maxIndent caps depth indentation so far-up ancestors stay readable.
const maxIndent = 10

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FAFAFA")).Background(lipgloss.Color("#7D56F4")).Padding(0, 1)
	searchStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FAFAFA")).Background(lipgloss.Color("#FF5F87")).Padding(0, 1)
	fileStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#04B575"))
	dirStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#7D56F4")).Bold(true)
	selectedStyle = lipgloss.NewStyle().Background(lipgloss.Color("#874BFD")).Foreground(lipgloss.Color("#FAFAFA"))
	helpStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#626262"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5F87")).Bold(true)
)

type tuiModel struct {
	cfg config

	gen     int // incremented per scan so stale results are dropped
	loading bool
	err     error
	res     scan.Result
	visible []scan.Entry

	cursor, offset int
	width, height  int

	showDetails bool
	showPath    bool
	showHelp    bool
	searching   bool
	query       []rune
}

type scanDoneMsg struct {
	gen int
	res scan.Result
	err error
}

func newTUIModel(c config) tuiModel {
	return tuiModel{cfg: c, loading: true, showPath: true}
}

func runTUI(c config) error {
	_, err := tea.NewProgram(newTUIModel(c), tea.WithAltScreen()).Run()
	return err
}

func (m tuiModel) Init() tea.Cmd { return m.scanCmd() }

func (m tuiModel) scanCmd() tea.Cmd {
	gen, path, opts := m.gen, m.cfg.path, m.cfg.options()
	return func() tea.Msg {
		res, err := scan.Scan(path, opts)
		return scanDoneMsg{gen: gen, res: res, err: err}
	}
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case scanDoneMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		m.loading, m.res, m.err = false, msg.res, msg.err
		m.refilter()
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		if m.searching {
			m.updateSearch(msg)
			break
		}
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "up", "k":
			m.cursor--
		case "down", "j":
			m.cursor++
		case "pgup":
			m.cursor -= m.listRows()
		case "pgdown":
			m.cursor += m.listRows()
		case "home", "g":
			m.cursor = 0
		case "end", "G":
			m.cursor = len(m.visible) - 1
		case "d":
			m.showDetails = !m.showDetails
		case "p":
			m.showPath = !m.showPath
		case "h", "?":
			m.showHelp = !m.showHelp
		case "/":
			m.searching = true
		case "r":
			m.gen++
			m.loading, m.err = true, nil
			return m, m.scanCmd()
		}
	}
	m.clamp()
	return m, nil
}

func (m *tuiModel) updateSearch(msg tea.KeyMsg) {
	switch msg.Type {
	case tea.KeyEnter:
		m.searching = false
		return
	case tea.KeyEsc:
		m.searching, m.query = false, nil
	case tea.KeyBackspace:
		if len(m.query) > 0 {
			m.query = m.query[:len(m.query)-1]
		}
	case tea.KeyRunes, tea.KeySpace:
		m.query = append(m.query, msg.Runes...)
	default:
		return
	}
	m.refilter()
}

// refilter applies the -search flag and the live name filter, and resets
// the cursor.
func (m *tuiModel) refilter() {
	q := strings.ToLower(string(m.query))
	m.visible = m.visible[:0:0]
	for _, e := range m.res.Hits(m.cfg.search != "") {
		if q == "" || strings.Contains(strings.ToLower(filepath.Base(e.Path)), q) {
			m.visible = append(m.visible, e)
		}
	}
	m.cursor, m.offset = 0, 0
}

// chromeRows is the number of non-list lines View draws; listRows and View
// must agree on it so the cursor never scrolls off screen.
func (m tuiModel) chromeRows() int {
	n := 3 // title, blank line, footer blank line
	if m.showPath {
		n++
	}
	if m.searching {
		n += 2
	}
	if m.showDetails {
		n += 2
	}
	if m.showHelp {
		n += 4
	} else {
		n++
	}
	return n
}

func (m tuiModel) listRows() int {
	return max(1, m.height-m.chromeRows())
}

func (m *tuiModel) clamp() {
	m.cursor = max(0, min(m.cursor, len(m.visible)-1))
	rows := m.listRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	m.offset = max(0, min(m.offset, len(m.visible)-rows))
}

func (m tuiModel) View() string {
	var b strings.Builder
	title := "MoonWalk"
	if m.cfg.search != "" {
		title += fmt.Sprintf(" - files containing %q", sanitize(m.cfg.search))
	}
	b.WriteString(m.fit(titleStyle.Render(title)) + "\n")
	if m.showPath {
		b.WriteString(m.fit(helpStyle.Render("📁 "+sanitize(m.cfg.path))) + "\n")
	}
	b.WriteString("\n")

	switch {
	case m.loading:
		b.WriteString("🌙 Walking to the root...\n\n" + helpStyle.Render("q: quit"))
		return b.String()
	case m.err != nil:
		b.WriteString(m.fit(errorStyle.Render("Error: "+sanitize(m.err.Error()))) + "\n\n" + helpStyle.Render("r: retry | q: quit"))
		return b.String()
	}

	if m.searching {
		b.WriteString(m.fit(searchStyle.Render("Search: "+sanitize(string(m.query))+"█")) + "\n\n")
	}
	if m.showDetails {
		st := m.res.Stats
		line := fmt.Sprintf("Files: %d | Dirs: %d | Size: %s", st.TotalFiles, st.TotalDirs, formatSize(st.TotalSize))
		if m.cfg.search != "" {
			line += fmt.Sprintf(" | Matches: %d", st.SearchMatches)
		}
		if n := len(m.res.Warnings); n > 0 {
			line += fmt.Sprintf(" | Unreadable: %d", n)
		}
		b.WriteString(m.fit(line) + "\n\n")
	}

	rows := m.listRows()
	if len(m.visible) == 0 {
		b.WriteString(m.fit(helpStyle.Render("No matching files")) + "\n")
		rows--
	}
	end := min(m.offset+rows, len(m.visible))
	for i := m.offset; i < end; i++ {
		b.WriteString(m.renderEntry(m.visible[i], i == m.cursor) + "\n")
	}
	for i := end - m.offset; i < rows; i++ {
		b.WriteString("\n")
	}

	b.WriteString("\n")
	switch {
	case m.showHelp:
		b.WriteString(m.fit(helpStyle.Render("Navigation: ↑/↓ or j/k | PgUp/PgDn | g/G: top/bottom")) + "\n")
		b.WriteString(m.fit(helpStyle.Render("Actions: /: filter by name | d: details | p: path | r: rescan")) + "\n")
		b.WriteString(m.fit(helpStyle.Render("Other: h/?: toggle help | q: quit")) + "\n")
		b.WriteString(m.fit(helpStyle.Render(fmt.Sprintf("%d of %d shown", len(m.visible), len(m.res.Entries)))))
	case m.searching:
		b.WriteString(m.fit(helpStyle.Render("Type to filter | Enter: keep filter | Esc: clear")))
	default:
		b.WriteString(m.fit(helpStyle.Render("↑/↓: move | /: filter | d: details | p: path | r: rescan | h: help | q: quit")))
	}
	return b.String()
}

func (m tuiModel) renderEntry(e scan.Entry, selected bool) string {
	name := sanitize(filepath.Base(e.Path))
	if selected && m.showPath {
		name = sanitize(e.Path)
	}

	var line string
	if e.Type == scan.TypeDir {
		line = "📁 " + dirStyle.Render(name)
	} else {
		icon := fileIcon(e.Path)
		if e.SearchHit {
			icon = "🔍"
		}
		line = icon + " " + fileStyle.Render(name)
		if m.cfg.showSize || m.showDetails {
			line += " (" + formatSize(e.Size) + ")"
		}
	}
	line = strings.Repeat("  ", min(e.Depth, maxIndent)) + line

	if selected {
		line = selectedStyle.Render(ansi.Strip(line))
	}
	return m.fit(line)
}

// fit truncates a rendered line to the terminal width so it never wraps.
func (m tuiModel) fit(s string) string {
	if m.width <= 0 {
		return s
	}
	return ansi.Truncate(s, m.width, "…")
}

// fileIcon picks an icon by extension. All icons are single code points
// without variation selectors so terminals agree on their width.
func fileIcon(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "🐹"
	case ".js", ".ts", ".jsx", ".tsx":
		return "🟨"
	case ".py":
		return "🐍"
	case ".md":
		return "📝"
	case ".json", ".yml", ".yaml", ".toml":
		return "🔧"
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp":
		return "🎨"
	default:
		return "📄"
	}
}
