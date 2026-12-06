//go:build !js || !wasm

package frontend

import (
	"os"
	"path/filepath"
	"testing"
)

// These tests cover the filesystem settings store (settings_store_file.go);
// the web/wasm build stores settings in localStorage instead.

// TestWriteSettingsBlobLeavesNoTempFileBehind guards the atomic write/rename
// in writeFileAtomically: settings.save runs on nearly every setting change,
// so a stray *.tmp file left behind on every successful write would otherwise
// accumulate in the config directory for as long as the app is used.
func TestWriteSettingsBlobLeavesNoTempFileBehind(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)

	settings := defaultSettings()
	settings.RecentFiles = []RecentEntry{{Path: "probe-marker.dat"}}
	if err := settings.save(); err != nil {
		t.Fatal(err)
	}
	if err := settings.save(); err != nil {
		t.Fatal(err)
	}

	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("settings directory = %v, want only %q", entries, filepath.Base(path))
	}
}

// TestWriteFileAtomicallyPreservesExistingFileOnFailure covers the crash
// window writeFileAtomically closes: a process torn down mid-write (a crash,
// a forced quit, a power loss) must never leave settings.json truncated,
// since loadSettings treats a file that fails to parse as no settings file at
// all and silently resets everything - the recent titles list included -
// back to defaults. A write that cannot even create its temp file (simulated
// here with a missing directory) must leave whatever was already on disk
// untouched rather than losing it.
func TestWriteFileAtomicallyPreservesExistingFileOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"original":true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	missingDir := filepath.Join(dir, "does-not-exist")
	if err := writeFileAtomically(missingDir, path, []byte(`{"new":true}`)); err == nil {
		t.Fatal("write with a missing temp directory unexpectedly succeeded")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"original":true}` {
		t.Fatalf("existing file = %q, want it untouched by the failed write", data)
	}
}
