package dialog

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// SessionRenameID identifies the session rename dialog.
const SessionRenameID = "session_rename"

// SessionRenameAction carries the new title for the current session.
type SessionRenameAction struct {
	Title string
}

// SessionRename prompts for a new title for the current session. It uses a
// rune-based single-line editor with explicit horizontal scrolling so long
// (especially CJK) titles never get cut off or lose cursor movement.
type SessionRename struct {
	com    *common.Common
	help   help.Model
	value  []rune
	pos    int
	width  int
	keyMap struct {
		Confirm key.Binding
		Close   key.Binding
	}
}

var _ Dialog = (*SessionRename)(nil)

func NewSessionRename(com *common.Common, title string) *SessionRename {
	d := &SessionRename{
		com:   com,
		value: []rune(title),
	}
	d.pos = len(d.value)
	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	d.help = h

	d.keyMap.Confirm = key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "save"),
	)
	d.keyMap.Close = cancelKey
	return d
}

func (d *SessionRename) ID() string { return SessionRenameID }

func (d *SessionRename) ShortHelp() []key.Binding {
	return []key.Binding{d.keyMap.Confirm, d.keyMap.Close}
}

func (d *SessionRename) FullHelp() [][]key.Binding {
	return [][]key.Binding{d.ShortHelp()}
}

func (d *SessionRename) insert(text string) {
	if text == "" {
		return
	}
	var runes []rune
	for _, r := range text {
		if r < ' ' || r == 0x7f {
			continue
		}
		runes = append(runes, r)
	}
	if len(runes) == 0 {
		return
	}
	next := make([]rune, 0, len(d.value)+len(runes))
	next = append(next, d.value[:d.pos]...)
	next = append(next, runes...)
	next = append(next, d.value[d.pos:]...)
	d.value = next
	d.pos += len(runes)
}

func (d *SessionRename) HandleMsg(msg tea.Msg) Action {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(m, d.keyMap.Close):
			return ActionClose{}
		case key.Matches(m, d.keyMap.Confirm):
			title := strings.TrimSpace(string(d.value))
			if title == "" {
				return nil
			}
			return SessionRenameAction{Title: title}
		case m.String() == "left":
			if d.pos > 0 {
				d.pos--
			}
		case m.String() == "right":
			if d.pos < len(d.value) {
				d.pos++
			}
		case m.String() == "home" || m.String() == "ctrl+a":
			d.pos = 0
		case m.String() == "end" || m.String() == "ctrl+e":
			d.pos = len(d.value)
		case m.String() == "backspace" || m.String() == "ctrl+h":
			if d.pos > 0 {
				d.value = append(d.value[:d.pos-1], d.value[d.pos:]...)
				d.pos--
			}
		case m.String() == "delete":
			if d.pos < len(d.value) {
				d.value = append(d.value[:d.pos], d.value[d.pos+1:]...)
			}
		case m.String() == "ctrl+u":
			d.value = append([]rune{}, d.value[d.pos:]...)
			d.pos = 0
		case m.String() == "ctrl+k":
			d.value = append([]rune{}, d.value[:d.pos]...)
		case m.Mod&^(tea.ModShift|tea.ModCapsLock) == 0 && m.Text != "":
			d.insert(m.Text)
		}
	case tea.PasteMsg:
		d.insert(m.Content)
	}
	return nil
}

// renderInput renders the visible horizontal window of the title and returns
// the cursor's column within the input.
func (d *SessionRename) renderInput() (string, int) {
	t := d.com.Styles
	limit := max(1, d.width)
	widths := make([]int, len(d.value))
	for i, r := range d.value {
		widths[i] = max(1, ansi.StringWidth(string(r)))
	}
	cursorCol := 0
	for i := 0; i < d.pos && i < len(widths); i++ {
		cursorCol += widths[i]
	}

	start, startCol := 0, 0
	for start < d.pos && cursorCol-startCol > limit-1 {
		startCol += widths[start]
		start++
	}
	end, endCol := start, 0
	for end < len(d.value) && endCol+widths[end] <= limit {
		endCol += widths[end]
		end++
	}
	if end <= d.pos && d.pos < len(d.value) {
		end = d.pos + 1
		endCol += widths[d.pos]
	}

	cursorStyle := lipgloss.NewStyle().
		Background(t.TextInput.Cursor.Color).
		Foreground(t.Background)
	textStyle := t.TextInput.Focused.Text
	var b strings.Builder
	for i := start; i < end; i++ {
		ch := string(d.value[i])
		if i == d.pos {
			b.WriteString(cursorStyle.Render(ch))
		} else {
			b.WriteString(textStyle.Render(ch))
		}
	}
	if d.pos == end && ansi.StringWidth(b.String()) < limit {
		b.WriteString(cursorStyle.Render(" "))
	}
	if pad := limit - ansi.StringWidth(b.String()); pad > 0 {
		b.WriteString(strings.Repeat(" ", pad))
	}
	return b.String(), cursorCol - startCol
}

func (d *SessionRename) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := d.com.Styles
	width := max(0, min(100, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	innerWidth := width - t.Dialog.View.GetHorizontalFrameSize()
	d.width = max(1, innerWidth-t.Dialog.InputPrompt.GetHorizontalFrameSize()-2)

	d.help.SetWidth(innerWidth)
	rc := NewRenderContext(t, width)
	rc.Title = "重命名会话"
	input, cursorX := d.renderInput()
	rc.AddPart(t.Dialog.InputPrompt.Render(input))
	rc.Help = renderDialogHelp(t, &d.help, d, innerWidth)

	view := rc.Render()
	cur := InputCursor(t, tea.NewCursor(cursorX, 0))
	DrawCenterCursor(scr, area, view, cur)
	return cur
}
