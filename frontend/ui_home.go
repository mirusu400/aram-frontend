package frontend

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	euiimage "github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// homeIconPalette gives each title a stable, distinct tile color, standing in
// for the per-app icons on the reference handset.
var homeIconPalette = []color.NRGBA{
	{0xe0, 0x6c, 0x6f, 0xff}, {0x4f, 0xa6, 0xe6, 0xff}, {0x69, 0xc2, 0x6b, 0xff},
	{0xe2, 0xa8, 0x42, 0xff}, {0x9a, 0x7d, 0xe8, 0xff}, {0x40, 0xc4, 0xb4, 0xff},
	{0xe8, 0x84, 0xc4, 0xff}, {0xc9, 0xa5, 0x5b, 0xff},
}

const (
	homeLauncherMaxWidth  = 760
	homeTabBarHeight      = 44
	homeSoftkeyHeight     = 44
	homeShortcutRowHeight = 32
	homeRowHeight         = 52
	homeIconSize          = 32
	homeMaxFolderChips    = 3
)

type homeRow struct {
	path     string
	name     string
	favorite bool
}

// syncHomeSurface shows or hides the launcher and, when shown, positions it to
// the guest viewport and rebuilds its content when anything visible changes.
func (u *shellUI) syncHomeSurface(shell *Shell) {
	if u.homeContainer == nil {
		return
	}
	if !shell.showHomeSurface() {
		u.homeSearchInput.dismissNativeSearch()
		u.homeContainer.GetWidget().SetVisibility(widget.Visibility_Hide)
		u.homeSignature = ""
		u.homeScroll = nil
		u.homeRowPaths = nil
		u.homeRowContainers = nil
		u.homeLastClickPath = ""
		return
	}
	u.homeContainer.GetWidget().SetVisibility(widget.Visibility_Show)
	u.ensureHomeChrome(shell)

	rect := homeLauncherRect(shell.guestViewportRect(u.viewportWidth, u.viewportHeight), u.design)
	u.homeContainer.GetWidget().LayoutData = widget.AnchorLayoutData{
		StretchHorizontal: true,
		StretchVertical:   true,
		Padding: &widget.Insets{
			Left:   max(0, rect.Min.X),
			Top:    max(0, rect.Min.Y),
			Right:  max(0, u.viewportWidth-rect.Max.X),
			Bottom: max(0, u.viewportHeight-rect.Max.Y),
		},
	}

	tab := shell.homeTab
	if tab == "" {
		tab = homeTabRecent
	}
	entries := shell.homeTabEntries(tab)
	folders := shell.homeLibraryFolders()
	signature := homeSignature(shell, tab, rect, entries, folders)
	if signature == u.homeSignature {
		return
	}
	u.homeSignature = signature
	headerHeight := u.layoutHomeChrome(rect, len(entries) > 0)
	u.rebuildHomeContent(shell, tab, entries, folders, rect, headerHeight)
	u.ui.Container.RequestRelayout()
}

func homeLauncherRect(area image.Rectangle, design *ARAMDesignSystem) image.Rectangle {
	width := min(area.Dx(), design.px(homeLauncherMaxWidth))
	left := area.Min.X + (area.Dx()-width)/2
	vertical := min(design.Space.L, max(0, (area.Dy()-design.px(320))/12))
	return image.Rect(left, area.Min.Y+vertical, left+width, area.Max.Y-vertical)
}

// Rebuild the results independently of the persistent search field and its IME session.
func (u *shellUI) rebuildHomeContent(shell *Shell, tab string, entries []LibraryEntry, folders []string, rect image.Rectangle, headerHeight int) {
	u.homeBody.RemoveChildren()
	u.homeLastClickPath = ""
	u.homeRowContainers = make(map[string]*widget.Container)
	u.homeRowPaths = u.homeRowPaths[:0]

	rows := make([]homeRow, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, homeRow{
			path:     entry.Path,
			name:     entry.Name,
			favorite: shell.settings.isFavorite(entry.Path),
		})
	}
	selectedPath := u.homeSelectedPath
	if !homeContainsPath(rows, selectedPath) {
		selectedPath = ""
		if len(rows) > 0 {
			selectedPath = rows[0].path
		}
	}
	u.homeSelectedPath = selectedPath

	design := u.design
	u.homeBody.AddChild(u.homeTabBar(shell, tab, rect.Dx()))
	bottom := 0
	u.homeOpenButton, u.homeFavButton, u.homeShortcutButton = nil, nil, nil
	if !platformUsesTouchLayout() && len(rows) > 0 {
		bottom = design.px(homeBottomBarHeight()) + design.Space.S
		u.homeBody.AddChild(u.homeSoftkeyBar(shell, selectedPath))
	}
	top := design.px(homeTabBarHeight) + design.Space.S
	u.homeBody.AddChild(widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(design.Components.Surface),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			StretchHorizontal: true, StretchVertical: true,
			Padding: &widget.Insets{Top: top, Bottom: bottom},
		})),
	))
	inset := design.Space.S
	layout := widget.Insets{Left: inset, Right: inset, Top: top + inset, Bottom: bottom + inset}
	width := max(1, rect.Dx()-layout.Left-layout.Right)
	height := max(1, rect.Dy()-headerHeight-design.px(homeSearchBarHeight)-layout.Top-layout.Bottom)
	u.homeBody.AddChild(u.homeRowScroll(shell, tab, rows, folders, layout, width, height, selectedPath))
}

func (u *shellUI) homeTabBar(shell *Shell, active string, width int) *widget.Container {
	design := u.design
	tabs := shell.homeTabs()
	cellWidth := max(1, (min(width, design.px(390))-design.Space.XS*(len(tabs)-1))/len(tabs))
	bar := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Spacing(design.Space.XS),
		)),
	)
	labels := map[string]string{
		homeTabRecent:    "Recent",
		homeTabInstalled: "Library",
		homeTabFavorites: "Favorites",
	}
	for _, tab := range tabs {
		style := design.Components.SubtleButton
		style.Padding = widget.Insets{Left: design.Space.XS, Right: design.Space.XS}
		if tab == active {
			images := *style.Image
			images.Idle = u.homeRowActive
			style.Image = &images
			style.Text = buttonTextColors(design.Palette.Text, design.Palette.Text, design.Palette.Text, design.Palette.TextDisabled)
		}
		label := fitTextToWidth(shell.tr(labels[tab]), design.Type.Strong, max(1, cellWidth-2*design.Space.XS))
		button := design.button(label, style, design.Type.Strong, cellWidth, design.px(homeTabBarHeight),
			widget.TextPositionCenter, func() { shell.setHomeTab(tab) })
		button.GetWidget().CustomData = "home:tab:" + tab
		bar.AddChild(button)
	}
	return bar
}

func (u *shellUI) homeFolderBar(shell *Shell, folders []string, width int) *widget.Container {
	design := u.design
	bar := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(design.Space.XS),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	height := design.px(homeTabBarHeight)
	addFolder := design.button("+ "+shell.tr("Add folder"), design.Components.TouchButton, design.Type.Strong,
		0, height, widget.TextPositionCenter, shell.chooseLibraryFolder)
	addFolder.GetWidget().Disabled = !platformLibraryFolderPickerAvailable()
	bar.AddChild(addFolder)
	if len(folders) == 0 {
		return bar
	}

	chips := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(design.Space.XS),
	)))
	shown := min(len(folders), homeMaxFolderChips)
	overflow := len(folders) - shown
	chipWidth := min(design.px(172), (width-design.Space.XS*(shown-1))/shown)
	if overflow > 0 {
		chipWidth = (min(width, design.px(540)) - design.px(36) - design.Space.XS*shown) / shown
	}
	style := design.Components.SubtleButton
	style.Padding = widget.Insets{Left: design.Space.XS, Right: design.Space.XS}
	for _, folder := range folders[:shown] {
		label := fitTextToWidth("× "+filepath.Base(folder), design.Type.Body, max(1, chipWidth-2*design.Space.XS))
		chips.AddChild(design.button(label, style, design.Type.Body, chipWidth, height, widget.TextPositionCenter,
			func() { shell.removeLibraryFolderPath(folder) }))
	}
	if overflow > 0 {
		chips.AddChild(design.text(fmt.Sprintf("+%d", overflow), design.Type.Caption, design.Palette.TextMuted,
			widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}))
	}
	bar.AddChild(chips)
	return bar
}

func (u *shellUI) homeRowScroll(shell *Shell, tab string, rows []homeRow, folders []string, layout widget.Insets, width, height int, selectedPath string) *widget.ScrollContainer {
	content := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(u.design.Space.XS),
		)),
	)
	if tab == homeTabInstalled && (platformLibraryFolderPickerAvailable() || !platformUsesTouchLayout()) {
		folderBar := u.homeFolderBar(shell, folders, width)
		content.AddChild(folderBar)
		height -= u.design.px(homeTabBarHeight) + u.design.Space.XS
		if len(folders) > 0 {
			height -= u.design.px(homeTabBarHeight) + u.design.Space.XS
		}
	}
	for _, row := range rows {
		content.AddChild(u.homeRowWidget(shell, row, width, row.path == selectedPath))
		u.homeRowPaths = append(u.homeRowPaths, row.path)
	}
	if len(rows) == 0 {
		empty := widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
			widget.ContainerOpts.WidgetOpts(
				widget.WidgetOpts.MinSize(0, max(1, height)),
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
			),
		)
		empty.AddChild(u.homeEmptyContent(shell, tab, folders, width))
		content.AddChild(empty)
	}
	var scroll *widget.ScrollContainer
	scroll = widget.NewScrollContainer(
		widget.ScrollContainerOpts.Content(content),
		widget.ScrollContainerOpts.StretchContentWidth(),
		widget.ScrollContainerOpts.Image(&widget.ScrollContainerImage{
			Idle: euiimage.NewNineSliceColor(color.Transparent),
			Mask: u.design.Components.Scroll.Mask,
		}),
		widget.ScrollContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				StretchHorizontal: true,
				StretchVertical:   true,
				Padding:           &layout,
			}),
			widget.WidgetOpts.ScrolledHandler(func(args *widget.WidgetScrolledEventArgs) {
				scrollContainerByWheel(scroll, args.Y)
			}),
		),
	)
	u.homeScroll = scroll
	return scroll
}

func (u *shellUI) homeRowWidget(shell *Shell, row homeRow, width int, selected bool) *widget.Container {
	background := u.homeRowIdle
	if selected {
		background = u.homeRowActive
	}
	path := row.path
	actionWidth := 0
	if platformUsesTouchLayout() {
		actionWidth = u.design.px(48)
	}
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(background),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(0, u.design.px(homeRowHeight)),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
			widget.WidgetOpts.MouseButtonClickedHandler(func(args *widget.WidgetMouseButtonClickedEventArgs) {
				if args.Button == ebiten.MouseButtonLeft && (actionWidth == 0 || args.OffsetX < args.Widget.Rect.Dx()-actionWidth) {
					u.onHomeRowClicked(shell, path)
				}
			}),
		),
	)
	u.homeRowContainers[path] = container

	design := u.design
	left := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Spacing(design.Space.M),
			widget.RowLayoutOpts.Padding(&widget.Insets{Left: design.Space.M}),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			VerticalPosition: widget.AnchorLayoutPositionCenter,
		})),
	)
	titleWidth := width - design.px(homeIconSize) - 3*design.Space.M - actionWidth
	if row.favorite {
		titleWidth -= design.px(16) + design.Space.S
	}
	left.AddChild(u.homeIconWidget(shell, row.path, row.name))
	left.AddChild(homeText(fitTextToWidth(row.name, design.Type.Body, max(1, titleWidth)),
		design.Type.Body, design.Palette.Text, widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}, 0))
	container.AddChild(left)

	if row.favorite {
		container.AddChild(widget.NewGraphic(
			widget.GraphicOpts.Image(homeFavoriteIcon(u.design)),
			widget.GraphicOpts.WidgetOpts(
				widget.WidgetOpts.MinSize(u.design.px(12), u.design.px(12)),
				widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
					HorizontalPosition: widget.AnchorLayoutPositionEnd,
					VerticalPosition:   widget.AnchorLayoutPositionCenter,
					Padding:            &widget.Insets{Right: u.design.px(8) + actionWidth},
				}),
			),
		))
	}
	if actionWidth > 0 {
		if u.homeActionsIcon == nil {
			icon := drawModernIconAtScale("more", u.design.Palette.Text, u.design.Scale)
			u.homeActionsIcon = &widget.GraphicImage{Idle: icon, Pressed: icon}
		}
		more := widget.NewButton(
			widget.ButtonOpts.Image(design.Components.SubtleButton.Image),
			widget.ButtonOpts.Graphic(u.homeActionsIcon),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
				shell.buttonHaptic()
				u.openHomeRowActions(shell, row)
			}),
		)
		more.GetWidget().SetTheme(&widget.Theme{})
		more.GetWidget().MinWidth = actionWidth
		more.GetWidget().LayoutData = widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionEnd,
			StretchVertical:    true,
		}
		container.AddChild(more)
	}
	return container
}

func (u *shellUI) openHomeRowActions(shell *Shell, row homeRow) {
	u.highlightHomeRow(row.path)
	u.closeMenu()
	shell.activeMenu = mobileMenuRootIndex(shell.menus)
	u.menuIndex = shell.activeMenu
	body := u.mobileDrawerBody()
	body.AddChild(u.mobileDrawerButton(shell.homeFavoriteActionLabel(row.path), "home.favorite", func() {
		u.dismissMenu()
		shell.toggleFavoritePath(row.path)
	}))
	if currentNativeShortcutHost() != nil {
		body.AddChild(u.mobileDrawerButton(shell.tr("Create shortcut"), "home.shortcut", func() {
			u.dismissMenu()
			shell.pinHomeShortcut(row.path)
		}))
	}
	width := mobileDrawerRect(u.viewportWidth, u.viewportHeight, u.design.Scale).Dx()
	u.showMobileDrawer(fitTextToWidth(row.name, u.design.Type.Heading, max(1, width-u.design.px(100))), false, body)
}

func homeBottomBarHeight() int {
	if currentNativeShortcutHost() != nil {
		return homeSoftkeyHeight + homeShortcutRowHeight
	}
	return homeSoftkeyHeight
}

// Keep the shortcut on its own line when a native host provides it.
func (u *shellUI) homeSoftkeyBar(shell *Shell, selectedPath string) *widget.Container {
	bar := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(u.design.Components.ControlGroup),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(0, u.design.px(homeBottomBarHeight())),
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionStart,
				VerticalPosition:   widget.AnchorLayoutPositionEnd,
				StretchHorizontal:  true,
			}),
		),
	)
	bottom := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(0, u.design.px(homeSoftkeyHeight)),
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionStart,
				VerticalPosition:   widget.AnchorLayoutPositionEnd,
				StretchHorizontal:  true,
			}),
		),
	)
	fav := homeFlatButton(u, shell.homeFavoriteActionLabel(selectedPath), u.design.Palette.Warning, func() {
		shell.toggleFavoritePath(u.homeSelectedPath)
	})
	fav.GetWidget().Disabled = selectedPath == ""
	fav.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionStart,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
		Padding:            &widget.Insets{Left: u.design.px(18)},
	}
	bottom.AddChild(fav)
	u.homeFavButton = fav
	if currentNativeShortcutHost() != nil {
		shortcut := homeFlatButton(u, shell.tr("Create shortcut"), u.design.Palette.Text, func() {
			shell.pinHomeShortcut(u.homeSelectedPath)
		})
		shortcut.GetWidget().Disabled = selectedPath == ""
		shortcut.GetWidget().LayoutData = widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionCenter,
			VerticalPosition:   widget.AnchorLayoutPositionStart,
			Padding:            &widget.Insets{Top: u.design.px(2)},
		}
		bar.AddChild(shortcut)
		u.homeShortcutButton = shortcut
	} else {
		u.homeShortcutButton = nil
	}

	open := u.design.button(shell.tr("Open"), u.design.Components.PrimaryButton, u.design.Type.Strong,
		u.design.px(104), u.design.px(36), widget.TextPositionCenter, func() { shell.homeOpenPath(u.homeSelectedPath) })
	open.GetWidget().Disabled = selectedPath == ""
	open.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
		Padding:            &widget.Insets{Right: u.design.px(18)},
	}
	bottom.AddChild(open)
	u.homeOpenButton = open
	bar.AddChild(bottom)
	return bar
}

// homeText is a plain colored label with an optional wrap width and layout data.
func homeText(label string, face *text.Face, textColor color.NRGBA, layoutData any, maxWidth int) *widget.Text {
	options := []widget.TextOpt{widget.TextOpts.Text(label, face, textColor)}
	if maxWidth > 0 {
		options = append(options, widget.TextOpts.MaxWidth(float64(maxWidth)))
	}
	if layoutData != nil {
		options = append(options, widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(layoutData)))
	}
	return widget.NewText(options...)
}

// homeFlatButton is a borderless, colored-text tappable label for the soft-key
// bar and folder controls.
func homeFlatButton(u *shellUI, label string, textColor color.NRGBA, clicked func()) *widget.Button {
	transparent := euiimage.NewNineSliceColor(color.NRGBA{})
	return widget.NewButton(
		widget.ButtonOpts.Image(&widget.ButtonImage{
			Idle:    transparent,
			Hover:   euiimage.NewNineSliceColor(u.design.Palette.SurfaceHover),
			Pressed: euiimage.NewNineSliceColor(u.design.Palette.AccentSoft),
		}),
		widget.ButtonOpts.Text(label, u.design.Type.Strong, &widget.ButtonTextColor{
			Idle:     textColor,
			Disabled: u.design.Palette.TextMuted,
		}),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: u.design.px(12), Right: u.design.px(12), Top: u.design.px(6), Bottom: u.design.px(6)}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
			u.owner.buttonHaptic()
			if clicked != nil {
				clicked()
			}
		}),
	)
}

func homeIconColor(path string) color.NRGBA {
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(path))
	return homeIconPalette[hasher.Sum32()%uint32(len(homeIconPalette))]
}

// homeIconWidget returns the row's icon tile: the extracted game icon when the
// backend has provided one, otherwise a monogram placeholder (see
// homeIconPlaceholder). Requesting the icon here means only visible rows are
// fetched.
func (u *shellUI) homeIconWidget(shell *Shell, path, name string) widget.PreferredSizeLocateableWidget {
	shell.requestHomeIcon(path)
	icon := homeIconPlaceholder(u.design, path, name)
	if loaded := shell.homeIcon(path); loaded != nil {
		icon = scaleIconToTileAtScale(loaded, u.design.Scale)
	}
	return widget.NewGraphic(
		widget.GraphicOpts.Image(icon),
		widget.GraphicOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(u.design.px(homeIconSize), u.design.px(homeIconSize)),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}),
		),
	)
}

// homeIconPlaceholder builds a stand-in tile for a title with no extracted
// icon (not fetched yet, no backend, or the format carries none — e.g. a
// ktf-wipi title whose resource layout defeats the icon heuristic): a
// hash-colored square bearing the title's first letter, so the tile reads as
// an intentional avatar rather than a blank, possibly-broken swatch. Shared
// with the Open Recent dialog (ui_recent.go) so a title looks the same
// wherever it is listed.
func homeIconPlaceholder(design *ARAMDesignSystem, path, name string) *ebiten.Image {
	tileSize := design.px(homeIconSize)
	tile := ebiten.NewImage(tileSize, tileSize)
	tile.Fill(homeIconColor(path))
	letter := monogramLetter(name)
	if letter == "" {
		return tile
	}
	face := design.Type.Strong
	bounds := tile.Bounds()
	top := centeredTextTop(face, bounds, 0)
	drawCenteredText(tile, letter, face, color.NRGBA{0x16, 0x1b, 0x25, 0xff}, bounds, top)
	return tile
}

// monogramLetter is the uppercased first rune of name, or "" for a blank name.
func monogramLetter(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	return strings.ToUpper(string([]rune(trimmed)[0]))
}

// scaleIconToTile renders icon at the launcher tile size.
func scaleIconToTile(icon *ebiten.Image) *ebiten.Image {
	return scaleIconToTileAtScale(icon, 1)
}

func scaleIconToTileAtScale(icon *ebiten.Image, scale float64) *ebiten.Image {
	tileSize := scaledPixels(homeIconSize, scale)
	bounds := icon.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 ||
		(bounds.Dx() == tileSize && bounds.Dy() == tileSize) {
		return icon
	}
	tile := ebiten.NewImage(tileSize, tileSize)
	options := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	options.GeoM.Scale(
		float64(tileSize)/float64(bounds.Dx()),
		float64(tileSize)/float64(bounds.Dy()),
	)
	tile.DrawImage(icon, options)
	return tile
}

func homeContainsPath(rows []homeRow, path string) bool {
	if path == "" {
		return false
	}
	for _, row := range rows {
		if row.path == path {
			return true
		}
	}
	return false
}

// homeEmptyMessage supplies optional guidance below the empty-state heading.
func homeEmptyMessage(shell *Shell, tab string, folders []string, scanning bool) string {
	if strings.TrimSpace(shell.homeFilterQuery) != "" {
		return ""
	}
	switch tab {
	case homeTabInstalled:
		if scanning || len(folders) > 0 {
			return ""
		}
		if platformLibraryFolderPickerAvailable() {
			return shell.tr("Add a folder to scan it for games.")
		}
	case homeTabFavorites:
		if platformUsesTouchLayout() {
			return shell.tr("Open a title’s menu to add it to favorites.")
		}
		return shell.tr("Star a game to keep it here.")
	default:
		return shell.tr("Games you open appear here.")
	}
	return ""
}

// homeSignature encodes everything the surface renders so a rebuild happens only
// when something visible changes.
func homeSignature(shell *Shell, tab string, rect image.Rectangle, entries []LibraryEntry, folders []string) string {
	builder := make([]byte, 0, 128)
	builder = fmt.Appendf(builder, "home|%v|%s|scan=%t|", rect, tab, shell.libraryScanning)
	if len(entries) == 0 {
		builder = fmt.Appendf(builder, "query=%q|", strings.TrimSpace(shell.homeFilterQuery))
	}
	if currentNativeShortcutHost() != nil {
		builder = append(builder, 'S')
	}
	for _, folder := range folders {
		builder = append(builder, folder...)
		builder = append(builder, 0x1f)
	}
	builder = append(builder, '|')
	for _, entry := range entries {
		builder = append(builder, entry.Path...)
		builder = append(builder, 0x1f)
		builder = append(builder, entry.Name...)
		if shell.settings.isFavorite(entry.Path) {
			builder = append(builder, 0x02)
		}
		if shell.homeIcon(entry.Path) != nil {
			builder = append(builder, 0x03)
		}
		builder = append(builder, 0x00)
	}
	return string(builder)
}
