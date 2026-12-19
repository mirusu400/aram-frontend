package frontend

import (
	"math"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func (u *shellUI) homeEmptyContent(shell *Shell, tab string, folders []string, width int) *widget.Container {
	design := u.design
	querying := strings.TrimSpace(shell.homeFilterQuery) != ""
	scanning := tab == homeTabInstalled && shell.libraryScanning
	heading := "No recent games"
	switch {
	case querying:
		heading = "No matching games"
	case tab == homeTabFavorites:
		heading = "No favorite games"
	case scanning:
		heading = "Scanning library…"
	case tab == homeTabInstalled:
		heading = "No games in your library"
	}

	content := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(design.Space.S),
			widget.RowLayoutOpts.Padding(&widget.Insets{Top: design.Space.M, Bottom: design.Space.M}),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionCenter,
			VerticalPosition:   widget.AnchorLayoutPositionCenter,
		})),
	)
	icon := drawModernIconAtScale("open", design.Palette.Accent, design.Scale)
	tile := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(design.Components.ControlGroup),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(design.px(44), design.px(44)),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}),
		),
	)
	tile.AddChild(widget.NewGraphic(widget.GraphicOpts.Image(icon),
		widget.GraphicOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionCenter,
			VerticalPosition:   widget.AnchorLayoutPositionCenter,
		})),
	))
	textWidth := max(1, min(design.px(420), width-2*design.Space.L))
	content.AddChild(tile, homeText(shell.tr(heading), design.Type.Heading, design.Palette.Text,
		widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}, textWidth))
	message := homeEmptyMessage(shell, tab, folders, scanning)
	if message != "" {
		content.AddChild(homeText(message, design.Type.Body, design.Palette.TextMuted,
			widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}, textWidth))
	}
	addButton := func(id, label string, primary bool, action func()) {
		style := design.Components.SubtleButton
		if primary {
			style = design.Components.PrimaryButton
		}
		button := design.button(shell.tr(label), style, design.Type.Strong,
			min(design.px(260), max(1, width-design.px(64))),
			max(design.px(44), style.MinHeight), widget.TextPositionCenter, action)
		button.GetWidget().CustomData = id
		button.GetWidget().LayoutData = widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}
		content.AddChild(button)
	}
	if querying {
		addButton("home.clear_search", "Clear search", true, func() { u.clearHomeSearch(shell) })
	} else if !scanning {
		addButton("file.open", "Open game file", true, shell.chooseFile)
		if tab != homeTabInstalled && platformLibraryFolderPickerAvailable() {
			addButton("home.add_folder", "Add game folder", false, shell.chooseLibraryFolder)
		}
	}
	return content
}

func (s *Shell) homeFavoriteActionLabel(path string) string {
	if s.settings.isFavorite(path) {
		return s.tr("Remove favorite")
	}
	return s.tr("Add favorite")
}

// Draw the star instead of relying on a glyph absent from the pixel fonts.
func homeFavoriteIcon(design *ARAMDesignSystem) *ebiten.Image {
	size := design.px(16)
	icon := ebiten.NewImage(size, size)
	var star vector.Path
	center := float64(size) / 2
	for point := 0; point < 10; point++ {
		radius := center - normalizedRenderScale(design.Scale)
		if point%2 == 1 {
			radius *= 0.45
		}
		angle := float64(point)*math.Pi/5 - math.Pi/2
		x, y := float32(center+math.Cos(angle)*radius), float32(center+math.Sin(angle)*radius)
		if point == 0 {
			star.MoveTo(x, y)
		} else {
			star.LineTo(x, y)
		}
	}
	star.Close()
	var options vector.DrawPathOptions
	options.ColorScale.ScaleWithColor(design.Palette.Warning)
	options.AntiAlias = true
	vector.FillPath(icon, &star, nil, &options)
	return icon
}
