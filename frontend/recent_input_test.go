package frontend

import (
	"errors"
	"path/filepath"
	"testing"
)

type memoryRecentPicker struct {
	fixedPicker
	data []byte
	err  error
}

func (p *memoryRecentPicker) storeRecentInput(name string, data []byte) (string, error) {
	if p.err != nil {
		return "", p.err
	}
	p.data = data
	return filepath.Join(p.path, name), nil
}

func (p *memoryRecentPicker) loadRecentInput(string) ([]byte, error) { return p.data, p.err }
func (*memoryRecentPicker) forgetRecentInput(string)                 {}

func TestBrowserRecentReopensOriginalBytesAndFilename(t *testing.T) {
	isolateSettings(t)
	picker := &memoryRecentPicker{fixedPicker: fixedPicker{path: t.TempDir()}}
	backend := &openRecordingBackend{requests: make(chan OpenRequest, 2)}
	shell := NewShell(backend, picker, "")
	shell.openRequest(OpenRequest{DisplayName: "original.zip", Data: []byte("game")})
	shell.consumeBackendResult(<-shell.backendResults)
	<-backend.requests

	// Reconstruct the shell from saved settings, as happens on a browser reload.
	reloaded := NewShell(backend, picker, "")
	entries := reloaded.settings.RecentFiles
	if len(entries) != 1 || entries[0].Name != "synthetic.dat" {
		t.Fatalf("recent entries = %+v", entries)
	}
	reloaded.homeOpenPath(entries[0].Path)
	reloaded.consumeBackendResult(<-reloaded.backendResults)
	request := <-backend.requests
	if string(request.Data) != "game" || request.DisplayName != "original.zip" {
		t.Fatalf("reopened request = %+v", request)
	}
}

func TestBrowserUnavailableStorageStillOpensGame(t *testing.T) {
	isolateSettings(t)
	picker := &memoryRecentPicker{err: errors.New("storage disabled")}
	backend := &openRecordingBackend{requests: make(chan OpenRequest, 1)}
	shell := NewShell(backend, picker, "")
	shell.openRequest(OpenRequest{DisplayName: "original.zip", Data: []byte("game")})
	shell.consumeBackendResult(<-shell.backendResults)
	if shell.input == nil || len(shell.settings.RecentFiles) != 0 || shell.stateNotice == "" {
		t.Fatalf("input = %v, recent = %v, notice = %q", shell.input, shell.settings.RecentFiles, shell.stateNotice)
	}
}
