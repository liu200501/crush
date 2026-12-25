package model

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/x/ansi"
)

// renderComposerBorder renders the top or bottom edge of the rounded box.
func renderComposerBorder(width int, left, right string, border lipgloss.Style) string {
	if width < 2 {
		return strings.Repeat("─", max(0, width))
	}
	return border.Render(left + strings.Repeat("─", width-2) + right)
}

// padComposerLine fits a line to exactly width display cells, preserving ANSI
// styling and truncating with no ellipsis when it does not fit.
func padComposerLine(line string, width int) string {
	if width <= 0 {
		return ""
	}
	w := ansi.StringWidth(line)
	if w > width {
		return ansi.Truncate(line, width, "")
	}
	return line + strings.Repeat(" ", width-w)
}

// composerContextUsage returns the session's context occupancy and the
// current model's window, or zeros when either is unknown.
func (m *UI) composerContextUsage() (int64, int64) {
	if m.session == nil {
		return 0, 0
	}
	window := m.currentContextWindow()
	if window <= 0 {
		return 0, 0
	}
	return max(0, m.session.PromptTokens+m.session.CompletionTokens), window
}

// formatComposerTokens renders token counts in the compact k/M notation used
// by the context readout.
func formatComposerTokens(n int64) string {
	switch {
	case n >= 1_000_000:
		v := float64(n) / 1_000_000
		if v < 10 {
			return fmt.Sprintf("%.1fM", v)
		}
		return fmt.Sprintf("%.0fM", v)
	case n >= 10_000:
		return fmt.Sprintf("%.0fk", float64(n)/1_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	default:
		return strconv.FormatInt(n, 10)
	}
}

// renderComposerContextBar renders the context occupancy bar with a gradient
// used segment and a right-aligned readout in the free segment.
func (m *UI) renderComposerContextBar(width int) string {
	t := m.com.Styles.Editor.Composer
	if width <= 0 {
		return ""
	}
	used, window := m.composerContextUsage()
	ratio := 0.0
	if window > 0 {
		ratio = min(1, max(0, float64(used)/float64(window)))
	}
	usedWidth := int(math.Round(float64(width) * ratio))
	freeWidth := width - usedWidth

	var out strings.Builder
	if usedWidth > 0 {
		fill := t.BarTrack
		if t.BarFrom != nil && t.BarTo != nil {
			to := t.BarTo
			switch {
			case ratio >= 0.95 && t.BarError != nil:
				to = t.BarError
			case ratio >= 0.80 && t.BarWarning != nil:
				to = t.BarWarning
			}
			ramp := lipgloss.Blend1D(usedWidth, t.BarFrom, to)
			for _, c := range ramp {
				out.WriteString(fill.Background(c).Render(" "))
			}
		} else {
			out.WriteString(fill.Render(strings.Repeat(" ", usedWidth)))
		}
	}
	if freeWidth > 0 {
		readout := ""
		if window > 0 {
			readout = fmt.Sprintf("%s/%s %.1f%%", formatComposerTokens(used), formatComposerTokens(window), ratio*100)
			if ansi.StringWidth(readout) > freeWidth {
				readout = fmt.Sprintf("%.1f%%", ratio*100)
			}
		} else if ansi.StringWidth("窗口未知") <= freeWidth {
			readout = "窗口未知"
		}
		if w := ansi.StringWidth(readout); w <= freeWidth {
			out.WriteString(t.BarTrack.Render(strings.Repeat(" ", freeWidth-w)))
			label := t.BarTrack.Foreground(t.BarTrackText.GetForeground())
			switch {
			case ratio >= 0.95 && t.BarError != nil:
				label = label.Foreground(t.BarError)
			case ratio >= 0.80 && t.BarWarning != nil:
				label = label.Foreground(t.BarWarning)
			}
			out.WriteString(label.Render(readout))
		} else {
			out.WriteString(t.BarTrack.Render(strings.Repeat(" ", freeWidth)))
		}
	}
	return out.String()
}

// renderComposerStatus renders the compact status strip: model, active jobs,
// reasoning effort, mode, and working directory on the left, with the context
// summary right-aligned.
func (m *UI) renderComposerStatus(width int) string {
	if width <= 0 {
		return ""
	}
	t := m.com.Styles.Editor.Composer
	sep := t.StatusDim.Render(" · ")

	var parts []string
	if model, ok := m.currentModel(); ok {
		name := model.CatwalkCfg.Name
		if name == "" {
			name = model.ModelCfg.Model
		}
		if name != "" {
			parts = append(parts, t.StatusText.Render(name))
		}
	}
	if jobs := m.backgroundJobs + m.subAgentsRunning; jobs > 0 {
		parts = append(parts, t.StatusAccent.Render("● ")+t.StatusText.Render(strconv.Itoa(jobs)))
	}
	if model, ok := m.currentModel(); ok && model.CatwalkCfg.CanReason() {
		effort := model.ModelCfg.ReasoningEffort
		if effort == "" {
			effort = model.CatwalkCfg.Reasoning.DefaultEffortLevel
		}
		if effort != "" {
			parts = append(parts, t.StatusText.Render(strings.ToLower(common.FormatReasoningEffort(effort))))
		}
	}
	if mode := m.composerModeLabel(); mode != "" {
		parts = append(parts, t.StatusAccent.Render(mode))
	}
	if m.session != nil && m.session.PromptTokens > 0 {
		hit := float64(m.session.CacheReadTokens) / float64(m.session.PromptTokens) * 100
		parts = append(parts, t.StatusDim.Render("缓存 ")+t.StatusText.Render(fmt.Sprintf("%.1f%%", hit)))
	}
	if m.com.Workspace != nil {
		if cwd := filepath.Base(m.com.Workspace.WorkingDir()); cwd != "" && cwd != "." && cwd != "/" {
			parts = append(parts, t.StatusText.Render(cwd))
		}
	}

	right := ""
	if used, window := m.composerContextUsage(); window > 0 {
		pct := int(math.Round(float64(used) / float64(window) * 100))
		right = t.StatusDim.Render("ctx ") + t.StatusText.Render(fmt.Sprintf(
			"%d%% (%s/%s)", pct, formatComposerTokens(used), formatComposerTokens(window),
		))
	} else {
		unknown := "未知"
		if used > 0 {
			unknown = formatComposerTokens(used) + " / 未知"
		}
		right = t.StatusDim.Render("ctx ") + t.StatusText.Render(unknown)
	}
	left := strings.Join(parts, sep)
	right = ansi.Truncate(right, width, "…")
	leftWidth := ansi.StringWidth(left)
	rightWidth := ansi.StringWidth(right)
	avail := max(0, width-rightWidth)
	if leftWidth > avail {
		left = ansi.Truncate(left, avail, "…")
		leftWidth = ansi.StringWidth(left)
	}
	return left + strings.Repeat(" ", avail-leftWidth) + right
}

// composerModeLabel returns a short label for non-default input modes.
func (m *UI) composerModeLabel() string {
	switch {
	case m.mode == uiInputModePlan:
		return "plan"
	case m.permModeCached() == permission.PermissionModeSysadmin:
		return "sysadmin"
	case m.yoloActive():
		return "yolo"
	default:
		return ""
	}
}

// renderComposerHint renders the interrupt hint while the agent is working.
func (m *UI) renderComposerHint(width int) string {
	if width <= 0 || !m.isAgentBusy() {
		return ""
	}
	hint := "esc 中断"
	if m.isCanceling {
		hint = "中断中…"
	}
	return m.com.Styles.Editor.Composer.Hint.Render(ansi.Truncate(hint, width, ""))
}
