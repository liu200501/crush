package model

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/ultraviolet/screen"
)

const draftEditorID = "draft-editor"

// draftSubmitAction asks the UI to close the fullscreen draft editor and
// send the draft as a normal prompt.
type draftSubmitAction struct{}

// draftEditor is a fullscreen, crush-styled editor for long drafts. It shares
// the UI's textarea and attachments so toggling in and out never loses input.
type draftEditor struct {
	ui *UI
}

func newDraftEditor(ui *UI) *draftEditor {
	return &draftEditor{ui: ui}
}

func (d *draftEditor) ID() string { return draftEditorID }

func (d *draftEditor) HandleMsg(msg tea.Msg) dialog.Action {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		switch m.String() {
		case "esc", "alt+esc":
			return dialog.ActionClose{}
		case "enter", "ctrl+enter":
			return draftSubmitAction{}
		}
		_, cmd := d.ui.textarea.Update(m)
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.PasteMsg:
		_, cmd := d.ui.textarea.Update(m)
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.MouseClickMsg:
		e := tea.Mouse(m)
		e.X -= d.ui.layout.editor.Min.X + 1
		e.Y -= d.ui.layout.editor.Min.Y + 2
		_, cmd := d.ui.textarea.Update(tea.MouseClickMsg(e))
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.MouseMotionMsg:
		e := tea.Mouse(m)
		e.X -= d.ui.layout.editor.Min.X + 1
		e.Y -= d.ui.layout.editor.Min.Y + 2
		_, cmd := d.ui.textarea.Update(tea.MouseMotionMsg(e))
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.MouseReleaseMsg:
		e := tea.Mouse(m)
		e.X -= d.ui.layout.editor.Min.X + 1
		e.Y -= d.ui.layout.editor.Min.Y + 2
		_, cmd := d.ui.textarea.Update(tea.MouseReleaseMsg(e))
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.MouseWheelMsg:
		e := tea.Mouse(m)
		e.X -= d.ui.layout.editor.Min.X + 1
		e.Y -= d.ui.layout.editor.Min.Y + 2
		_, cmd := d.ui.textarea.Update(tea.MouseWheelMsg(e))
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	}
	return nil
}

func (d *draftEditor) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	w, h := area.Dx(), area.Dy()
	if w < 4 || h < 6 {
		return nil
	}
	screen.ClearArea(scr, area)

	t := d.ui.com.Styles.Editor.Composer
	border := t.BorderFocused
	inner := w - 2
	lines := []string{renderComposerBorder(w, "╭", "╮", border)}
	lines = append(lines,
		border.Render("│")+padComposerLine(" "+t.StatusAccent.Render("草稿编辑器")+" ", inner)+border.Render("│"),
	)
	if len(d.ui.attachments.List()) > 0 {
		lines = append(lines,
			border.Render("│")+padComposerLine(d.ui.attachments.Render(inner), inner)+border.Render("│"),
		)
	} else {
		lines = append(lines, border.Render("│")+strings.Repeat(" ", inner)+border.Render("│"))
	}

	taLines := strings.Split(d.ui.textarea.View(), "\n")
	for i := 0; i < d.ui.textarea.Height(); i++ {
		line := ""
		if i < len(taLines) {
			line = taLines[i]
		}
		lines = append(lines, border.Render("│")+padComposerLine(line, inner)+border.Render("│"))
	}
	lines = append(lines, renderComposerBorder(w, "╰", "╯", border))
	lines = append(lines, padComposerLine(" "+t.StatusDim.Render("ctrl+j 换行 · esc 收起 · enter 发送 ")+" ", w))
	uv.NewStyledString(strings.Join(lines, "\n")).Draw(scr, area)

	cur := d.ui.textarea.Cursor()
	if cur == nil {
		return nil
	}
	cur.X += area.Min.X + 1
	cur.Y += area.Min.Y + 3 // top border, title, attachments row
	return cur
}

func (m *UI) openDraftEditor() tea.Cmd {
	if m.dialog.ContainsDialog(draftEditorID) {
		return nil
	}
	m.textarea.DynamicHeight = false
	m.textarea.SetWidth(max(1, m.width-2))
	m.textarea.SetHeight(max(1, m.height-5))
	m.textarea.Focus()
	m.dialog.OpenDialog(newDraftEditor(m))
	return m.textarea.Focus()
}

func (m *UI) closeDraftEditor() {
	m.textarea.DynamicHeight = true
	m.textarea.MinHeight = TextareaMinHeight
	m.textarea.MaxHeight = TextareaMaxHeight
	m.textarea.Focus()
	m.updateLayoutAndSize()
}
