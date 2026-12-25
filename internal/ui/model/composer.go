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

// formatComposerTokens mirrors dsh-TUI's formatTokenCount.
func formatComposerTokens(n int64) string {
	value := max(0, int(math.Round(float64(n))))
	switch {
	case value < 1_000:
		return strconv.Itoa(value)
	case value < 1_000_000:
		decimals := 0
		if value < 10_000 {
			decimals = 1
		}
		return fmt.Sprintf("%.*fk", decimals, float64(value)/1_000)
	default:
		decimals := 0
		if value < 10_000_000 {
			decimals = 1
		}
		return fmt.Sprintf("%.*fm", decimals, float64(value)/1_000_000)
	}
}

// formatComposerContextUsage mirrors dsh-TUI's formatContextUsage (compact).
func formatComposerContextUsage(used, window int64) string {
	if window <= 0 {
		return ""
	}
	safeUsed := max(0, used)
	pct := math.Min(999, float64(safeUsed)/float64(window)*100)
	percentText := fmt.Sprintf("%.0f%%", pct)
	if pct < 10 {
		percentText = fmt.Sprintf("%.1f%%", pct)
	}
	return fmt.Sprintf("%s (%s/%s)", percentText,
		formatComposerTokens(safeUsed), formatComposerTokens(window))
}

// formatComposerCacheRate mirrors dsh-TUI's formatCacheHitRate:
// cacheRead / (input + cacheRead + cacheWrite) * 100, one decimal.
func formatComposerCacheRate(input, cacheRead, cacheWrite int64) (string, bool) {
	total := input + cacheRead + cacheWrite
	if total <= 0 {
		return "", false
	}
	return fmt.Sprintf("%.1f%%", float64(cacheRead)/float64(total)*100), true
}

// composerCacheRate mirrors dsh-TUI's formatCacheHitRateFor with scope
// 'both' degrading to 'session' below CACHE_SCOPE_NARROW_COLUMNS (80).
func (m *UI) composerCacheRate(width int) string {
	if m.session == nil {
		return ""
	}
	request := ""
	if m.session.LastCacheHitRate > 0 {
		request = fmt.Sprintf("%.1f%%", m.session.LastCacheHitRate*100)
	}
	session, ok := formatComposerCacheRate(
		m.session.CacheInputTokens, m.session.CacheReadTokens, m.session.CacheCreationTokens,
	)
	if !ok {
		return ""
	}
	if width < 80 {
		return session
	}
	if request == "" {
		return ""
	}
	return request + "/" + session
}

// renderComposerContextBar renders dsh-TUI's segmented context bar: a blue
// ramp over the occupied columns, and the right-aligned readout ladder inside
// the free segment. An unknown window leaves a plain track with no readout.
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
			for _, c := range lipgloss.Blend1D(usedWidth, t.BarFrom, to) {
				out.WriteString(fill.Background(c).Render(" "))
			}
		} else {
			out.WriteString(fill.Render(strings.Repeat(" ", usedWidth)))
		}
	}
	if freeWidth > 0 {
		readout := ""
		if window > 0 {
			// dsh-TUI contextBarReadout: widest option first.
			readout = fmt.Sprintf("%s/%s %.1f%%",
				formatComposerTokens(used), formatComposerTokens(window), ratio*100)
			if ansi.StringWidth(readout) > freeWidth {
				readout = fmt.Sprintf("%.1f%%", ratio*100)
			}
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
// reasoning effort, cache hit rate, cwd on the left, ctx on the right.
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
	if cacheRate := m.composerCacheRate(width); cacheRate != "" {
		parts = append(parts, t.StatusDim.Render("缓存 ")+t.StatusText.Render(cacheRate))
	}
	if m.com.Workspace != nil {
		if cwd := filepath.Base(m.com.Workspace.WorkingDir()); cwd != "" && cwd != "." && cwd != "/" {
			parts = append(parts, t.StatusText.Render(cwd))
		}
	}
	if mode := m.composerModeLabel(); mode != "" {
		parts = append(parts, t.StatusAccent.Render(mode))
	}

	right := ""
	if used, window := m.composerContextUsage(); window > 0 {
		right = t.StatusDim.Render("ctx ") + t.StatusText.Render(formatComposerContextUsage(used, window))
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
