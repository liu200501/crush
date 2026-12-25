package dialog

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
	uv "github.com/charmbracelet/ultraviolet"
)

// SessionRenameID identifies the session rename dialog.
const SessionRenameID = "session_rename"

const sessionRenameMaxWidth = 60

// SessionRenameAction carries the new title for the current session.
type SessionRenameAction struct {
	Title string
}

// SessionRename prompts for a new title for the current session.
type SessionRename struct {
	com    *common.Common
	help   help.Model
	input  textinput.Model
	keyMap struct {
		Confirm key.Binding
		Close   key.Binding
	}
}

var _ Dialog = (*SessionRename)(nil)

func NewSessionRename(com *common.Common, title string) *SessionRename {
	d := &SessionRename{com: com}
	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	d.help = h

	d.input = textinput.New()
	d.input.SetVirtualCursor(false)
	d.input.SetStyles(com.Styles.TextInput)
	d.input.SetValue(title)
	d.input.CursorEnd()
	d.input.Focus()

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
	return [][]key.Binding{{d.keyMap.Confirm, d.keyMap.Close}}
}

func (d *SessionRename) HandleMsg(msg tea.Msg) Action {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(m, d.keyMap.Close):
			return ActionClose{}
		case key.Matches(m, d.keyMap.Confirm):
			title := strings.TrimSpace(d.input.Value())
			if title == "" {
				return nil
			}
			return SessionRenameAction{Title: title}
		default:
			var cmd tea.Cmd
			d.input, cmd = d.input.Update(m)
			return ActionCmd{Cmd: cmd}
		}
	case tea.PasteMsg:
		var cmd tea.Cmd
		d.input, cmd = d.input.Update(m)
		return ActionCmd{Cmd: cmd}
	}
	return nil
}

func (d *SessionRename) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := d.com.Styles
	width := max(0, min(sessionRenameMaxWidth, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	innerWidth := width - t.Dialog.View.GetHorizontalFrameSize()

	sizeDialogInput(t, &d.input, innerWidth)
	d.help.SetWidth(innerWidth)

	rc := NewRenderContext(t, width)
	rc.Title = "重命名会话"
	rc.AddPart(t.Dialog.InputPrompt.Render(d.input.View()))
	rc.Help = renderDialogHelp(t, &d.help, d, innerWidth)

	view := rc.Render()
	cur := InputCursor(t, d.input.Cursor())
	DrawCenterCursor(scr, area, view, cur)
	return cur
}
