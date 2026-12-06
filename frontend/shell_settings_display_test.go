package frontend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type displayRecordingBackend struct {
	NullBackend
	settings []DisplaySettings
}

func (b *displayRecordingBackend) ConfigureDisplay(settings DisplaySettings) error {
	b.settings = append(b.settings, settings)
	return nil
}

func TestWidescreenChoicesAreValidShapes(t *testing.T) {
	choices := widescreenChoices()
	if len(choices) < 2 || choices[0] != "" {
		t.Fatalf("choices = %q, want native first", choices)
	}
	for _, choice := range choices[1:] {
		if _, _, ok := parseGuestAspect(choice); !ok {
			t.Fatalf("offered choice %q does not parse", choice)
		}
	}
	for _, bad := range []string{"", "16", "16:", ":9", "0:9", "16:0", "-4:3", "a:b", "100:1"} {
		if _, _, ok := parseGuestAspect(bad); ok {
			t.Fatalf("parseGuestAspect(%q) accepted", bad)
		}
	}
}

func TestSettingsCarryLegacyWidescreenWidthToNearestShape(t *testing.T) {
	for _, test := range []struct {
		width  int
		aspect string
	}{
		{width: 0, aspect: ""},
		{width: 320, aspect: "4:3"},
		{width: 384, aspect: "4:3"},
		{width: 480, aspect: "3:2"},
		{width: 640, aspect: "16:9"},
	} {
		settings := defaultSettings()
		settings.GuestWidthOverride = test.width
		settings.normalize()
		if settings.GuestAspect != test.aspect || settings.GuestWidthOverride != 0 {
			t.Fatalf("legacy width %d -> aspect %q width %d, want %q and 0",
				test.width, settings.GuestAspect, settings.GuestWidthOverride, test.aspect)
		}
	}

	settings := defaultSettings()
	settings.GuestAspect = "21:9"
	settings.normalize()
	if settings.GuestAspect != "" {
		t.Fatalf("unoffered aspect kept as %q", settings.GuestAspect)
	}

	settings = defaultSettings()
	settings.GuestAspect = "16:10"
	settings.GuestWidthOverride = 640
	settings.normalize()
	if settings.GuestAspect != "16:10" {
		t.Fatalf("an explicit aspect was replaced by the legacy width: %q", settings.GuestAspect)
	}
}

func TestLoadSettingsMigratesSavedWidescreenWidth(t *testing.T) {
	isolateSettings(t)
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"guest_width_override":480}`), 0o644); err != nil {
		t.Fatal(err)
	}
	settings := loadSettings()
	if settings.GuestAspect != "3:2" {
		t.Fatalf("migrated aspect = %q, want 3:2", settings.GuestAspect)
	}
	if err := settings.save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	if _, ok := stored["guest_width_override"]; ok {
		t.Fatal("saved settings still carry the legacy pixel width")
	}
	if stored["guest_aspect"] != "3:2" {
		t.Fatalf("saved guest_aspect = %v", stored["guest_aspect"])
	}
}

func TestShellSendsSelectedWidescreenShapeToBackend(t *testing.T) {
	isolateSettings(t)
	backend := &displayRecordingBackend{}
	shell := NewShell(backend, nil, "")
	if len(backend.settings) == 0 || backend.settings[len(backend.settings)-1] != (DisplaySettings{}) {
		t.Fatalf("startup display settings = %+v, want native", backend.settings)
	}

	shell.setGuestAspect("16:9")
	if got := backend.settings[len(backend.settings)-1]; got != (DisplaySettings{AspectX: 16, AspectY: 9}) {
		t.Fatalf("16:9 sent %+v", got)
	}
	if got := shell.widescreenChoiceIndex(widescreenChoices()); widescreenChoices()[got] != "16:9" {
		t.Fatalf("dropdown shows %q", widescreenChoices()[got])
	}
	if got := shell.widescreenLabel("16:9"); got != "16:9" {
		t.Fatalf("label = %q", got)
	}

	shell.setGuestAspect("bogus")
	if got := backend.settings[len(backend.settings)-1]; got != (DisplaySettings{}) {
		t.Fatalf("invalid choice sent %+v, want native", got)
	}
	if shell.settings.GuestAspect != "" {
		t.Fatalf("invalid choice stored as %q", shell.settings.GuestAspect)
	}
	if got := shell.widescreenLabel(""); got != shell.tr("Off (native width)") {
		t.Fatalf("native label = %q", got)
	}
}
