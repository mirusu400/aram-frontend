package frontend

import (
	"image"
	"math"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"image/color"
)

const (
	homeHeaderHeight      = 52
	homeSearchBarHeight   = 52
	homeSearchFieldHeight = 44
)

// The search field and its clear button survive result rebuilds and window
// resizes so changing the query preserves focus and the current IME session.
func (u *shellUI) ensureHomeChrome(shell *Shell) {
	if u.homeBody != nil {
		return
	}
	design := u.design
	u.homeRowIdle = roundedNineSlice(design.Palette.SurfaceRaised, color.NRGBA{}, design.Radius.Small, 0)
	u.homeRowActive = roundedNineSlice(design.Palette.AccentSoft, design.Palette.Accent, design.Radius.Small, design.px(1))

	u.homeHeading = design.text(shell.tr("Games"), design.Type.Display, design.Palette.Text, widget.AnchorLayoutData{
		Padding: &widget.Insets{Top: design.Space.XS},
	})
	u.homeFileButton = design.button(shell.tr("Open game file"), design.Components.PrimaryButton, design.Type.Strong,
		0, design.px(homeSearchFieldHeight), widget.TextPositionCenter, shell.chooseFile)
	u.homeFileButton.GetWidget().CustomData = "file.open"

	u.homeSearchInput = newIMETextInput(design, imeTextInputConfig{
		Placeholder: shell.tr("Search titles"),
		Text:        shell.homeFilterQuery,
		MinHeight:   design.px(homeSearchFieldHeight),
		Changed:     shell.setHomeFilter,
	})
	u.homeSearchInput.searchViewport = shell.viewportSize

	u.homeClearButton = design.button("×", design.Components.TouchButton, design.Type.Strong,
		design.px(homeSearchFieldHeight), design.px(homeSearchFieldHeight), widget.TextPositionCenter,
		func() { u.clearHomeSearch(shell) })
	u.homeClearButton.GetWidget().CustomData = "home:clear-search"

	u.homeBody = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewAnchorLayout()))
	u.homeContainer.AddChild(u.homeHeading, u.homeFileButton, u.homeSearchInput, u.homeClearButton, u.homeBody)
}

func (u *shellUI) layoutHomeChrome(rect image.Rectangle, hasGames bool) int {
	design := u.design
	showHeading := rect.Dy() >= design.px(235)
	header := 0
	if showHeading {
		header = design.px(homeHeaderHeight)
	}
	u.homeHeading.GetWidget().SetVisibility(visibility(showHeading))
	fileWidth, _ := text.Measure(u.owner.tr("Open game file"), *design.Type.Strong, 0)
	headingWidth, _ := text.Measure(u.owner.tr("Games"), *design.Type.Display, 0)
	needed := int(math.Ceil(headingWidth+fileWidth)) + design.Components.PrimaryButton.Padding.Dx() + design.Space.M
	u.homeFileButton.GetWidget().SetVisibility(visibility(showHeading && hasGames && rect.Dx() >= needed))
	u.homeFileButton.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
	}
	fieldWidth := design.px(homeSearchFieldHeight)
	u.homeSearchInput.GetWidget().LayoutData = widget.AnchorLayoutData{
		StretchHorizontal: true,
		Padding:           &widget.Insets{Top: header, Right: fieldWidth + design.Space.XS},
	}
	u.homeClearButton.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
		Padding:            &widget.Insets{Top: header},
	}
	u.homeBody.GetWidget().LayoutData = widget.AnchorLayoutData{
		StretchHorizontal: true,
		StretchVertical:   true,
		Padding:           &widget.Insets{Top: header + design.px(homeSearchBarHeight)},
	}
	return header
}

func (u *shellUI) clearHomeSearch(shell *Shell) {
	if u.homeSearchInput != nil {
		u.homeSearchInput.dismissNativeSearch()
		u.homeSearchInput.SetText("")
	}
	shell.setHomeFilter("")
}
