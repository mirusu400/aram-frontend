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

// Home launcher skin — a dark feature-phone app selector, modeled on the
// handset launcher screenshot: green-underlined tabs, tan row numbers, colored
// app tiles, and a soft-key bar. These colors are deliberately their own fixed
// (always-dark) palette, not the app design system, because Home stands in for
// the device's own screen.
var (
	homeColorBg          = color.NRGBA{0x0e, 0x10, 0x12, 0xff}
	homeColorSoftbar     = color.NRGBA{0x07, 0x08, 0x0a, 0xff}
	homeColorDivider     = color.NRGBA{0x2b, 0x2f, 0x33, 0xff}
	homeColorRowSelect   = color.NRGBA{0x22, 0x3a, 0x1f, 0xff}
	homeColorTabActive   = color.NRGBA{0x8b, 0xc9, 0x3f, 0xff}
	homeColorTabIdle     = color.NRGBA{0xb6, 0xbb, 0xc0, 0xff}
	homeColorNumber      = color.NRGBA{0xd2, 0xb2, 0x5c, 0xff}
	homeColorName        = color.NRGBA{0xed, 0xef, 0xf1, 0xff}
	homeColorStar        = color.NRGBA{0xe8, 0xc0, 0x55, 0xff}
	homeColorMuted       = color.NRGBA{0x8a, 0x8f, 0x94, 0xff}
	homeColorTransparent = color.NRGBA{0, 0, 0, 0}
)

// homeIconPalette gives each title a stable, distinct tile color, standing in
// for the per-app icons on the reference handset.
var homeIconPalette = []color.NRGBA{
	{0xe0, 0x6c, 0x6f, 0xff}, {0x4f, 0xa6, 0xe6, 0xff}, {0x69, 0xc2, 0x6b, 0xff},
	{0xe2, 0xa8, 0x42, 0xff}, {0x9a, 0x7d, 0xe8, 0xff}, {0x40, 0xc4, 0xb4, 0xff},
	{0xe8, 0x84, 0xc4, 0xff}, {0xc9, 0xa5, 0x5b, 0xff},
}

const (
	homeTabBarHeight      = 46
	homeSoftkeyHeight     = 44
	homeShortcutRowHeight = 32
	homeRowHeight         = 44
	homeIconSize          = 26
	homeMaxFolderChips    = 3
)

func homeBackgroundImage() *euiimage.NineSlice {
	return euiimage.NewNineSliceColor(homeColorBg)
}

// homeRow is one launcher list entry, with its 1-based position and star state.
type homeRow struct {
	number   int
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

	rect := shell.guestViewportRect(u.viewportWidth, u.viewportHeight)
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
	u.rebuildHomeContent(shell, tab, entries, folders, rect)
}

// rebuildHomeContent replaces the launcher widgets inside homeBody, the
// rebuilt sub-container below the persistent search field (see
// ensureHomeChrome in ui_home_search.go) — so typing in the search box never
// tears down and recreates its own IME session.
func (u *shellUI) rebuildHomeContent(
	shell *Shell,
	tab string,
	entries []LibraryEntry,
	folders []string,
	rect image.Rectangle,
) {
	u.homeBody.RemoveChildren()
	u.homeLastClickPath = ""
	u.homeRowContainers = make(map[string]*widget.Container)
	u.homeRowPaths = u.homeRowPaths[:0]

	rows := make([]homeRow, 0, len(entries))
	for index, entry := range entries {
		rows = append(rows, homeRow{
			number:   index + 1,
			path:     entry.Path,
			name:     entry.Name,
			favorite: shell.settings.isFavorite(entry.Path),
		})
	}

	installed := tab == homeTabInstalled && (platformLibraryFolderPickerAvailable() || !platformUsesTouchLayout())
	contentTop := u.design.px(homeTabBarHeight + 6)
	if installed {
		contentTop = u.design.px(homeTabBarHeight + homeSoftkeyHeight)
	}

	selectedPath := u.homeSelectedPath
	if !homeContainsPath(rows, selectedPath) {
		selectedPath = ""
		if len(rows) > 0 {
			selectedPath = rows[0].path
		}
	}
	u.homeSelectedPath = selectedPath

	u.homeBody.AddChild(u.homeTabBar(shell, tab))
	u.homeBody.AddChild(homeDividerAtScale(homeTabBarHeight, u.design.Scale))
	if installed {
		u.homeBody.AddChild(u.homeFolderBar(shell, folders))
		if len(folders) > 0 {
			contentTop += u.design.px(32)
			u.homeBody.AddChild(homeText(shell.tr("Games in these folders appear here."),
				u.design.Type.Caption, homeColorMuted,
				widget.AnchorLayoutData{
					Padding: &widget.Insets{Left: u.design.px(22), Top: u.design.px(homeTabBarHeight + homeSoftkeyHeight)},
				}, max(1, rect.Dx()-u.design.px(44))))
		}
	}

	u.homeBody.AddChild(u.homeRowScroll(shell, rows, contentTop, selectedPath))

	if !platformUsesTouchLayout() {
		u.homeBody.AddChild(u.homeSoftkeyBar(shell, selectedPath))
	}
}

// homeTabBar builds the green-underlined tab strip.
func (u *shellUI) homeTabBar(shell *Shell, active string) *widget.Container {
	bar := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(u.design.px(28)),
			widget.RowLayoutOpts.Padding(&widget.Insets{Left: u.design.px(22), Top: u.design.px(6)}),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionStart,
			VerticalPosition:   widget.AnchorLayoutPositionStart,
		})),
	)
	labels := map[string]string{
		homeTabRecent:    shell.tr("Recent"),
		homeTabInstalled: shell.tr("Library"),
		homeTabFavorites: shell.tr("Favorites"),
	}
	for _, tab := range shell.homeTabs() {
		bar.AddChild(u.homeTabCell(shell, tab, labels[tab], tab == active))
	}
	return bar
}

// homeTabCell is one tab: a label over a green underline shown only when active.
func (u *shellUI) homeTabCell(shell *Shell, tab, label string, active bool) *widget.Container {
	textColor := homeColorTabIdle
	underline := homeColorTransparent
	if active {
		textColor = homeColorTabActive
		underline = homeColorTabActive
	}
	tabName := tab
	cell := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(euiimage.NewNineSliceColor(homeColorTransparent)),
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(u.design.px(6)),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MouseButtonClickedHandler(func(args *widget.WidgetMouseButtonClickedEventArgs) {
				if args.Button == ebiten.MouseButtonLeft {
					shell.setHomeTab(tabName)
				}
			}),
		),
	)
	cell.AddChild(homeText(label, u.design.Type.Strong, textColor,
		widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}, 0))
	cell.AddChild(widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(euiimage.NewNineSliceColor(underline)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(u.design.px(48), u.design.px(3)),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
		),
	))
	return cell
}

// homeFolderBar builds the Installed-tab controls: add a scan root plus a
// removable chip per configured root.
func (u *shellUI) homeFolderBar(shell *Shell, folders []string) *widget.Container {
	bar := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(u.design.px(10)),
			widget.RowLayoutOpts.Padding(&widget.Insets{Left: u.design.px(22), Top: u.design.px(homeTabBarHeight + 8)}),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionStart,
			VerticalPosition:   widget.AnchorLayoutPositionStart,
		})),
	)
	addFolder := homeFlatButton(u, "+ "+shell.tr("Add folder"), homeColorTabActive, func() {
		shell.chooseLibraryFolder()
	})
	addFolder.GetWidget().Disabled = !platformLibraryFolderPickerAvailable()
	bar.AddChild(addFolder)
	for shown, folder := range folders {
		if shown >= homeMaxFolderChips {
			bar.AddChild(homeText(shell.trf("+%d", len(folders)-homeMaxFolderChips),
				u.design.Type.Caption, homeColorMuted,
				widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}, 0))
			break
		}
		target := folder
		bar.AddChild(homeFlatButton(u, "x "+shorten(filepath.Base(folder), 16), homeColorMuted, func() {
			shell.removeLibraryFolderPath(target)
		}))
	}
	return bar
}

// homeRowScroll builds the scrollable numbered title list.
func (u *shellUI) homeRowScroll(shell *Shell, rows []homeRow, top int, selectedPath string) *widget.ScrollContainer {
	content := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		)),
	)
	for _, row := range rows {
		content.AddChild(u.homeRowWidget(shell, row, row.path == selectedPath))
		u.homeRowPaths = append(u.homeRowPaths, row.path)
	}
	if len(rows) == 0 {
		area := shell.guestViewportRect(u.viewportWidth, u.viewportHeight)
		empty := widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
			widget.ContainerOpts.WidgetOpts(
				widget.WidgetOpts.MinSize(0, max(1, area.Dy()-u.design.px(homeSearchBarHeight+homeBottomBarHeight())-top)),
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
			),
		)
		empty.AddChild(u.homeEmptyContent(shell, shell.homeTab, shell.homeLibraryFolders(), area.Dx()))
		content.AddChild(empty)
	}
	var scroll *widget.ScrollContainer
	scroll = widget.NewScrollContainer(
		widget.ScrollContainerOpts.Content(content),
		widget.ScrollContainerOpts.StretchContentWidth(),
		widget.ScrollContainerOpts.Image(&widget.ScrollContainerImage{
			Idle: euiimage.NewNineSliceColor(homeColorTransparent),
			Mask: euiimage.NewNineSliceColor(color.NRGBA{0xff, 0xff, 0xff, 0xff}),
		}),
		widget.ScrollContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				StretchHorizontal: true,
				StretchVertical:   true,
				Padding:           &widget.Insets{Top: top, Bottom: u.design.px(homeBottomBarHeight())},
			}),
			widget.WidgetOpts.ScrolledHandler(func(args *widget.WidgetScrolledEventArgs) {
				scrollContainerByWheel(scroll, args.Y)
			}),
		),
	)
	u.homeScroll = scroll
	return scroll
}

// homeRowWidget is one clickable title row: number, colored tile, name, star.
func (u *shellUI) homeRowWidget(shell *Shell, row homeRow, selected bool) *widget.Container {
	background := euiimage.NewNineSliceColor(homeColorTransparent)
	if selected {
		background = euiimage.NewNineSliceColor(homeColorRowSelect)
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

	left := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(u.design.px(12)),
			widget.RowLayoutOpts.Padding(&widget.Insets{Left: u.design.px(22)}),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionStart,
			VerticalPosition:   widget.AnchorLayoutPositionCenter,
		})),
	)
	number := homeText(fmt.Sprintf("%02d", row.number), u.design.Type.Strong, homeColorNumber,
		widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}, 0)
	number.GetWidget().MinWidth = u.design.px(26)
	left.AddChild(number)
	left.AddChild(u.homeIconWidget(shell, row.path, row.name))
	title := shorten(row.name, 48)
	if actionWidth > 0 {
		width := shell.guestViewportRect(u.viewportWidth, u.viewportHeight).Dx()
		title = fitTextToWidth(title, u.design.Type.Body, max(1, width-u.design.px(22+26+homeIconSize+24+24)-actionWidth))
	}
	left.AddChild(homeText(title, u.design.Type.Body, homeColorName,
		widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}, 0))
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
			icon := drawModernIconAtScale("more", homeColorName, u.design.Scale)
			u.homeActionsIcon = &widget.GraphicImage{Idle: icon, Pressed: icon}
		}
		more := widget.NewButton(
			widget.ButtonOpts.Image(&widget.ButtonImage{
				Idle:    euiimage.NewNineSliceColor(homeColorTransparent),
				Pressed: euiimage.NewNineSliceColor(homeColorRowSelect),
			}),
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
	if platformUsesTouchLayout() {
		return 0
	}
	if currentNativeShortcutHost() != nil {
		return homeSoftkeyHeight + homeShortcutRowHeight
	}
	return homeSoftkeyHeight
}

// homeSoftkeyBar keeps the long shortcut action above Favorite and Open so it
// remains readable on narrow phones.
func (u *shellUI) homeSoftkeyBar(shell *Shell, selectedPath string) *widget.Container {
	bar := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(euiimage.NewNineSliceColor(homeColorSoftbar)),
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
	fav := homeFlatButton(u, shell.homeFavoriteActionLabel(selectedPath), homeColorStar, func() {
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
		shortcut := homeFlatButton(u, shell.tr("Create shortcut"), homeColorName, func() {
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

	open := homeFlatButton(u, shell.tr("Open"), homeColorTabActive, func() {
		shell.homeOpenPath(u.homeSelectedPath)
	})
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
	transparent := euiimage.NewNineSliceColor(homeColorTransparent)
	return widget.NewButton(
		widget.ButtonOpts.Image(&widget.ButtonImage{
			Idle:    transparent,
			Hover:   euiimage.NewNineSliceColor(color.NRGBA{0xff, 0xff, 0xff, 0x14}),
			Pressed: euiimage.NewNineSliceColor(color.NRGBA{0xff, 0xff, 0xff, 0x24}),
		}),
		widget.ButtonOpts.Text(label, u.design.Type.Strong, &widget.ButtonTextColor{
			Idle:     textColor,
			Disabled: homeColorMuted,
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

func homeDivider(top int) *widget.Container {
	return homeDividerAtScale(top, 1)
}

func homeDividerAtScale(top int, scale float64) *widget.Container {
	return widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(euiimage.NewNineSliceColor(homeColorDivider)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(0, scaledPixels(1, scale)),
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionStart,
				VerticalPosition:   widget.AnchorLayoutPositionStart,
				StretchHorizontal:  true,
				Padding:            &widget.Insets{Top: scaledPixels(top, scale)},
			}),
		),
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
	drawCenteredText(tile, letter, face, color.NRGBA{0xff, 0xff, 0xff, 0xff}, bounds, top)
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

// homeEmptyMessage explains an empty tab, or an active search filter that
// matched nothing (checked first: an empty Installed tab with a filter typed
// should explain the filter, not tell the user to add a library folder).
func homeEmptyMessage(shell *Shell, tab string, folders []string, scanning bool) string {
	if query := strings.TrimSpace(shell.homeFilterQuery); query != "" {
		return shell.trf("No titles match “%s”.", query)
	}
	switch tab {
	case homeTabInstalled:
		if scanning {
			return shell.tr("Scanning library…")
		}
		if platformUsesTouchLayout() && !platformLibraryFolderPickerAvailable() {
			return shell.tr("Open a game file to start playing.")
		}
		if len(folders) == 0 {
			return shell.tr("Add your game folder to build your library.")
		}
		return shell.tr("No games found in your library folders. Open a game file or add another folder.")
	case homeTabFavorites:
		if platformUsesTouchLayout() {
			return shell.tr("Open a title’s menu to add it to favorites.")
		}
		return shell.tr("No favorites yet. Star a title to keep it here.")
	default:
		if platformUsesTouchLayout() && !platformLibraryFolderPickerAvailable() {
			return shell.tr("Open a game file to start playing.")
		}
		return shell.tr("Open a game file to start playing, or add a folder to your library.")
	}
}

// homeSignature encodes everything the surface renders so a rebuild happens only
// when something visible changes.
func homeSignature(shell *Shell, tab string, rect image.Rectangle, entries []LibraryEntry, folders []string) string {
	builder := make([]byte, 0, 128)
	builder = fmt.Appendf(builder, "home|%dx%d|%s|scan=%t|", rect.Dx(), rect.Dy(), tab, shell.libraryScanning)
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
