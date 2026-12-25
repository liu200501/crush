package model

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/ultraviolet/screen"
	"github.com/charmbracelet/x/ansi"
)

const draftEditorID = "draft-editor"

// draftSubmitAction closes the fullscreen draft editor and sends the draft,
// mirroring dsh-TUI's submitFromEditor.
type draftSubmitAction struct{}

// draftEditor mirrors dsh-TUI's PromptEditor: a fullscreen rounded editor with
// a line-number gutter, live stats, caret position, hints, and send/collapse
// buttons. It shares the UI's textarea so collapsing keeps the draft intact.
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
		case "ctrl+enter":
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
		if action := d.handleButtonClick(m); action != nil {
			return action
		}
		e := tea.Mouse(m)
		e.X -= d.ui.layout.editor.Min.X + 2 // border + padding
		e.Y -= d.ui.layout.editor.Min.Y + 2 // border + title row
		_, cmd := d.ui.textarea.Update(tea.MouseClickMsg(e))
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.MouseMotionMsg:
		e := tea.Mouse(m)
		e.X -= d.ui.layout.editor.Min.X + 2
		e.Y -= d.ui.layout.editor.Min.Y + 2
		_, cmd := d.ui.textarea.Update(tea.MouseMotionMsg(e))
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.MouseReleaseMsg:
		e := tea.Mouse(m)
		e.X -= d.ui.layout.editor.Min.X + 2
		e.Y -= d.ui.layout.editor.Min.Y + 2
		_, cmd := d.ui.textarea.Update(tea.MouseReleaseMsg(e))
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.MouseWheelMsg:
		_, cmd := d.ui.textarea.Update(m)
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	}
	return nil
}

// handleButtonClick handles clicks on the send and collapse buttons in the
// bottom chrome row, returning the matching action or nil.
func (d *draftEditor) handleButtonClick(e tea.MouseClickMsg) dialog.Action {
	if e.Button != uv.MouseLeft || e.Y != d.ui.height-2 {
		return nil
	}
	send := " ⏎ 发送 (Ctrl+Enter) "
	collapse := "收起 (Esc)"
	sendStart := 3 // border + padding + leading space
	collapseStart := sendStart + ansi.StringWidth(send) + 1
	switch {
	case e.X >= sendStart && e.X < sendStart+ansi.StringWidth(send):
		return draftSubmitAction{}
	case e.X >= collapseStart && e.X < collapseStart+ansi.StringWidth(collapse):
		return dialog.ActionClose{}
	}
	return nil
}

// Draw renders dsh-TUI's expanded editor chrome around the fullscreen textarea.
func (d *draftEditor) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	w, h := area.Dx(), area.Dy()
	if w < 8 || h < 7 {
		return nil
	}
	screen.ClearArea(scr, area)

	t := d.ui.com.Styles.Editor.Composer
	border := t.BorderFocused
	inner := w - 2
	bg := lipgloss.NewStyle().Background(d.ui.com.Styles.Background)

	row := func(content string) string {
		return border.Render("│") + " " + bg.Render(padComposerLine(content, max(0, inner-2))) + " " + border.Render("│")
	}
	rightAligned := func(left, right string) string {
		avail := max(0, inner-2-ansi.StringWidth(right))
		return padComposerLine(ansi.Truncate(left, avail, "…"), avail) + right
	}

	value := d.ui.textarea.Value()
	stats := fmt.Sprintf("%d 行・%d 字", strings.Count(value, "\n")+1, len([]rune(value)))
	lines := []string{
		border.Render("╭" + strings.Repeat("─", inner) + "╮"),
		row(rightAligned(
			t.StatusAccent.Bold(true).Render("✎ 草稿编辑"),
			t.StatusDim.Render(stats),
		)),
	}

	taLines := strings.Split(d.ui.textarea.View(), "\n")
	for i := 0; i < d.ui.textarea.Height(); i++ {
		line := ""
		if i < len(taLines) {
			line = taLines[i]
		}
		lines = append(lines, row(line))
	}

	cur := d.ui.textarea.Cursor()
	lineNo, colNo := d.ui.textarea.Line()+1, d.ui.textarea.Column()+1
	lines = append(lines,
		row(rightAligned(
			t.StatusDim.Render(fmt.Sprintf("行 %d · 列 %d", lineNo, colNo)),
			t.StatusDim.Render("Ctrl+Enter 发送 · Esc 收起"),
		)),
		row(rightAligned(
			t.BarTrack.Foreground(t.BarTrackText.GetForeground()).Render(" ⏎ 发送 (Ctrl+Enter) ")+
				" "+t.StatusText.Render("收起 (Esc)"),
			t.StatusDim.Render("滚轮翻动 · 光标行自动跟随"),
		)),
		border.Render("╰"+strings.Repeat("─", inner)+"╯"),
	)

	uv.NewStyledString(strings.Join(lines, "\n")).Draw(scr, area)
	if cur == nil {
		return nil
	}
	cur.X += area.Min.X + 2 // border + padding
	cur.Y += area.Min.Y + 2 // top border + title row
	return cur
}

func (m *UI) openDraftEditor() tea.Cmd {
	if m.dialog.ContainsDialog(draftEditorID) {
		return nil
	}
	// dsh-TUI expanded editor geometry: line-number gutter width tracks the
	// logical line count; editorMaxRows = terminalRows - EDITOR_CHROME_ROWS.
	logicalLines := strings.Count(m.textarea.Value(), "\n") + 1
	noWidth := max(2, len(strconv.Itoa(logicalLines)))
	gutter := noWidth + 3
	t := m.com.Styles.Editor.Composer
	m.textarea.SetPromptFunc(gutter, func(info textarea.PromptInfo) string {
		return t.StatusDim.Render(fmt.Sprintf("%*d", noWidth, info.LineNumber+1)) + "   "
	})
	m.textarea.DynamicHeight = false
	m.textarea.SetWidth(max(1, m.width-4-gutter))
	m.textarea.SetHeight(max(1, m.height-5))
	m.textarea.Focus()
	m.dialog.OpenDialog(newDraftEditor(m))
	return m.textarea.Focus()
}

func (m *UI) closeDraftEditor() {
	m.setEditorPrompt(m.permModeCached())
	m.textarea.DynamicHeight = true
	m.textarea.MinHeight = TextareaMinHeight
	m.textarea.MaxHeight = TextareaMaxHeight
	m.textarea.Focus()
	m.updateLayoutAndSize()
}
