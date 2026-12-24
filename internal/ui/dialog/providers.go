package dialog

import (
	"cmp"
	"fmt"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/list"
	"github.com/charmbracelet/crush/internal/ui/styles"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// ProvidersID is the identifier for the provider picker dialog.
	ProvidersID              = "providers"
	providersDialogMaxWidth  = 56
	providersDialogMaxHeight = 14
)

// Providers represents a dialog for selecting a configured provider before
// choosing a model.
type Providers struct {
	com   *common.Common
	help  help.Model
	list  *list.FilterableList
	input textinput.Model

	keyMap struct {
		Select   key.Binding
		Next     key.Binding
		Previous key.Binding
		UpDown   key.Binding
		Edit     key.Binding
		Add      key.Binding
		Close    key.Binding
	}
}

// ProviderItem represents one configured provider in the picker list.
type ProviderItem struct {
	pickerRow
	id         string
	name       string
	modelCount int
	isCurrent  bool
	t          *styles.Styles
}

var (
	_ Dialog   = (*Providers)(nil)
	_ ListItem = (*ProviderItem)(nil)
)

// NewProviders creates a new provider picker dialog that lists only the
// providers configured in the current configuration (for example the user's
// custom gateway).
func NewProviders(com *common.Common) *Providers {
	p := &Providers{com: com}

	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	p.help = h

	p.list = list.NewFilterableList()
	p.list.Focus()

	p.input = textinput.New()
	p.input.SetVirtualCursor(false)
	p.input.Placeholder = "输入以筛选提供商"
	p.input.SetStyles(com.Styles.TextInput)
	p.input.Focus()

	p.keyMap.Select = key.NewBinding(
		key.WithKeys("enter", "ctrl+y"),
		key.WithHelp("enter", "确认"),
	)
	p.keyMap.Next = key.NewBinding(
		key.WithKeys("down", "ctrl+n"),
		key.WithHelp("↓", "下一项"),
	)
	p.keyMap.Previous = key.NewBinding(
		key.WithKeys("up", "ctrl+p"),
		key.WithHelp("↑", "上一项"),
	)
	p.keyMap.UpDown = upDownKey("choose")
	p.keyMap.Edit = key.NewBinding(
		key.WithKeys("ctrl+e"),
		key.WithHelp("ctrl+e", "编辑"),
	)
	p.keyMap.Add = key.NewBinding(
		key.WithKeys("ctrl+a"),
		key.WithHelp("ctrl+a", "添加"),
	)
	p.keyMap.Close = CloseKey

	p.setItems()
	return p
}

// ID implements Dialog.
func (p *Providers) ID() string {
	return ProvidersID
}

// HandleMsg implements [Dialog].
func (p *Providers) HandleMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, p.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, p.keyMap.Previous):
			p.list.Focus()
			if p.list.IsSelectedFirst() {
				p.list.SelectLast()
				p.list.ScrollToBottom()
				break
			}
			p.list.SelectPrev()
			p.list.ScrollToSelected()
		case key.Matches(msg, p.keyMap.Next):
			p.list.Focus()
			if p.list.IsSelectedLast() {
				p.list.SelectFirst()
				p.list.ScrollToTop()
				break
			}
			p.list.SelectNext()
			p.list.ScrollToSelected()
		case key.Matches(msg, p.keyMap.Add):
			return ActionOpenProviderEditor{}
		case key.Matches(msg, p.keyMap.Edit):
			selectedItem := p.list.SelectedItem()
			if selectedItem == nil {
				break
			}
			providerItem, ok := selectedItem.(*ProviderItem)
			if !ok {
				break
			}
			return ActionOpenProviderEditor{ProviderID: providerItem.id}
		case key.Matches(msg, p.keyMap.Select):
			selectedItem := p.list.SelectedItem()
			if selectedItem == nil {
				break
			}
			providerItem, ok := selectedItem.(*ProviderItem)
			if !ok {
				break
			}
			return ActionSelectProvider{ProviderID: providerItem.id}
		default:
			prevValue := p.input.Value()
			var cmd tea.Cmd
			p.input, cmd = p.input.Update(msg)
			value := p.input.Value()
			if value != prevValue {
				p.list.SetFilter(value)
				p.list.ScrollToTop()
				p.list.SetSelected(0)
			}
			return ActionCmd{cmd}
		}
	}
	return nil
}

// Cursor returns the cursor position relative to the dialog.
func (p *Providers) Cursor() *tea.Cursor {
	return InputCursor(p.com.Styles, p.input.Cursor())
}

// Draw implements [Dialog].
func (p *Providers) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := p.com.Styles
	f := newPickerFrame(t, area, providersDialogMaxWidth, providersDialogMaxHeight, &p.input, &p.help, p)
	f.Title = "切换提供商"
	f.addInput()

	bodyHeight := f.height - f.ChromeHeight() - t.Dialog.List.GetVerticalFrameSize()
	p.list.SetSize(f.innerWidth, min(max(0, bodyHeight), len(p.list.Items())))

	visibleCount := len(p.list.FilteredItems())
	if p.list.Height() >= visibleCount {
		p.list.ScrollToTop()
	} else {
		p.list.ScrollToSelected()
	}
	if p.list.Height() > 0 {
		f.AddPart(t.Dialog.List.Height(p.list.Height()).Render(p.list.Render()))
	}
	view := f.Render()

	cur := p.Cursor()
	DrawCenterCursor(scr, area, view, cur)
	return cur
}

// ShortHelp implements [help.KeyMap].
func (p *Providers) ShortHelp() []key.Binding {
	return dialogHelp(p.keyMap.Select, p.keyMap.Close, p.keyMap.Edit, p.keyMap.Add, p.keyMap.UpDown)
}

// FullHelp implements [help.KeyMap].
func (p *Providers) FullHelp() [][]key.Binding {
	return [][]key.Binding{{
		p.keyMap.Select,
		p.keyMap.Edit,
		p.keyMap.Add,
		p.keyMap.Next,
		p.keyMap.Previous,
		p.keyMap.Close,
	}}
}

func (p *Providers) setItems() {
	cfg := p.com.Config()
	currentProvider := ""
	if cfg != nil {
		currentProvider = cfg.Models[config.SelectedModelTypeLarge].Provider
	}

	var items []list.FilterableItem
	selectedIndex := 0
	if cfg != nil {
		for id, providerCfg := range cfg.Providers.Seq2() {
			if providerCfg.Disable {
				continue
			}
			item := &ProviderItem{
				pickerRow:  newPickerRow(),
				id:         id,
				name:       cmp.Or(providerCfg.Name, id),
				modelCount: len(providerCfg.Models),
				isCurrent:  id == currentProvider,
				t:          p.com.Styles,
			}
			if item.isCurrent {
				selectedIndex = len(items)
			}
			items = append(items, item)
		}
	}

	p.list.SetItems(items...)
	p.list.SetSelected(selectedIndex)
	p.list.ScrollToSelected()
}

// Filter returns the filter value for the provider item.
func (p *ProviderItem) Filter() string {
	return p.name + " " + p.id
}

// ID returns the unique identifier for the provider.
func (p *ProviderItem) ID() string {
	return p.id
}

// Render returns the string representation of the provider item.
func (p *ProviderItem) Render(width int) string {
	info := fmt.Sprintf("%d 个模型", p.modelCount)
	if p.isCurrent {
		info = "当前 · " + info
	}
	return p.render(defaultListItemStyles(p.t), p.name, info, width)
}
