package frontend

import (
	"image"

	euiimage "github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
)

// buildSettingsRow renders one row. actionWidth comes from the panel geometry
// so every row reserves the same space for its control; the label and
// description wrap inside what is left instead of stretching the row wider
// than the panel, which used to push the control out of view entirely.
func (u *shellUI) buildSettingsRow(
	model settingsRowModel,
	actionWidth int,
) *widget.Container {
	design := u.design
	// A compact panel is too narrow to seat a label and its control side by
	// side — a phone leaves the copy barely any width once the nav rail and
	// the control have taken theirs — so the row stacks instead, which is
	// also what a handset settings list looks like.
	sliderValueWidth := design.px(56)
	sliderWidth := design.px(150)
	logicalWidth, _ := u.logicalViewportSize()
	if logicalWidth < 600 {
		sliderWidth = design.px(110)
	}
	if model.slider != nil {
		actionWidth = max(actionWidth, sliderWidth+design.Space.S+sliderValueWidth)
	}
	stacked := u.settingsRowStacks(design, actionWidth)
	if stacked {
		actionWidth = u.settingsCopyWidth(design, actionWidth)
		sliderWidth = max(design.px(64), actionWidth-sliderValueWidth-design.Space.S)
	}
	copyWidth := u.settingsCopyWidth(design, actionWidth)
	actionLabelWidth := actionWidth - 2*design.Space.S
	var rowLayout widget.Layouter = widget.NewAnchorLayout()
	minHeight := design.px(58)
	if stacked {
		minHeight = design.px(50)
		rowLayout = widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Padding(&widget.Insets{
				Left:   design.Space.M,
				Right:  design.Space.M,
				Top:    design.Space.S,
				Bottom: design.Space.S,
			}),
			widget.RowLayoutOpts.Spacing(design.Space.XS),
		)
	}
	row := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(design.Components.ControlGroup),
		widget.ContainerOpts.Layout(rowLayout),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
			widget.WidgetOpts.MinSize(0, minHeight),
		),
	)
	// Where the copy and the control sit depends on whether the row stacks.
	var copyLayout, actionLayout any = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
		Padding: &widget.Insets{
			Left:  design.Space.M,
			Right: actionWidth + design.Space.L,
		},
	}, widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
		Padding:            &widget.Insets{Right: design.Space.XS},
	}
	if stacked {
		copyLayout = widget.RowLayoutData{Stretch: true}
		actionLayout = widget.RowLayoutData{Stretch: true}
	}
	copyBlock := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(design.Space.XXS),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(copyLayout)),
	)
	copyBlock.AddChild(design.wrappedText(
		fitWordsToWidth(u.owner.tr(model.label), design.Type.Strong, copyWidth),
		design.Type.Strong,
		design.Palette.Text,
		copyWidth,
		nil,
	))
	if !u.compact {
		copyBlock.AddChild(
			design.wrappedText(
				fitWordsToWidth(u.owner.tr(model.description), design.Type.Caption, copyWidth),
				design.Type.Caption,
				design.Palette.TextMuted,
				copyWidth,
				nil,
			),
		)
	}
	row.AddChild(copyBlock)

	if model.dropdown != nil {
		dropdownModel := model.dropdown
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
		dropdown := widget.NewListComboButton(
			widget.ListComboButtonOpts.Entries(entries),
			widget.ListComboButtonOpts.InitialEntry(initial),
			widget.ListComboButtonOpts.MaxContentHeight(design.px(148)),
			widget.ListComboButtonOpts.WidgetOpts(
				widget.WidgetOpts.MinSize(actionWidth, design.px(32)),
				widget.WidgetOpts.LayoutData(actionLayout),
			),
			widget.ListComboButtonOpts.ButtonParams(&widget.ButtonParams{
				Image: buttonImages(
					design.Components.ControlGroup,
					design.Components.Dropdown,
					design.Components.Dropdown,
					design.Components.Dropdown,
					design.Components.ControlGroup,
				),
				TextColor: design.Components.CommandButton.Text,
				TextFace:  design.Type.Strong,
				TextPadding: &widget.Insets{
					Left: design.Space.S, Right: design.Space.S,
				},
				TextPosition: &widget.TextPositioning{
					HTextPosition: widget.TextPositionEnd,
					VTextPosition: widget.TextPositionCenter,
				},
				MinSize: &image.Point{X: actionWidth, Y: design.px(32)},
			}),
			widget.ListComboButtonOpts.ListParams(&widget.ListParams{
				ScrollContainerImage: &widget.ScrollContainerImage{
					Idle:     design.Components.Dropdown,
					Disabled: design.Components.Dropdown,
					Mask:     design.Components.Scroll.Mask,
				},
				Slider: &widget.SliderParams{
					TrackImage: &widget.SliderTrackImage{
						Idle:     trackIdle,
						Hover:    trackHover,
						Disabled: trackIdle,
					},
					HandleImage:   design.Components.SliderHandle,
					MinHandleSize: &handleSize,
					TrackPadding:  &widget.Insets{Left: trackPadding, Right: trackPadding},
				},
				EntryFace: design.Type.Body,
				EntryColor: &widget.ListEntryColor{
					Unselected:                 design.Palette.Text,
					Selected:                   design.Palette.Text,
					DisabledUnselected:         design.Palette.TextDisabled,
					DisabledSelected:           design.Palette.TextDisabled,
					SelectingBackground:        design.Palette.SurfaceHover,
					SelectedBackground:         design.Palette.AccentSoft,
					FocusedBackground:          design.Palette.SurfaceHover,
					SelectingFocusedBackground: design.Palette.AccentSoft,
					SelectedFocusedBackground:  design.Palette.AccentSoft,
					DisabledSelectedBackground: design.Palette.Surface,
				},
				EntryTextPadding: &widget.Insets{
					Left:   design.Space.S,
					Top:    design.Space.XS,
					Right:  design.Space.S,
					Bottom: design.Space.XS,
				},
				MinSize: &image.Point{X: actionWidth},
			}),
			widget.ListComboButtonOpts.EntryLabelFunc(buttonLabel, entryLabel),
			widget.ListComboButtonOpts.EntrySelectedHandler(
				func(args *widget.ListComboButtonEntrySelectedEventArgs) {
					index, ok := args.Entry.(int)
					if !ok {
						return
					}
					u.owner.buttonHaptic()
					dropdownModel.apply(index)
				},
			),
		)
		dropdown.GetWidget().Disabled = model.disabled
		row.AddChild(dropdown)
		u.settingsDropdowns = append(u.settingsDropdowns, settingsDropdownBinding{
			dropdown: dropdown,
			model:    dropdownModel,
		})
		return row
	}

	if model.slider != nil {
		sliderModel := model.slider
		current := clampInt(sliderModel.value(), sliderModel.min, sliderModel.max)
		valueLabel := widget.NewText(
			widget.TextOpts.Text(sliderModel.format(current), design.Type.Strong, design.Palette.Text),
			widget.TextOpts.Position(widget.TextPositionEnd, widget.TextPositionCenter),
			widget.TextOpts.WidgetOpts(
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}),
				widget.WidgetOpts.MinSize(sliderValueWidth, 0),
			),
		)
		slider := widget.NewSlider(
			widget.SliderOpts.Direction(widget.DirectionHorizontal),
			widget.SliderOpts.MinMax(sliderModel.min, sliderModel.max),
			widget.SliderOpts.InitialCurrent(current),
			widget.SliderOpts.Images(design.Components.SliderTrack, design.Components.SliderHandle),
			widget.SliderOpts.FixedHandleSize(design.px(14)),
			widget.SliderOpts.PageSizeFunc(func() int { return 1 }),
			widget.SliderOpts.ChangedHandler(func(args *widget.SliderChangedEventArgs) {
				sliderModel.apply(args.Current)
				applied := clampInt(sliderModel.value(), sliderModel.min, sliderModel.max)
				if applied != args.Slider.Current {
					args.Slider.Current = applied
				}
				valueLabel.Label = sliderModel.format(applied)
			}),
			widget.SliderOpts.WidgetOpts(
				widget.WidgetOpts.MinSize(sliderWidth, design.px(22)),
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}),
			),
		)
		slider.GetWidget().Disabled = model.disabled
		sliderGroup := widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewRowLayout(
				widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
				widget.RowLayoutOpts.Spacing(design.Space.S),
			)),
			widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(actionLayout)),
		)
		sliderGroup.AddChild(slider, valueLabel)
		row.AddChild(sliderGroup)
		u.settingsSliders = append(u.settingsSliders, settingsSliderBinding{
			slider: slider,
			label:  valueLabel,
			model:  sliderModel,
		})
		return row
	}

	if model.action == nil {
		// Match the trailing inset of the neighboring button labels.
		valueColumn := widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
			widget.ContainerOpts.WidgetOpts(
				widget.WidgetOpts.LayoutData(actionLayout),
				widget.WidgetOpts.MinSize(actionWidth, 0),
			),
		)
		valueColumn.AddChild(widget.NewText(
			widget.TextOpts.Text(
				fitTextToWidth(u.owner.tr(model.value), design.Type.Strong, actionLabelWidth),
				design.Type.Strong,
				design.Palette.TextMuted,
			),
			widget.TextOpts.Position(widget.TextPositionEnd, widget.TextPositionCenter),
			widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionEnd,
				VerticalPosition:   widget.AnchorLayoutPositionCenter,
				Padding:            &widget.Insets{Right: design.Components.SubtleButton.Padding.Right},
			})),
		))
		row.AddChild(valueColumn)
		return row
	}

	action := model.action
	valueButton := design.button(
		fitTextToWidth(u.owner.tr(model.value), design.Type.Strong, actionLabelWidth),
		design.Components.SubtleButton,
		design.Type.Strong,
		actionWidth,
		design.px(32),
		widget.TextPositionEnd,
		func() {
			action()
			u.panelSignature = ""
		},
	)
	valueButton.GetWidget().Disabled = model.disabled
	valueButton.GetWidget().LayoutData = actionLayout
	row.AddChild(valueButton)
	return row
}
