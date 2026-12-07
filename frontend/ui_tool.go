package frontend

import (
	"fmt"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
)

func (u *shellUI) syncInteractiveToolPanel(shell *Shell) {
	panel := shell.panel
	translateText := func(message string) string { return shell.trToolText(panel.Tool, message) }
	var signatureParts []string
	signatureParts = append(
		signatureParts,
		fmt.Sprintf("%dx%d", u.viewportWidth, u.viewportHeight),
		panel.Title,
		strings.Join(panel.Lines, "\x00"),
		fmt.Sprintf("busy=%t", panel.Busy),
	)
	if panel.Memory != nil {
		signatureParts = append(signatureParts, fmt.Sprintf("memory:%d:%+v:%+v", panel.Session, *panel.Memory, panel.Memory.Selected))
	}
	for _, field := range panel.Fields {
		// A self-applying control reports its state through Value, so the
		// signature has to notice when the backend answers with a new one.
		state := ""
		if field.Action != "" {
			state = field.Value
		}
		signatureParts = append(
			signatureParts,
			fmt.Sprintf(
				"field:%s:%s:%s:%s:checkbox=%t:action=%s:state=%s",
				field.ID,
				field.Label,
				field.Placeholder,
				field.Detail,
				field.Checkbox,
				field.Action,
				state,
			),
		)
		for _, option := range field.Options {
			signatureParts = append(
				signatureParts,
				"option:"+field.ID+":"+option.Value+":"+option.Label,
			)
		}
	}
	for _, action := range panel.Actions {
		signatureParts = append(
			signatureParts,
			fmt.Sprintf("action:%s:%s:%t", action.ID, action.Label, action.Enabled),
		)
	}
	signature := strings.Join(signatureParts, "\x01")
	if signature == u.panelSignature && u.panelWindow != nil {
		return
	}

	// A field waiting for the platform editor outlives this rebuild, which a
	// soft keyboard triggers by resizing the window.
	previousInputs := u.panelTextInputs
	u.closePanel()
	u.panelSignature = signature
	u.panelDropdowns = make(map[string]*widget.ListComboButton)
	u.panelCheckboxes = make(map[string]*widget.Checkbox)
	u.panelTextInputs = make(map[string]*imeTextInput)
	u.scrim.GetWidget().SetVisibility(widget.Visibility_Show)
	design := u.design
	contents := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(design.Components.DialogBody),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	form := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(design.Space.M),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionStart,
			VerticalPosition:   widget.AnchorLayoutPositionStart,
			StretchHorizontal:  true,
			StretchVertical:    true,
			Padding: &widget.Insets{
				Left:   design.Space.XL,
				Top:    design.Space.XL,
				Right:  design.Space.XL,
				Bottom: design.px(82),
			},
		})),
	)
	if len(panel.Lines) > 0 {
		lines := make([]string, len(panel.Lines))
		for index, line := range panel.Lines {
			lines[index] = translateText(line)
		}
		form.AddChild(widget.NewText(
			widget.TextOpts.Text(
				strings.Join(wrapPanelLines(lines, 76, 14), "\n"),
				design.Type.Body,
				design.Palette.TextMuted,
			),
			widget.TextOpts.MaxWidth(float64(max(design.px(280), u.viewportWidth-design.px(120)))),
			widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Stretch: true,
			})),
		))
	}
	fieldsParent := form
	if panel.Memory != nil {
		columns := 2
		if u.viewportWidth < design.px(600) {
			columns = 1
		}
		fieldsParent = widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewGridLayout(
				widget.GridLayoutOpts.Columns(columns),
				widget.GridLayoutOpts.DefaultStretch(true, false),
				widget.GridLayoutOpts.Spacing(design.Space.M, design.Space.S),
			)),
			widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
		)
		form.AddChild(fieldsParent)
	}
	for _, field := range panel.Fields {
		field := field
		fieldBlock := widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewRowLayout(
				widget.RowLayoutOpts.Direction(widget.DirectionVertical),
				widget.RowLayoutOpts.Spacing(design.Space.XS),
			)),
			widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Stretch: true,
			})),
		)
		if field.Checkbox {
			checkbox := newToolFieldCheckbox(
				design,
				shell,
				panel,
				field,
				shell.tr,
			)
			checkbox.GetWidget().Disabled = panel.Busy
			u.panelCheckboxes[field.ID] = checkbox
			fieldBlock.AddChild(checkbox)
			if field.Detail != "" {
				fieldBlock.AddChild(design.text(
					shell.tr(field.Detail),
					design.Type.Caption,
					design.Palette.TextMuted,
					widget.RowLayoutData{Stretch: true},
				))
			}
			fieldsParent.AddChild(fieldBlock)
			continue
		}
		fieldBlock.AddChild(design.text(
			shell.tr(field.Label),
			design.Type.Strong,
			design.Palette.Text,
			widget.RowLayoutData{Stretch: true},
		))
		if len(field.Options) > 0 {
			dropdown := newToolFieldDropdown(design, shell, panel, field, translateText)
			dropdown.GetWidget().Disabled = panel.Busy
			u.panelDropdowns[field.ID] = dropdown
			fieldBlock.AddChild(dropdown)
			fieldsParent.AddChild(fieldBlock)
			continue
		}
		input := newIMETextInput(design, imeTextInputConfig{
			Label:       shell.tr(field.Label),
			Placeholder: shell.tr(field.Placeholder),
			Text:        panel.FieldValues[field.ID],
			Disabled:    panel.Busy,
			MinHeight:   design.px(34),
			LayoutData:  widget.RowLayoutData{Stretch: true},
			Changed: func(value string) {
				if panel.FieldValues == nil {
					panel.FieldValues = make(map[string]string)
				}
				panel.FieldValues[field.ID] = value
			},
		})
		input.adoptNativeEdit(previousInputs[field.ID])
		u.panelTextInputs[field.ID] = input
		fieldBlock.AddChild(input)
		fieldsParent.AddChild(fieldBlock)
	}

	actionBottom := design.Space.M
	if panel.Kind == handsetProfilesPanelKind && len(panel.Actions) > 1 && u.viewportWidth < design.px(420) {
		actionBottom += design.Components.PrimaryButton.MinHeight + design.Space.S
	}
	actionRow := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(design.Space.S),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionStart,
			VerticalPosition:   widget.AnchorLayoutPositionEnd,
			Padding: &widget.Insets{
				Left:   design.Space.XL,
				Bottom: actionBottom,
			},
		})),
	)
	for _, action := range panel.Actions {
		action := action
		buttonWidth := design.px(112)
		if panel.Memory != nil {
			buttonWidth = 0
		}
		button := design.button(
			shell.tr(action.Label),
			design.Components.SubtleButton,
			design.Type.Strong,
			buttonWidth,
			design.Components.SubtleButton.MinHeight,
			widget.TextPositionCenter,
			func() {
				if panel.Ranking != nil {
					shell.showRankingSection(panel.Ranking, action.ID)
				} else if panel.Kind == "issue-report" {
					shell.executeIssueReportAction(action.ID, panel.FieldValues)
				} else if panel.Kind == smsPanelKind {
					shell.deliverPanelSMS(panel)
				} else if panel.Kind == handsetProfilesPanelKind {
					shell.selectHandsetProfile(panel, action.ID)
				} else if panel.Kind == externalRequestPanelKind {
					shell.executeExternalRequestAction(action.ID)
				} else {
					shell.executeToolAction(action.ID, panel.FieldValues)
				}
				u.panelSignature = ""
			},
		)
		button.GetWidget().Disabled = !action.Enabled || panel.Busy
		actionRow.AddChild(button)
	}
	if panel.Memory != nil {
		actionRow.GetWidget().LayoutData = widget.RowLayoutData{Stretch: true}
		form.AddChild(actionRow)
		u.addMemoryResults(shell, panel, form, previousInputs)
		// A page is bounded to 32 rows; scroll the form on smaller viewports so
		// every search control, result, and editor remains reachable.
		form.GetWidget().LayoutData = nil
		scroll := widget.NewScrollContainer(
			widget.ScrollContainerOpts.Content(form),
			widget.ScrollContainerOpts.StretchContentWidth(),
			widget.ScrollContainerOpts.Image(design.Components.Scroll),
			widget.ScrollContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				StretchHorizontal: true, StretchVertical: true,
				Padding: &widget.Insets{Left: design.Space.L, Top: design.Space.M, Right: design.Space.L, Bottom: design.px(64)},
			})),
		)
		scroll.GetWidget().ScrolledEvent.AddHandler(func(args any) {
			event := args.(*widget.WidgetScrolledEventArgs)
			scrollContainerByWheel(scroll, event.Y)
		})
		u.memoryScroll = scroll
		contents.AddChild(scroll)
	} else {
		contents.AddChild(form)
		contents.AddChild(actionRow)
	}

	var toolWindow *widget.Window
	closeLabel := "Close"
	if panel.Kind == externalRequestPanelKind {
		closeLabel = "Ignore"
	}
	closeButton := design.button(
		shell.tr(closeLabel),
		design.Components.PrimaryButton,
		design.Type.Strong,
		design.px(96),
		design.Components.PrimaryButton.MinHeight,
		widget.TextPositionCenter,
		func() {
			if panel.Kind == externalRequestPanelKind {
				shell.executeExternalRequestAction("ignore")
			} else {
				shell.panel = nil
			}
			if toolWindow != nil {
				toolWindow.Close()
			}
			u.panelWindow = nil
			u.panelSignature = ""
			u.scrim.GetWidget().SetVisibility(widget.Visibility_Hide)
		},
	)
	closeButton.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
		VerticalPosition:   widget.AnchorLayoutPositionEnd,
		Padding: &widget.Insets{
			Right:  design.Space.L,
			Bottom: design.Space.M,
		},
	}
	if panel.Kind == externalRequestPanelKind {
		closeButton.GetWidget().Disabled = panel.Busy
	}
	contents.AddChild(closeButton)

	titleBar := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(design.Components.DialogTitle),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	titleBar.AddChild(design.text(
		shell.tr(panel.Title),
		design.Type.Heading,
		design.Palette.OnTitle,
		widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionStart,
			VerticalPosition:   widget.AnchorLayoutPositionCenter,
			Padding:            &widget.Insets{Left: design.Space.XL},
		},
	))
	toolWindow = widget.NewWindow(
		widget.WindowOpts.Contents(contents),
		widget.WindowOpts.TitleBar(titleBar, design.px(46)),
		widget.WindowOpts.Modal(),
		widget.WindowOpts.Draggable(),
		widget.WindowOpts.Location(centeredWindowRectAtScale(
			u.viewportWidth,
			u.viewportHeight,
			design.px(740),
			design.px(580),
			design.Scale,
		)),
	)
	u.panelWindow = toolWindow
	u.ui.AddWindow(toolWindow)
}
