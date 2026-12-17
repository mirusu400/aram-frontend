package frontend

import (
	"image"

	euiimage "github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type settingsDropdown struct {
	*widget.SelectComboButton
	widget.Focuser
	list *widget.List
}

func (u *shellUI) settingsDropdownOpen() bool {
	for _, binding := range u.settingsDropdowns {
		if binding.dropdown.ContentVisible() {
			return true
		}
	}
	return false
}

func (d *settingsDropdown) GetWidget() *widget.Widget {
	return d.SelectComboButton.GetWidget()
}

func (d *settingsDropdown) Focus(focused bool) {
	d.Focuser.Focus(focused)
	d.GetWidget().FireFocusEvent(d, focused, image.Pt(-1, -1))
	if !focused {
		d.SetContentVisible(false)
	}
}

func (d *settingsDropdown) SetSelectedEntry(entry any) {
	d.SelectComboButton.SetSelectedEntry(entry)
	d.list.SetSelectedEntry(entry)
}

func (d *settingsDropdown) Update(update *widget.UpdateObject) {
	d.SelectComboButton.Update(update)
	if d.list.IsFocused() != d.ContentVisible() {
		d.list.Focus(d.ContentVisible())
	}
	if d.GetWidget().Disabled || (!d.IsFocused() && !d.ContentVisible()) {
		return
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
		d.SetContentVisible(true)
		d.list.FocusNext()
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
		d.SetContentVisible(true)
		d.list.FocusPrevious()
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeySpace):
		if d.ContentVisible() {
			before := d.list.SelectedEntry()
			d.list.SelectFocused()
			if d.list.SelectedEntry() == before {
				d.SetContentVisible(false)
			}
		} else {
			d.SetContentVisible(true)
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape), inpututil.IsKeyJustPressed(ebiten.KeyTab):
		d.SetContentVisible(false)
	}
}

// The combo uses the list's rectangle for drawing, outside clicks and hit testing.
type settingsOptionList struct {
	*widget.List
	button     *settingsDropdown
	ui         *shellUI
	lastLayout image.Rectangle
}

func (l *settingsOptionList) SetLocation(preferred image.Rectangle) {
	var bounds image.Rectangle
	if l.ui.settingsScroll != nil && l.ui.settingsNavScroll != nil {
		bounds = l.ui.settingsScroll.ViewRect()
		bounds.Min.Y = l.ui.settingsNavScroll.ViewRect().Min.Y
	}
	l.List.SetLocation(settingsOptionRect(l.button.GetWidget().Rect, bounds, preferred.Dy()))
}

func (l *settingsOptionList) RequestRelayout() {
	// The combo requests its default position below the button each frame.
	if rect := l.GetWidget().Rect; rect != l.lastLayout {
		l.lastLayout = rect
		l.List.RequestRelayout()
	}
}

func settingsOptionRect(anchor, bounds image.Rectangle, height int) image.Rectangle {
	const gap = 2
	top := anchor.Max.Y + gap
	if !bounds.Empty() {
		top = clampInt(top, bounds.Min.Y, bounds.Max.Y)
		bottom := clampInt(anchor.Min.Y-gap, bounds.Min.Y, bounds.Max.Y)
		above, below := bottom-bounds.Min.Y, bounds.Max.Y-top
		if height > below && above > below {
			height = min(height, above)
			top = bottom - height
		} else {
			height = min(height, below)
		}
	}
	return image.Rect(anchor.Min.X, top, anchor.Max.X, top+height)
}

func (u *shellUI) newSettingsDropdown(dropdownModel *settingsDropdownModel, actionWidth, actionLabelWidth int, actionLayout any) *settingsDropdown {
	design := u.design
	entries := make([]any, dropdownModel.count)
	for index := range entries {
		entries[index] = index
	}
	initial := clampInt(dropdownModel.value(), 0, dropdownModel.count-1)
	label := func(entry any) string {
		index, _ := entry.(int)
		return dropdownModel.label(index)
	}
	// Keep full option names readable inside the open list, including its scrollbar.
	handleSize := design.px(24)
	trackPadding := design.px(3)
	entryWidth := actionLabelWidth - handleSize - 2*trackPadding
	entryLabel := func(entry any) string {
		return wrapOptionLabel(label(entry), design.Type.Body, entryWidth)
	}
	buttonLabel := func(entry any) string {
		return fitTextToWidth(label(entry), design.Type.Strong, actionLabelWidth)
	}
	trackIdle := euiimage.NewNineSliceColor(design.Palette.Border)
	trackHover := euiimage.NewNineSliceColor(design.Palette.BorderStrong)
	dropdown := &settingsDropdown{}
	list := widget.NewList(
		widget.ListOpts.Entries(entries),
		widget.ListOpts.EntryLabelFunc(entryLabel),
		widget.ListOpts.EntryFontFace(design.Type.Body),
		widget.ListOpts.EntryTextPadding(&widget.Insets{
			Left: design.Space.S, Right: design.Space.S,
			Top: design.Space.XS, Bottom: design.Space.XS,
		}),
		widget.ListOpts.EntryColor(&widget.ListEntryColor{
			Unselected: design.Palette.Text, Selected: design.Palette.Text,
			DisabledUnselected: design.Palette.TextDisabled, DisabledSelected: design.Palette.TextDisabled,
			SelectingBackground: design.Palette.SurfaceHover, SelectedBackground: design.Palette.AccentSoft,
			FocusedBackground: design.Palette.SurfaceHover, SelectingFocusedBackground: design.Palette.AccentSoft,
			SelectedFocusedBackground: design.Palette.AccentSoft, DisabledSelectedBackground: design.Palette.Surface,
		}),
		widget.ListOpts.ScrollContainerImage(&widget.ScrollContainerImage{
			Idle: design.Components.Dropdown, Disabled: design.Components.Dropdown, Mask: design.Components.Scroll.Mask,
		}),
		widget.ListOpts.SliderParams(&widget.SliderParams{
			TrackImage:  &widget.SliderTrackImage{Idle: trackIdle, Hover: trackHover, Disabled: trackIdle},
			HandleImage: design.Components.SliderHandle, MinHandleSize: &handleSize,
			TrackPadding: &widget.Insets{Left: trackPadding, Right: trackPadding},
		}),
		widget.ListOpts.HideHorizontalSlider(),
		widget.ListOpts.AllowReselect(),
		widget.ListOpts.DisableDefaultKeys(true),
		widget.ListOpts.EntrySelectedHandler(func(args *widget.ListEntrySelectedEventArgs) {
			if !dropdown.ContentVisible() {
				return
			}
			dropdown.SetContentVisible(false)
			index := args.Entry.(int)
			if index != dropdownModel.value() {
				dropdown.SetSelectedEntry(index)
				u.owner.buttonHaptic()
				dropdownModel.apply(index)
			}
		}),
	)
	list.GetWidget().SetTheme(design.Theme)
	list.Validate()
	dropdown.list = list
	options := &settingsOptionList{List: list, button: dropdown, ui: u}
	dropdown.SelectComboButton = widget.NewSelectComboButton(
		widget.SelectComboButtonOpts.EntryLabelFunc(buttonLabel),
		widget.SelectComboButtonOpts.ComboButtonOpts(
			widget.ComboButtonOpts.Content(options),
			widget.ComboButtonOpts.MaxContentHeight(design.px(148)),
			widget.ComboButtonOpts.ButtonOpts(
				func(b *widget.Button) { dropdown.Focuser = b },
				widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.MinSize(actionWidth, design.px(32)), widget.WidgetOpts.LayoutData(actionLayout)),
				widget.ButtonOpts.Image(buttonImages(design.Components.ControlGroup, design.Components.Dropdown,
					design.Components.Dropdown, design.Components.Dropdown, design.Components.ControlGroup)),
				widget.ButtonOpts.Text("", design.Type.Strong, design.Components.CommandButton.Text),
				widget.ButtonOpts.TextPadding(&widget.Insets{Left: design.Space.S, Right: design.Space.S}),
				widget.ButtonOpts.DisableDefaultKeys(),
			),
		),
	)
	dropdown.Validate()
	dropdown.SetSelectedEntry(initial)

	return dropdown
}
