package dialog

import (
	"encoding/json"
	"os"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/ui/common"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// ProviderEditorID is the identifier for the provider edit dialog.
	ProviderEditorID = "provider_editor"

	providerEditorDialogMaxWidth = 78
)

var providerFieldLabels = []string{
	"提供商 ID（字母、数字、-、_；编辑时不可改）",
	"显示名称（可选）",
	"接口地址 Base URL",
	"接口类型（completions / responses / messages，默认 completions）",
	"API Key（可填 $环境变量）",
	"模型列表（逗号分隔；留空表示自动从网关读取）",
}

// ProviderEditor is a small form dialog for adding or editing a custom
// provider directly inside the TUI.
type ProviderEditor struct {
	com        *common.Common
	help       help.Model
	inputs     []textinput.Model
	providerID string
	isNew      bool
	active     int
	err        string

	keyMap struct {
		Next  key.Binding
		Prev  key.Binding
		Save  key.Binding
		Close key.Binding
	}
}

var _ Dialog = (*ProviderEditor)(nil)

// NewProviderEditor creates a provider editor. An empty providerID creates a
// new provider; otherwise the existing provider is loaded for editing.
func NewProviderEditor(com *common.Common, providerID string) *ProviderEditor {
	d := &ProviderEditor{
		com:        com,
		providerID: providerID,
		isNew:      providerID == "",
	}

	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	d.help = h

	values := []string{"", "", "", "completions", "", ""}
	if !d.isNew {
		name, typ, baseURL, apiKey, models := rawProviderValues(providerID)
		values = []string{providerID, name, baseURL, typ, apiKey, strings.Join(models, ", ")}
	}

	for _, val := range values {
		in := textinput.New()
		in.SetVirtualCursor(false)
		in.Prompt = ""
		in.SetStyles(com.Styles.TextInput)
		in.SetValue(val)
		d.inputs = append(d.inputs, in)
	}

	d.active = 0
	if !d.isNew {
		d.active = 1
	}

	d.keyMap.Next = key.NewBinding(
		key.WithKeys("tab", "down"),
		key.WithHelp("tab/↓", "下一项"),
	)
	d.keyMap.Prev = key.NewBinding(
		key.WithKeys("shift+tab", "up"),
		key.WithHelp("shift+tab/↑", "上一项"),
	)
	d.keyMap.Save = key.NewBinding(
		key.WithKeys("enter", "ctrl+s"),
		key.WithHelp("enter", "保存"),
	)
	d.keyMap.Close = escKey("取消")

	d.setFocus()
	return d
}

// rawProviderValues reads the provider block from the global config file so
// templates like $MAGPIE_GATEWAY_KEY and auto-discovered model lists are not
// baked into the form as resolved values.
func rawProviderValues(providerID string) (name, typ, baseURL, apiKey string, models []string) {
	typ = "completions"
	data, err := os.ReadFile(config.GlobalConfig())
	if err != nil {
		return name, typ, baseURL, apiKey, models
	}
	var root struct {
		Providers map[string]struct {
			Name    string `json:"name"`
			Type    string `json:"type"`
			BaseURL string `json:"base_url"`
			APIKey  string `json:"api_key"`
			Models  []struct {
				ID string `json:"id"`
			} `json:"models"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return name, typ, baseURL, apiKey, models
	}
	p, ok := root.Providers[providerID]
	if !ok {
		return name, typ, baseURL, apiKey, models
	}
	if p.Type != "" {
		typ = p.Type
	}
	for _, m := range p.Models {
		if m.ID != "" {
			models = append(models, m.ID)
		}
	}
	return p.Name, typ, p.BaseURL, p.APIKey, models
}

// ID implements Dialog.
func (d *ProviderEditor) ID() string {
	return ProviderEditorID
}

func (d *ProviderEditor) setFocus() {
	for i := range d.inputs {
		if i == d.active {
			d.inputs[i].Focus()
		} else {
			d.inputs[i].Blur()
		}
	}
}

func (d *ProviderEditor) moveField(step int) {
	n := len(d.inputs)
	for i := 0; i < n; i++ {
		d.active = (d.active + step + n) % n
		if d.active == 0 && !d.isNew {
			continue
		}
		break
	}
	d.setFocus()
}

// HandleMsg implements [Dialog].
func (d *ProviderEditor) HandleMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, d.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, d.keyMap.Save):
			return d.save()
		case key.Matches(msg, d.keyMap.Next):
			d.moveField(1)
			return nil
		case key.Matches(msg, d.keyMap.Prev):
			d.moveField(-1)
			return nil
		default:
			var cmd tea.Cmd
			d.inputs[d.active], cmd = d.inputs[d.active].Update(msg)
			d.err = ""
			return ActionCmd{cmd}
		}
	case tea.PasteMsg:
		var cmd tea.Cmd
		d.inputs[d.active], cmd = d.inputs[d.active].Update(msg)
		d.err = ""
		return ActionCmd{cmd}
	}
	return nil
}

func (d *ProviderEditor) save() Action {
	id := strings.TrimSpace(d.inputs[0].Value())
	if !d.isNew {
		id = d.providerID
	}
	if id == "" {
		d.err = "请输入提供商 ID"
		d.active = 0
		d.setFocus()
		return nil
	}
	if !validProviderID(id) {
		d.err = "提供商 ID 只能包含字母、数字、- 和 _"
		if d.isNew {
			d.active = 0
			d.setFocus()
		}
		return nil
	}
	baseURL := strings.TrimSpace(d.inputs[2].Value())
	if baseURL == "" {
		d.err = "请输入接口地址 Base URL"
		d.active = 2
		d.setFocus()
		return nil
	}
	typ := strings.TrimSpace(d.inputs[3].Value())
	if typ == "" {
		typ = "completions"
	}
	switch typ {
	case "completions", "responses", "messages", "openai", "anthropic":
	default:
		d.err = "接口类型请填 completions、responses 或 messages"
		d.active = 3
		d.setFocus()
		return nil
	}

	modelIDs := parseModelIDs(d.inputs[5].Value())
	return ActionSaveProvider{
		ProviderID: id,
		Name:       strings.TrimSpace(d.inputs[1].Value()),
		Type:       typ,
		BaseURL:    baseURL,
		APIKey:     strings.TrimSpace(d.inputs[4].Value()),
		ModelIDs:   modelIDs,
	}
}

func validProviderID(id string) bool {
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return id != ""
}

func parseModelIDs(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	seen := make(map[string]bool, len(fields))
	var out []string
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// Cursor returns the cursor position relative to the dialog.
func (d *ProviderEditor) Cursor() *tea.Cursor {
	return InputCursor(d.com.Styles, d.inputs[d.active].Cursor())
}

// Draw implements [Dialog].
func (d *ProviderEditor) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := d.com.Styles
	width := max(0, min(providerEditorDialogMaxWidth, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	innerWidth := width - t.Dialog.View.GetHorizontalFrameSize()

	for i := range d.inputs {
		sizeDialogInput(t, &d.inputs[i], innerWidth)
	}
	d.help.SetWidth(innerWidth)

	rc := NewRenderContext(t, width)
	rc.Gap = 1
	if d.isNew {
		rc.Title = "添加提供商"
	} else {
		rc.Title = "编辑提供商"
	}
	for i := range d.inputs {
		marker := "  "
		labelStyle := t.Dialog.SecondaryText
		if i == d.active {
			marker = "▸ "
			labelStyle = t.Dialog.PrimaryText
		}
		label := labelStyle.Render(marker + providerFieldLabels[i])
		inputView := t.Dialog.InputPrompt.Render(d.inputs[i].View())
		rc.AddPart(label + "\n" + inputView)
	}
	if d.err != "" {
		errStyle := t.Dialog.TitleError.Margin(0, 1)
		rc.AddPart(errStyle.Width(innerWidth).Render(d.err))
	}
	rc.Help = renderDialogHelp(t, &d.help, d, innerWidth)

	view := rc.Render()
	cur := d.Cursor()
	DrawCenterCursor(scr, area, view, cur)
	return cur
}

// ShortHelp implements [help.KeyMap].
func (d *ProviderEditor) ShortHelp() []key.Binding {
	return []key.Binding{d.keyMap.Save, d.keyMap.Close, d.keyMap.Next, d.keyMap.Prev}
}

// FullHelp implements [help.KeyMap].
func (d *ProviderEditor) FullHelp() [][]key.Binding {
	return [][]key.Binding{{d.keyMap.Save, d.keyMap.Close, d.keyMap.Next, d.keyMap.Prev}}
}

var _ help.KeyMap = (*ProviderEditor)(nil)
