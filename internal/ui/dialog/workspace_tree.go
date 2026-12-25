package dialog

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// WorkspaceTreeID identifies the folder-tree workspace picker.
const WorkspaceTreeID = "workspace_tree"

// WorkspaceOpenAction asks the UI to open a new crush in the chosen directory.
type WorkspaceOpenAction struct {
	Dir string
}

// WorkspaceTreeLoadedMsg carries directory children loaded off the Update path.
type WorkspaceTreeLoadedMsg struct {
	Path    string
	Entries []string
	Err     error
}

type workspaceNode struct {
	path     string
	name     string
	depth    int
	expanded bool
	loaded   bool
	loading  bool
	children []*workspaceNode
}

// WorkspaceTree is a folder-tree picker for switching workspaces.
type WorkspaceTree struct {
	com        *common.Common
	help       help.Model
	root       *workspaceNode
	visible    []*workspaceNode
	focus      int
	currentDir string
	keyMap     struct {
		Up, Down, Expand, Collapse, Open, Close key.Binding
	}
}

var _ Dialog = (*WorkspaceTree)(nil)

// LoadWorkspaceChildren lists immediate subdirectories of path.
func LoadWorkspaceChildren(path string) WorkspaceTreeLoadedMsg {
	entries, err := os.ReadDir(path)
	if err != nil {
		return WorkspaceTreeLoadedMsg{Path: path, Err: err}
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" {
			continue
		}
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	return WorkspaceTreeLoadedMsg{Path: path, Entries: names}
}

func NewWorkspaceTree(com *common.Common, currentDir string) *WorkspaceTree {
	rootPath := filepath.Dir(currentDir)
	if rootPath == currentDir || rootPath == "." {
		rootPath = currentDir
	}
	d := &WorkspaceTree{
		com:        com,
		currentDir: filepath.Clean(currentDir),
		root: &workspaceNode{
			path:     rootPath,
			name:     rootPath,
			expanded: true,
		},
	}
	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	d.help = h

	d.keyMap.Up = key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑", "up"))
	d.keyMap.Down = key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓", "down"))
	d.keyMap.Expand = key.NewBinding(key.WithKeys("right", "space"), key.WithHelp("→", "expand"))
	d.keyMap.Collapse = key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "collapse"))
	d.keyMap.Open = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open"))
	d.keyMap.Close = cancelKey
	d.rebuildVisible()
	return d
}

func (d *WorkspaceTree) ID() string { return WorkspaceTreeID }

func (d *WorkspaceTree) RootPath() string { return d.root.path }

func (d *WorkspaceTree) ShortHelp() []key.Binding {
	return []key.Binding{d.keyMap.Up, d.keyMap.Down, d.keyMap.Expand, d.keyMap.Collapse, d.keyMap.Open, d.keyMap.Close}
}

func (d *WorkspaceTree) FullHelp() [][]key.Binding {
	return [][]key.Binding{d.ShortHelp()}
}

func (d *WorkspaceTree) rebuildVisible() {
	d.visible = d.visible[:0]
	var walk func(*workspaceNode)
	walk = func(n *workspaceNode) {
		d.visible = append(d.visible, n)
		if n.expanded {
			for _, c := range n.children {
				walk(c)
			}
		}
	}
	walk(d.root)
	if d.focus >= len(d.visible) {
		d.focus = max(0, len(d.visible)-1)
	}
}

func (d *WorkspaceTree) find(path string) *workspaceNode {
	for _, n := range d.visible {
		if n.path == path {
			return n
		}
	}
	return nil
}

func (d *WorkspaceTree) HandleMsg(msg tea.Msg) Action {
	switch m := msg.(type) {
	case WorkspaceTreeLoadedMsg:
		if n := d.find(m.Path); n != nil {
			n.loaded = true
			n.loading = false
			n.children = n.children[:0]
			for _, name := range m.Entries {
				path := filepath.Join(n.path, name)
				child := &workspaceNode{path: path, name: name, depth: n.depth + 1}
				if path == d.currentDir || strings.HasPrefix(d.currentDir, path+string(filepath.Separator)) {
					child.expanded = true
				}
				n.children = append(n.children, child)
			}
			d.rebuildVisible()
		}
		return nil
	case tea.KeyPressMsg:
		switch {
		case key.Matches(m, d.keyMap.Close):
			return ActionClose{}
		case key.Matches(m, d.keyMap.Up):
			d.focus = max(0, d.focus-1)
		case key.Matches(m, d.keyMap.Down):
			d.focus = min(len(d.visible)-1, d.focus+1)
		case key.Matches(m, d.keyMap.Expand):
			if n := d.visible[d.focus]; !n.loaded {
				if !n.loading {
					n.loading = true
					path := n.path
					return ActionCmd{Cmd: func() tea.Msg { return LoadWorkspaceChildren(path) }}
				}
			} else if len(n.children) > 0 {
				n.expanded = true
				d.rebuildVisible()
			}
		case key.Matches(m, d.keyMap.Collapse):
			if n := d.visible[d.focus]; n.expanded {
				n.expanded = false
				d.rebuildVisible()
			} else if n.depth > 0 {
				parent := d.find(filepath.Dir(n.path))
				if parent != nil {
					d.focus = indexOfNode(d.visible, parent)
				}
			}
		case key.Matches(m, d.keyMap.Open):
			if n := d.visible[d.focus]; n != nil {
				return WorkspaceOpenAction{Dir: n.path}
			}
		}
	}
	return nil
}

func indexOfNode(nodes []*workspaceNode, target *workspaceNode) int {
	for i, n := range nodes {
		if n == target {
			return i
		}
	}
	return 0
}

func (d *WorkspaceTree) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := d.com.Styles
	width := max(0, min(70, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	height := max(0, min(20, area.Dy()-t.Dialog.View.GetVerticalBorderSize()))
	innerWidth := width - t.Dialog.View.GetHorizontalFrameSize()
	innerHeight := height - t.Dialog.View.GetVerticalFrameSize()

	d.help.SetWidth(innerWidth)
	rc := NewRenderContext(t, width)
	rc.Title = "切换工作区"

	window := max(1, innerHeight-3)
	start := 0
	if d.focus >= window {
		start = d.focus - window + 1
	}
	end := min(len(d.visible), start+window)
	var rows []string
	for i := start; i < end; i++ {
		n := d.visible[i]
		prefix := ""
		if n.depth > 0 {
			prefix = strings.Repeat("  ", n.depth-1) + "└─ "
		}
		icon := "▸"
		if n.expanded {
			icon = "▾"
		}
		label := prefix + icon + " " + n.name
		if n.path == d.currentDir {
			label += " ●"
		}
		if i == d.focus {
			label = t.Editor.Composer.StatusAccent.Bold(true).Render("> " + label)
		} else {
			label = t.Editor.Composer.StatusText.Render("  " + label)
		}
		rows = append(rows, padDialogLine(label, innerWidth))
	}
	rc.AddPart(strings.Join(rows, "\n"))
	rc.Help = renderDialogHelp(t, &d.help, d, innerWidth)

	view := rc.Render()
	DrawCenter(scr, area, view)
	return nil
}

func padDialogLine(line string, width int) string {
	if width <= 0 {
		return ""
	}
	if w := lipgloss.Width(line); w > width {
		return ansi.Truncate(line, width, "")
	}
	return line + strings.Repeat(" ", width-lipgloss.Width(line))
}
