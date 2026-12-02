package frontend

import (
	"context"
	"slices"
	"testing"
	"time"
)

type firmwareCapableBackend struct {
	NullBackend
	supported bool
}

func (b firmwareCapableBackend) SupportsFirmware() bool { return b.supported }

type localSIMBackend struct {
	NullBackend
	inserted  bool
	restarted chan bool
}

func (b *localSIMBackend) OfflineSIM() (bool, bool) { return b.inserted, true }
func (b *localSIMBackend) RestartWithOfflineSIM(_ context.Context, inserted bool) error {
	b.restarted <- inserted
	return nil
}

func TestOfflineSIMMenuRestartsWithSelectedSlot(t *testing.T) {
	b := &localSIMBackend{restarted: make(chan bool, 1)}
	s := NewShell(b, nil, "")
	s.settings.Language = string(LanguageEnglish)
	m := s.menus[slices.IndexFunc(s.menus, func(m Menu) bool { return m.Label == "Emulation" })]
	find := func() int {
		return slices.IndexFunc(m.visibleCommands(s), func(c Command) bool { return c.ID == "emu.offline_sim" })
	}
	if find() != -1 {
		t.Fatal("SIM command shown without a loaded handset")
	}
	s.input = &InputInfo{}
	for _, inserted := range []bool{true, false} {
		b.inserted = inserted
		want := "Restart with offline test SIM"
		if inserted {
			want = "Restart with empty SIM slot"
		}
		i := find()
		if i < 0 || m.visibleCommands(s)[i].DisplayLabel(s) != want {
			t.Fatalf("wrong SIM action for inserted=%t", inserted)
		}
		s.dispatchCommand("emu.offline_sim")
		select {
		case got := <-b.restarted:
			if got == inserted {
				t.Fatalf("restarted with prior inserted=%t", inserted)
			}
		case <-time.After(time.Second):
			t.Fatal("SIM restart did not reach the backend")
		}
		<-s.commandResults
		delete(s.busyCommands, CommandReset)
	}
}

func firmwareCommand(t *testing.T) Command {
	t.Helper()
	for _, menu := range defaultMenus() {
		for _, command := range menu.Commands {
			if command.ID == "file.open_firmware" {
				return command
			}
		}
	}
	t.Fatal("file.open_firmware is not registered")
	return Command{}
}

// An application-only backend must not offer a firmware menu entry whose only
// possible outcome is a "not implemented" error.
func TestFirmwareCommandIsDisabledWithoutBackendSupport(t *testing.T) {
	command := firmwareCommand(t)
	for _, testCase := range []struct {
		name      string
		backend   Backend
		supported bool
	}{
		{"no capability", NullBackend{}, false},
		{"capability declined", firmwareCapableBackend{supported: false}, false},
		{"capability granted", firmwareCapableBackend{supported: true}, true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			shell := NewShell(testCase.backend, nil, "")
			t.Cleanup(func() { _ = shell.backend.Close() })
			capability := command.Availability(shell)
			if capability.Supported != testCase.supported {
				t.Fatalf("firmware command supported = %v, want %v (reason %q)",
					capability.Supported, testCase.supported, capability.Reason)
			}
			if !testCase.supported && capability.Reason == "" {
				t.Fatal("a disabled firmware command gave no reason")
			}
		})
	}
}
