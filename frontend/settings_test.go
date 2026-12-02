package frontend

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestAddRecentDeduplicatesAndLimits(t *testing.T) {
	settings := defaultSettings()
	for index := 0; index < recentFileLimit+3; index++ {
		settings.addRecent(filepath.Join("games", fmt.Sprintf("%02d.dat", index)), "", "", false)
	}
	if len(settings.RecentFiles) != recentFileLimit {
		t.Fatalf("recent count = %d, want %d", len(settings.RecentFiles), recentFileLimit)
	}
	settings.addRecent(settings.RecentFiles[4].Path, settings.RecentFiles[4].Name, "", false)
	if len(settings.RecentFiles) != recentFileLimit {
		t.Fatalf("deduplication changed count to %d", len(settings.RecentFiles))
	}
}

// TestAddRecentKeepsDisplayNameSeparateFromPath guards the fix for a drop's
// temporary cache path or an Android content:// URI showing up as the
// "name": addRecent must store the display name it was opened under
// alongside the path, and a later re-add with no name must not blank it out.
func TestAddRecentKeepsDisplayNameSeparateFromPath(t *testing.T) {
	settings := defaultSettings()
	cachePath := filepath.Join("cache", "drop-a1b2c3.gba")
	wantPath, err := filepath.Abs(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	settings.addRecent(cachePath, "My Game.gba", "", false)
	if got := settings.RecentFiles[0]; got.Path != wantPath || got.Name != "My Game.gba" {
		t.Fatalf("recent entry = %#v", got)
	}
	settings.addRecent(cachePath, "", "", false)
	if got := settings.RecentFiles[0]; got.Name != "My Game.gba" {
		t.Fatalf("re-add with no name blanked the display name: %#v", got)
	}
}

func TestLibraryFoldersAddAndRemoveDeduplicate(t *testing.T) {
	settings := defaultSettings()
	root := filepath.Join("games", "wipi")
	if !settings.addLibraryFolder(root) {
		t.Fatal("first add reported no change")
	}
	if settings.addLibraryFolder(root) {
		t.Fatal("duplicate folder was added a second time")
	}
	if len(settings.GameLibraryFolders) != 1 {
		t.Fatalf("library folders = %v", settings.GameLibraryFolders)
	}
	if !settings.removeLibraryFolder(root) {
		t.Fatal("remove reported no change")
	}
	if len(settings.GameLibraryFolders) != 0 {
		t.Fatalf("library folders after remove = %v", settings.GameLibraryFolders)
	}
	if settings.removeLibraryFolder(root) {
		t.Fatal("removing an absent folder reported a change")
	}
}

func TestFavoritesToggleAndNormalizeRoundTrip(t *testing.T) {
	settings := defaultSettings()
	path := filepath.Join("games", "star.dat")
	if !settings.toggleFavorite(path) {
		t.Fatal("first toggle did not star the title")
	}
	if !settings.isFavorite(path) {
		t.Fatal("isFavorite false after starring")
	}
	// A hand-edited file with a duplicate must collapse on normalize.
	settings.FavoriteFiles = append(settings.FavoriteFiles, settings.FavoriteFiles[0])
	settings.normalize()
	if len(settings.FavoriteFiles) != 1 {
		t.Fatalf("normalize left duplicate favorites: %v", settings.FavoriteFiles)
	}
	if settings.toggleFavorite(path) {
		t.Fatal("second toggle did not unstar the title")
	}
	if settings.isFavorite(path) {
		t.Fatal("isFavorite true after unstarring")
	}
}

func TestSettingsNormalizePreservesMutedZeroVolume(t *testing.T) {
	settings := defaultSettings()
	settings.Volume = 0
	settings.normalize()
	if settings.Volume != 0 {
		t.Fatalf("Volume = %d, want 0", settings.Volume)
	}
}

func TestAudioChannelsDefaultToMonoAndNormalizeInvalidValues(t *testing.T) {
	settings := defaultSettings()
	if settings.AudioChannels != 1 {
		t.Fatalf("default audio channels = %d, want mono", settings.AudioChannels)
	}
	settings.AudioChannels = 2
	settings.normalize()
	if settings.AudioChannels != 2 {
		t.Fatalf("stereo normalized to %d", settings.AudioChannels)
	}
	settings.AudioChannels = 7
	settings.normalize()
	if settings.AudioChannels != 1 {
		t.Fatalf("invalid audio channels normalized to %d, want mono", settings.AudioChannels)
	}
}

func TestSettingsNormalizeRepairsDisplayOptions(t *testing.T) {
	settings := defaultSettings()
	settings.Language = "fr"
	settings.ThemeMode = "blue"
	settings.Rotation = 17
	settings.ScreenLayout = "broken"
	settings.Filter = "broken"
	settings.DisplayEffect = "broken"
	settings.DisplayEffectStrength = 140
	settings.StateSlot = 99
	settings.Speed = 4.5
	settings.normalize()
	if settings.Rotation != 0 ||
		settings.Language != string(LanguageEnglish) ||
		settings.ThemeMode != "light" ||
		settings.ScreenLayout != "center" ||
		settings.Filter != "nearest" ||
		settings.DisplayEffect != displayEffectOff ||
		settings.DisplayEffectStrength != displayEffectStrengthMax ||
		settings.StateSlot != 0 ||
		settings.Speed != 1 {
		t.Fatalf("normalized settings = %#v", settings)
	}
}

func TestSettingsNormalizePreservesTenthSpeed(t *testing.T) {
	settings := defaultSettings()
	settings.Speed = 3.7
	settings.normalize()
	if settings.Speed != 3.7 {
		t.Fatalf("normalized speed = %g, want 3.7", settings.Speed)
	}
}

func TestDisplayEffectPresetsHaveAStableCycleOrder(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)

	shell := &Shell{settings: defaultSettings()}
	if shell.settings.DisplayEffect != displayEffectOff {
		t.Fatalf("default display effect = %q, want Original", shell.settings.DisplayEffect)
	}
	shell.settings.DisplayEffect = displayEffectCRTTV
	want := displayEffectChoices()
	for _, effect := range want {
		shell.cycleDisplayEffect()
		if shell.settings.DisplayEffect != effect {
			t.Fatalf("cycled display effect = %q, want %q", shell.settings.DisplayEffect, effect)
		}
	}
}

func TestDisplayEffectPresetChoicesMatchTheProductOrder(t *testing.T) {
	want := []string{
		displayEffectOff,
		displayEffectFeaturePhoneTFT,
		displayEffectFeaturePhoneSTN,
		displayEffectSmoothPixel,
		displayEffectCRTTV,
	}
	if got := displayEffectChoices(); !slices.Equal(got, want) {
		t.Fatalf("display effect choices = %q, want %q", got, want)
	}
	for _, effect := range want {
		if displayEffectValueLabel(effect) == "" {
			t.Errorf("display effect %q has no label", effect)
		}
	}
}

func TestTextureFilterChoicesIncludeCrispFit(t *testing.T) {
	want := []string{
		textureFilterNearest,
		textureFilterLinear,
		textureFilterCrispFit,
	}
	if got := textureFilterChoices(); !slices.Equal(got, want) {
		t.Fatalf("texture filter choices = %q, want %q", got, want)
	}
	for _, filter := range want {
		if textureFilterValueLabel(filter) == "" {
			t.Errorf("texture filter %q has no label", filter)
		}
	}
}

func TestTextureFilterCyclesIndependentlyFromDisplayEffect(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{settings: defaultSettings()}
	shell.settings.Language = string(LanguageEnglish)
	want := []string{
		textureFilterLinear,
		textureFilterCrispFit,
		textureFilterNearest,
	}
	for _, filter := range want {
		shell.cycleFilter()
		profile := shell.displayProfile()
		if profile.Filter != filter {
			t.Fatalf("cycled texture filter = %q, want %q", profile.Filter, filter)
		}
		if profile.DisplayEffect != displayEffectOff {
			t.Fatalf("texture filter changed display effect to %q", profile.DisplayEffect)
		}
	}
	if got := shell.displayPresentationValueLabel(); got != "Nearest" {
		t.Fatalf("combined display label = %q", got)
	}
}

func TestLegacyCrispFitEffectMigratesToTextureFilter(t *testing.T) {
	settings := defaultSettings()
	settings.Filter = textureFilterLinear
	settings.DisplayEffect = legacyDisplayEffectCrispFit
	settings.normalize()
	if settings.Filter != textureFilterCrispFit ||
		settings.DisplayEffect != displayEffectOff {
		t.Fatalf("migrated Crisp Fit settings = %#v", settings)
	}
}

func TestLegacySettingsMigrateToFeaturePhoneTFT(t *testing.T) {
	settings := defaultSettings()
	if err := json.Unmarshal([]byte(`{"filter":"linear","display_effect":"feature-phone"}`), &settings); err != nil {
		t.Fatal(err)
	}
	settings.normalize()
	if settings.Filter != "linear" ||
		settings.DisplayEffect != displayEffectFeaturePhoneTFT ||
		settings.DisplayEffectStrength != displayEffectStrengthDefault {
		t.Fatalf("legacy display settings = %#v", settings)
	}
}

func TestPerTitleDisplayProfileDoesNotChangeGlobalDefaults(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{
		settings: defaultSettings(),
		input:    &InputInfo{DisplayName: "first.dat", SHA256: "ABC123"},
	}
	global := shell.settings.globalDisplayProfile()

	shell.cycleRotation()
	shell.toggleAspectRatio()
	shell.setDisplayEffectStrength(40)

	first := shell.settings.TitleDisplays["sha256:abc123"]
	if first.Rotation != 90 || first.PreserveAspect ||
		first.DisplayEffectStrength != 40 {
		t.Fatalf("first title display profile = %#v", first)
	}
	if got := shell.settings.globalDisplayProfile(); got != global {
		t.Fatalf("title changes modified global display defaults: got %#v, want %#v", got, global)
	}

	shell.input = &InputInfo{DisplayName: "second.dat", SHA256: "def456"}
	if got := shell.displayProfile(); got != global {
		t.Fatalf("new title inherited %#v, want global %#v", got, global)
	}
	shell.cycleScreenLayout()

	shell.input = &InputInfo{DisplayName: "first-renamed.dat", SHA256: "ABC123"}
	if got := shell.displayProfile(); got != first {
		t.Fatalf("first title restored %#v, want %#v", got, first)
	}
	shell.input = nil
	if got := shell.displayProfile(); got != global {
		t.Fatalf("closing the title restored %#v, want global %#v", got, global)
	}
	loaded := loadSettings()
	if got := loaded.TitleDisplays["sha256:abc123"]; got != first {
		t.Fatalf("persisted first title profile = %#v, want %#v", got, first)
	}
}

func TestDisplayProfilesNormalizeTheirOwnValues(t *testing.T) {
	settings := defaultSettings()
	settings.TitleDisplays["sha256:broken"] = DisplayProfile{
		Rotation:              45,
		ScreenLayout:          "outside",
		Filter:                "blurred",
		DisplayEffect:         "unknown",
		DisplayEffectStrength: -20,
	}
	settings.normalize()

	profile := settings.TitleDisplays["sha256:broken"]
	if profile.Rotation != 0 ||
		profile.ScreenLayout != "center" ||
		profile.Filter != "nearest" ||
		profile.DisplayEffect != displayEffectOff ||
		profile.DisplayEffectStrength != displayEffectStrengthMin {
		t.Fatalf("normalized title display profile = %#v", profile)
	}
}

func TestDefaultSettingsRequireIntegratedWelcome(t *testing.T) {
	settings := defaultSettings()
	if settings.WelcomeCompleted {
		t.Fatal("fresh settings unexpectedly skip the integrated Welcome")
	}
	if settings.UpdateChannel != string(updateChannelStable) {
		t.Fatalf("fresh update channel = %q", settings.UpdateChannel)
	}
}

func TestIssueReportHistoryDeduplicatesValidEntriesAndLimitsSize(t *testing.T) {
	settings := defaultSettings()
	for index := 0; index < issueReportHistoryLimit+3; index++ {
		settings.rememberIssueReport(IssueReportRecord{
			ReportID: fmt.Sprintf(
				"%08x-1111-4111-8111-111111111111",
				index,
			),
			IssueURL: fmt.Sprintf(
				"https://github.com/mirusu400/aram-frontend/issues/%d",
				index+1,
			),
			Capability: "aram_rpt_" + strings.Repeat("A", 43),
			Repository: "aram-frontend",
			Situation:  fmt.Sprintf("Report %d", index),
			CreatedAt:  time.Unix(int64(index+1), 0).UTC(),
		})
	}
	if len(settings.IssueReports) != issueReportHistoryLimit {
		t.Fatalf(
			"report history count = %d, want %d",
			len(settings.IssueReports),
			issueReportHistoryLimit,
		)
	}
	latest := settings.IssueReports[0]
	settings.rememberIssueReport(latest)
	if len(settings.IssueReports) != issueReportHistoryLimit ||
		settings.IssueReports[0] != latest {
		t.Fatalf("deduplicated report history = %#v", settings.IssueReports)
	}

	settings.IssueReports = append(settings.IssueReports, IssueReportRecord{
		ReportID:   "not-a-report-id",
		IssueURL:   "https://example.com/not-an-issue",
		Capability: "invalid",
		Repository: "aram-frontend",
		Situation:  "Invalid",
		CreatedAt:  time.Now(),
	})
	settings.normalize()
	if len(settings.IssueReports) != issueReportHistoryLimit {
		t.Fatalf("invalid report survived normalization: %#v", settings.IssueReports)
	}
}

func TestSettingsNormalizeRepairsControllerOptions(t *testing.T) {
	settings := defaultSettings()
	settings.GamepadLayout = "broken"
	settings.GamepadDeadzone = 5
	settings.normalize()
	if settings.GamepadLayout != "standard" ||
		settings.GamepadDeadzone != 30 {
		t.Fatalf("normalized controller settings = %#v", settings)
	}
	if !settings.GamepadEnabled || !settings.GamepadAnalog {
		t.Fatalf("default controller switches were changed = %#v", settings)
	}
}

func TestLegacySettingsReceiveControllerDefaults(t *testing.T) {
	settings := defaultSettings()
	if err := json.Unmarshal([]byte(`{"keyboard_profile":"wasd"}`), &settings); err != nil {
		t.Fatal(err)
	}
	settings.normalize()

	if !settings.GamepadEnabled ||
		settings.GamepadLayout != "standard" ||
		!settings.GamepadAnalog ||
		settings.GamepadDeadzone != 30 {
		t.Fatalf("legacy controller settings = %#v", settings)
	}
	// keyboard_profile is intentionally ignored now: both historical presets
	// are built-in aliases, so a legacy WASD preference needs no migration.
	bindings := keyboardInputBindingsForProfile(settings.globalControllerProfile())
	for _, key := range []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyW} {
		found := false
		for _, binding := range bindings {
			if binding.Control == "up" && binding.Key == key {
				found = true
			}
		}
		if !found {
			t.Errorf("legacy settings did not enable %s for up", key)
		}
	}
}

func TestSettingsNoLongerWriteKeyboardProfile(t *testing.T) {
	data, err := json.Marshal(defaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"keyboard_profile"`) {
		t.Fatalf("removed keyboard profile was still persisted: %s", data)
	}
}

func TestControlsSettingsOmitKeyboardProfile(t *testing.T) {
	shell := &Shell{settings: defaultSettings()}
	u := &shellUI{settingsSection: "Controls"}
	for _, row := range u.settingsRowModels(shell) {
		if row.label == "Keyboard profile" {
			t.Fatal("Controls still exposes the removed keyboard profile")
		}
	}
}

func TestPerTitleControllerProfileDoesNotChangeGlobalDefaults(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{
		settings: defaultSettings(),
		input:    &InputInfo{DisplayName: "example.dat", SHA256: "abc123"},
	}
	shell.settings.PerTitleControls = true

	option, ok := gamepadButtonOptionByID("face-east")
	if !ok {
		t.Fatal("face-east gamepad option is unavailable")
	}
	shell.applyGamepadBinding("ok", option)

	title := shell.settings.TitleControllers["sha256:abc123"]
	if title.GamepadBindings["ok"] != "face-east" {
		t.Fatalf("title confirm binding = %#v", title.GamepadBindings)
	}
	if shell.settings.GamepadBindings["ok"] != "" {
		t.Fatalf("global binding was modified = %#v", shell.settings.GamepadBindings)
	}
	if shell.controllerProfile().GamepadLayout != "custom" {
		t.Fatalf("effective title profile = %#v", shell.controllerProfile())
	}

	shell.resetControllerBindings()
	if _, ok := shell.settings.TitleControllers["sha256:abc123"]; ok {
		t.Fatal("title override remained after reset")
	}
}

func TestShortenPreservesKoreanRunes(t *testing.T) {
	if got := shorten("마법홀게임실행", 5); got != "마법..." {
		t.Fatalf("shorten Korean = %q", got)
	}
}

func TestSliderSettingSettersClamp(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{settings: defaultSettings()}

	shell.setVolume(150)
	if shell.settings.Volume != 150 {
		t.Fatalf("setVolume(150) = %d, want 150", shell.settings.Volume)
	}
	shell.setVolume(240)
	if shell.settings.Volume != 200 {
		t.Fatalf("setVolume(240) = %d, want clamped to 200", shell.settings.Volume)
	}
	shell.setVolume(-10)
	if shell.settings.Volume != 0 {
		t.Fatalf("setVolume(-10) = %d, want clamped to 0", shell.settings.Volume)
	}
	shell.setAudioLatency(5)
	if shell.settings.AudioLatencyMS != 20 {
		t.Fatalf("setAudioLatency(5) = %d, want clamped to 20", shell.settings.AudioLatencyMS)
	}
	shell.setAudioLatency(999)
	if shell.settings.AudioLatencyMS != 250 {
		t.Fatalf("setAudioLatency(999) = %d, want clamped to 250", shell.settings.AudioLatencyMS)
	}
	shell.setStateSlot(42)
	if shell.settings.StateSlot != 9 {
		t.Fatalf("setStateSlot(42) = %d, want clamped to 9", shell.settings.StateSlot)
	}
	shell.setStateSlot(-3)
	if shell.settings.StateSlot != 0 {
		t.Fatalf("setStateSlot(-3) = %d, want clamped to 0", shell.settings.StateSlot)
	}
	shell.setDisplayEffectStrength(150)
	if got := shell.displayProfile().DisplayEffectStrength; got != displayEffectStrengthMax {
		t.Fatalf("setDisplayEffectStrength(150) = %d, want %d", got, displayEffectStrengthMax)
	}
	shell.setDisplayEffectStrength(-10)
	if got := shell.displayProfile().DisplayEffectStrength; got != displayEffectStrengthMin {
		t.Fatalf("setDisplayEffectStrength(-10) = %d, want %d", got, displayEffectStrengthMin)
	}
}

func TestGraphicsSettingsExposePerTitleStrengthSlider(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{
		settings: defaultSettings(),
		input:    &InputInfo{DisplayName: "example.dat", SHA256: "abc123"},
	}
	shell.settings.DisplayEffect = displayEffectFeaturePhoneTFT
	u := &shellUI{settingsSection: "Graphics"}
	var foundScope, foundStrength bool
	for _, row := range u.settingsRowModels(shell) {
		switch row.label {
		case "Display profile":
			foundScope = row.value == "This title"
		case "Filter strength":
			if row.slider == nil || row.disabled {
				t.Fatalf("filter strength row = %#v", row)
			}
			if row.slider.min != 0 || row.slider.max != 10 || row.slider.value() != 10 {
				t.Fatalf("filter strength slider = %#v, value %d", row.slider, row.slider.value())
			}
			row.slider.apply(6)
			foundStrength = shell.displayProfile().DisplayEffectStrength == 60
		}
	}
	if !foundScope || !foundStrength {
		t.Fatalf("graphics rows missing scope=%t strength=%t", foundScope, foundStrength)
	}
	if shell.settings.DisplayEffectStrength != displayEffectStrengthDefault {
		t.Fatal("per-title strength slider changed the global default")
	}
}

// TestGraphicsDisplayFilterRowIsADropdown pins the graphics "Display filter"
// control to a dropdown whose entries cover every display filter and whose
// selection writes straight through to the saved profile. It replaced a
// click-to-cycle action; a regression back to an action would drop the
// dropdown and this fails.
func TestGraphicsDisplayFilterRowIsADropdown(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{
		settings: defaultSettings(),
		input:    &InputInfo{DisplayName: "example.dat", SHA256: "abc123"},
	}
	u := &shellUI{settingsSection: "Graphics"}

	var row *settingsRowModel
	for i := range u.settingsRowModels(shell) {
		if u.settingsRowModels(shell)[i].label == "Display filter" {
			r := u.settingsRowModels(shell)[i]
			row = &r
			break
		}
	}
	if row == nil {
		t.Fatal("Graphics section is missing the Display filter row")
	}
	if row.action != nil {
		t.Fatal("Display filter row still has a click-to-cycle action")
	}
	if row.dropdown == nil {
		t.Fatal("Display filter row has no dropdown")
	}
	choices := displayEffectChoices()
	if row.dropdown.count != len(choices) {
		t.Fatalf("dropdown count = %d, want %d", row.dropdown.count, len(choices))
	}
	for i, effect := range choices {
		want := shell.tr(displayEffectValueLabel(effect))
		if got := row.dropdown.label(i); got != want {
			t.Fatalf("dropdown label(%d) = %q, want %q", i, got, want)
		}
	}
	// value() reflects the saved effect, and apply() writes the picked one back.
	target := displayEffectIndex(displayEffectCRTTV)
	row.dropdown.apply(target)
	if got := shell.displayProfile().DisplayEffect; got != displayEffectCRTTV {
		t.Fatalf("after apply(%d) effect = %q, want %q", target, got, displayEffectCRTTV)
	}
	if got := row.dropdown.value(); got != target {
		t.Fatalf("dropdown value() = %d, want %d", got, target)
	}
}

func TestGraphicsTextureFilterIsIndependentDropdown(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{settings: defaultSettings()}
	u := &shellUI{settingsSection: "Graphics"}

	for _, row := range u.settingsRowModels(shell) {
		if row.label != "Texture filter" {
			continue
		}
		if row.disabled || row.dropdown == nil || row.action != nil {
			t.Fatalf("texture filter row = %#v", row)
		}
		if row.dropdown.count != len(textureFilterChoices()) {
			t.Fatalf("texture filter dropdown count = %d, want %d",
				row.dropdown.count, len(textureFilterChoices()))
		}
		row.dropdown.apply(textureFilterIndex(textureFilterLinear))
		if got := shell.displayProfile(); got.Filter != textureFilterLinear ||
			got.DisplayEffect != displayEffectOff {
			t.Fatalf("combined display profile = %#v", got)
		}
		return
	}
	t.Fatal("Graphics section is missing the Texture filter row")
}

func TestSpeedPresetIndexPicksClosest(t *testing.T) {
	cases := []struct {
		speed float64
		index int
	}{
		{0.5, 0}, {1, 5}, {1.1, 6}, {1.5, 10}, {2, 15}, {2.5, 20}, {3, 25}, {4, 35},
		{0, 0}, {1.44, 9}, {3.94, 34}, {100, 35},
	}
	for _, c := range cases {
		if got := speedPresetIndex(c.speed); got != c.index {
			t.Fatalf("speedPresetIndex(%g) = %d, want %d", c.speed, got, c.index)
		}
	}
}

func TestSpeedPresetsAdvanceInTenths(t *testing.T) {
	if len(speedPresets) != 36 {
		t.Fatalf("len(speedPresets) = %d, want 36", len(speedPresets))
	}
	for index, speed := range speedPresets {
		want := float64(index+5) / 10
		if speed != want {
			t.Fatalf("speedPresets[%d] = %g, want %g", index, speed, want)
		}
	}
}

func TestDesktopSettingsSpeedSliderUsesTenths(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{settings: defaultSettings()}
	u := &shellUI{settingsSection: "General"}

	for _, row := range u.settingsRowModels(shell) {
		if row.label != "Emulation speed" {
			continue
		}
		if row.slider == nil {
			t.Fatal("Emulation speed is not a slider")
		}
		if row.slider.min != 0 || row.slider.max != 35 || row.slider.value() != 5 {
			t.Fatalf("speed slider range/value = %d..%d/%d, want 0..35/5", row.slider.min, row.slider.max, row.slider.value())
		}
		if got := row.slider.format(6); got != "1.1x" {
			t.Fatalf("speed slider step 6 label = %q, want %q", got, "1.1x")
		}
		row.slider.apply(6)
		if shell.settings.Speed != 1.1 {
			t.Fatalf("speed slider step 6 applied %g, want 1.1", shell.settings.Speed)
		}
		return
	}
	t.Fatal("General settings is missing the Emulation speed slider")
}

func TestTouchSettingsUseDropdownsInsteadOfSliders(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{settings: defaultSettings()}
	u := &shellUI{}
	wantCounts := map[string]int{
		"Emulation speed":   36,
		"Filter strength":   11,
		"Volume":            41,
		"Requested latency": 24,
		"Touch button size": 7,
	}
	var speed, latency *settingsDropdownModel
	for _, section := range []string{"General", "Graphics", "Audio", "Controls"} {
		u.settingsSection = section
		for _, row := range u.settingsRowModelsForLayout(shell, true) {
			if row.slider != nil {
				t.Errorf("touch %q unexpectedly uses a slider", row.label)
			}
			want, ok := wantCounts[row.label]
			if !ok {
				continue
			}
			if row.dropdown == nil {
				t.Errorf("touch %q is not a dropdown", row.label)
				continue
			}
			if row.dropdown.count != want {
				t.Errorf("touch %q dropdown count = %d, want %d",
					row.label, row.dropdown.count, want)
			}
			switch row.label {
			case "Emulation speed":
				speed = row.dropdown
			case "Requested latency":
				latency = row.dropdown
			}
			delete(wantCounts, row.label)
		}
	}
	if len(wantCounts) != 0 {
		t.Fatalf("touch settings are missing converted controls: %v", wantCounts)
	}
	if speed.value() != 5 {
		t.Fatalf("speed dropdown value = %d, want 5", speed.value())
	}
	if got := speed.label(6); got != "1.1x" {
		t.Fatalf("speed dropdown entry 6 label = %q, want %q", got, "1.1x")
	}
	speed.apply(25)
	if shell.settings.Speed != 3 {
		t.Fatalf("speed dropdown entry 25 applied %g, want 3", shell.settings.Speed)
	}
	if latency.value() != 4 {
		t.Fatalf("latency dropdown value = %d, want 4", latency.value())
	}
	if got := latency.label(0); got != "20 ms" {
		t.Fatalf("latency dropdown entry 0 label = %q, want %q", got, "20 ms")
	}
	latency.apply(23)
	if shell.settings.AudioLatencyMS != 250 {
		t.Fatalf("latency dropdown entry 23 applied %d ms, want 250 ms",
			shell.settings.AudioLatencyMS)
	}
	if speed.count != 36 || speed.value() != 25 {
		t.Fatalf("speed dropdown count/value = %d/%d, want 36/25",
			speed.count, speed.value())
	}
}

func TestCycleSpeedAdvancesThroughPresets(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("APPDATA", temporary)
	t.Setenv("XDG_CONFIG_HOME", temporary)
	shell := &Shell{settings: defaultSettings()}
	shell.settings.Speed = 1

	expected := []float64{1.1, 1.2, 1.3}
	for _, want := range expected {
		shell.cycleSpeed()
		if shell.settings.Speed != want {
			t.Fatalf("cycleSpeed advanced to %g, want %g", shell.settings.Speed, want)
		}
	}

	shell.settings.Speed = 4
	shell.cycleSpeed()
	if shell.settings.Speed != 0.5 {
		t.Fatalf("cycleSpeed wrapped to %g, want 0.5", shell.settings.Speed)
	}
}

// TestSettingsDefaultCPUIsFastestAvailable pins the CPU default to the
// backend-resolved "fastest" rather than a named core, and migrates the older
// "jit" default forward. Naming a core in the stored settings is what made the
// choice wrong on platforms that do not have it and stale once a faster core
// landed; "fastest" is resolved by the backend at open time and always exists.
func TestCPUProfilingDefaultMatchesPlatformAndPersistsOff(t *testing.T) {
	want := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	if got := defaultSettings().CPUProfile; got != want {
		t.Fatalf("CPU profiling default on %s = %t, want %t", runtime.GOOS, got, want)
	}
	// Dropping omitempty is what lets an explicit off survive a save/load
	// round trip instead of being omitted and defaulting back on.
	blob, err := json.Marshal(Settings{CPUProfile: false})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(blob), `"cpu_profile":false`) {
		t.Fatalf("cpu_profile was omitted from %s", blob)
	}
	loaded := defaultSettings()
	if err := json.Unmarshal(blob, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.CPUProfile {
		t.Fatal("an explicit off did not survive a load over the on default")
	}
}

func TestSettingsDefaultCPUIsFastestAvailable(t *testing.T) {
	if got := defaultSettings().CPUChoice; got != "fastest" {
		t.Fatalf("default CPUChoice = %q, want %q", got, "fastest")
	}
	for _, stored := range []string{"", "jit"} {
		s := defaultSettings()
		s.CPUChoice = stored
		s.normalize()
		if s.CPUChoice != "fastest" {
			t.Fatalf("stored CPUChoice %q normalized to %q, want %q", stored, s.CPUChoice, "fastest")
		}
	}
	// An explicit choice of a specific core is preserved.
	for _, stored := range []string{"precise", "native"} {
		s := defaultSettings()
		s.CPUChoice = stored
		s.normalize()
		if s.CPUChoice != stored {
			t.Fatalf("explicit CPUChoice %q was rewritten to %q", stored, s.CPUChoice)
		}
	}
}

// TestAddRecentMergesSameContentAcrossPaths covers a mobile host that copies
// every picked document to a fresh private path, and a desktop drop of the
// same file from a second folder: one title must not pile up as several
// recent rows, so an entry whose content hash matches is replaced.
func TestAddRecentMergesSameContentAcrossPaths(t *testing.T) {
	settings := defaultSettings()
	settings.addRecent(filepath.Join("imports", "a1-game.zip"), "Game", "ABCDEF", false)
	settings.addRecent(filepath.Join("imports", "b2-game.zip"), "Game", "abcdef", false)
	settings.addRecent(filepath.Join("imports", "c3-other.zip"), "Other", "123456", false)
	if len(settings.RecentFiles) != 2 {
		t.Fatalf("recent entries = %#v, want the two distinct titles", settings.RecentFiles)
	}
	wantPath, _ := filepath.Abs(filepath.Join("imports", "b2-game.zip"))
	if got := settings.RecentFiles[1]; got.Path != wantPath || got.SHA256 != "abcdef" {
		t.Fatalf("merged entry = %#v, want the newest path for the shared hash", got)
	}
	// A hash-less add for the same path still merges by path.
	settings.addRecent(filepath.Join("imports", "b2-game.zip"), "", "", false)
	if len(settings.RecentFiles) != 2 || settings.RecentFiles[0].Name != "Game" {
		t.Fatalf("path-only re-add = %#v", settings.RecentFiles)
	}
}
