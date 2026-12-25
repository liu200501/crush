package model

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/ui/common"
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
	ui      *UI
	noWidth int
}

func newDraftEditor(ui *UI, noWidth int) *draftEditor {
	return &draftEditor{ui: ui, noWidth: noWidth}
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
		var cmd tea.Cmd
		d.ui.textarea, cmd = d.ui.textarea.Update(m)
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.PasteMsg:
		var cmd tea.Cmd
		d.ui.textarea, cmd = d.ui.textarea.Update(m)
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case tea.MouseClickMsg:
		if action := d.handleButtonClick(m); action != nil {
			return action
		}
		if m.Button == uv.MouseLeft {
			x, y := m.X-2, m.Y-2 // border + padding / title row
			if x >= 0 && y >= 0 && y < d.ui.textarea.Height() {
				d.ui.textareaMouseSelecting = true
				d.ui.textarea.BeginSelection(x, y)
			}
		}
	case tea.MouseMotionMsg:
		if d.ui.textareaMouseSelecting {
			d.ui.textarea.ExtendSelection(m.X-2, m.Y-2)
		}
	case tea.MouseReleaseMsg:
		if d.ui.textareaMouseSelecting {
			d.ui.textarea.EndSelection()
			d.ui.textareaMouseSelecting = false
		}
	case tea.MouseWheelMsg:
		var cmd tea.Cmd
		d.ui.textarea, cmd = d.ui.textarea.Update(m)
		if cmd != nil {
			return dialog.ActionCmd{Cmd: cmd}
		}
	case common.CoalescedWheelMsg:
		mouse := m.Mouse
		if m.DeltaY > 0 {
			mouse.Button = tea.MouseWheelDown
		} else if m.DeltaY < 0 {
			mouse.Button = tea.MouseWheelUp
		}
		var cmd tea.Cmd
		d.ui.textarea, cmd = d.ui.textarea.Update(tea.MouseWheelMsg(mouse))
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
	sendStart := 2 // border + padding
	collapseStart := sendStart + ansi.StringWidth(send) + 1
	switch {
	case e.X >= sendStart && e.X < sendStart+ansi.StringWidth(send):
		return draftSubmitAction{}
	case e.X >= collapseStart && e.X < collapseStart+ansi.StringWidth(collapse):
		return dialog.ActionClose{}
	}
	return nil
}

// syncGutter keeps the line-number gutter width in step with the current
// logical line count, as dsh-TUI recomputes editorNoWidth on every render.
func (d *draftEditor) syncGutter() {
	logicalLines := strings.Count(d.ui.textarea.Value(), "\n") + 1
	noWidth := max(2, len(strconv.Itoa(logicalLines)))
	if noWidth == d.noWidth {
		return
	}
	d.noWidth = noWidth
	t := d.ui.com.Styles.Editor.Composer
	d.ui.textarea.SetPromptFunc(noWidth+3, func(info textarea.PromptInfo) string {
		return t.StatusDim.Render(fmt.Sprintf("%*d", noWidth, info.LineNumber+1)) + "   "
	})
	d.ui.textarea.SetWidth(max(1, d.ui.width-4))
}

// Draw renders dsh-TUI's expanded editor chrome around the fullscreen textarea.
func (d *draftEditor) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	w, h := area.Dx(), area.Dy()
	if w < 8 || h < 7 {
		return nil
	}
	d.syncGutter()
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
		right = ansi.Truncate(right, max(0, inner-2), "")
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
	t := m.com.Styles.Editor.Composer
	m.textarea.SetPromptFunc(noWidth+3, func(info textarea.PromptInfo) string {
		return t.StatusDim.Render(fmt.Sprintf("%*d", noWidth, info.LineNumber+1)) + "   "
	})
	m.textarea.DynamicHeight = false
	m.textarea.MaxHeight = 0 // dsh-TUI has no 15-line cap in the expanded editor
	m.textarea.SetWidth(max(1, m.width-4))
	m.textarea.SetHeight(max(1, m.height-5))
	m.focus = uiFocusEditor
	m.chat.Blur()
	m.textarea.Focus()
	m.dialog.OpenDialog(newDraftEditor(m, noWidth))
	return nil
}

func (m *UI) closeDraftEditor() {
	m.setEditorPrompt(m.permModeCached())
	m.textarea.DynamicHeight = true
	m.textarea.MinHeight = TextareaMinHeight
	m.textarea.MaxHeight = TextareaMaxHeight
	m.textarea.SetHeight(TextareaMinHeight)
	m.textarea.Focus()
	m.updateLayoutAndSize()
}
