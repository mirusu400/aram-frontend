package frontend

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

type relayTestBackend struct {
	externalRequestTestBackend
	configured, inbox bool
	send              func(uint64) error
	receive           func() (bool, error)
}

type numberedHandsetBackend struct {
	NullBackend
	number string
}

func (b *numberedHandsetBackend) VirtualHandsetNumber() string { return b.number }

func TestVirtualNumberBeforeOpeningTitle(t *testing.T) {
	b := &numberedHandsetBackend{}
	s := &Shell{backend: b, menus: defaultMenus()}
	cmd, ok := s.findCommand("tools.handset_number")
	if !ok || cmd.IsEnabled(s) {
		t.Fatal("Tools should offer a number only when assigned")
	}
	b.number = "09900123456"
	if !cmd.IsEnabled(s) {
		t.Fatal("assigned handset number requires no loaded title")
	}
	s.dispatchCommand(cmd.ID)
	if s.panel == nil || !slices.Equal(s.panelLines(), []string{b.number}) || len(s.panel.Fields) != 0 {
		t.Fatal("assigned digits missing from read-only number panel")
	}
	for lang, want := range map[Language]string{LanguageEnglish: "My Virtual Number", LanguageKorean: "내 가상 단말 번호"} {
		s.settings.Language = string(lang)
		if cmd.DisplayLabel(s) != want || s.tr(s.panel.Title) != want {
			t.Fatalf("wrong %s label for handset number", lang)
		}
	}
}

func (b *relayTestBackend) VirtualSMSRelayAvailable() bool         { return b.configured }
func (b *relayTestBackend) SendVirtualSMS(seq uint64) error        { return b.send(seq) }
func (b *relayTestBackend) ReceiveVirtualSMS() (bool, error)       { return b.receive() }
func (b *relayTestBackend) AcceptsSMSMessage() bool                { return b.inbox }
func (*relayTestBackend) ReceiveTextSMS(sender, body string) error { return nil }

func waitForSMSRelay(t *testing.T, s *Shell) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for s.smsRelayResults != nil && time.Now().Before(deadline) {
		s.consumeResults()
		time.Sleep(time.Millisecond)
	}
	if s.smsRelayResults != nil {
		t.Fatal("virtual SMS relay worker still busy")
	}
}

func TestExplicitVirtualSMSSendRetryAndAcknowledgement(t *testing.T) {
	b := &relayTestBackend{configured: true}
	b.requests = []ExternalRequest{{Sequence: 17, Kind: ExternalRequestSMS, Target: "0100123", Data: []byte("sms")}, {Sequence: 18, Kind: ExternalRequestPhone, Target: "02"}}
	attempts := 0
	b.send = func(seq uint64) error {
		if seq != 17 {
			return errors.New("unexpected token")
		}
		attempts++
		if attempts == 1 {
			return errors.New("server unreachable")
		}
		b.ClearExternalRequests(seq) // A successful backend send acknowledges exactly once.
		return nil
	}
	s := externalRequestTestShell(b)
	s.syncExternalRequests()
	if attempts != 0 || len(s.panel.Actions) != 1 || s.panel.Actions[0].ID != "send-sms" {
		t.Fatal("pending SMS should offer manual sending")
	}
	s.executeExternalRequestAction("send-sms")
	s.executeExternalRequestAction("send-sms")
	s.executeExternalRequestAction("ignore")
	waitForSMSRelay(t, s)
	if attempts != 1 || len(b.cleared) != 0 || s.panel.Busy || !strings.Contains(strings.Join(s.panel.Lines, " "), "server unreachable") {
		t.Fatal("failed send lost its pending request or retry")
	}
	b.configured = false
	s.syncExternalRequests()
	if len(s.panel.Actions) != 0 {
		t.Fatal("send action remained visible after removing configuration")
	}
	b.configured = true
	s.syncExternalRequests()
	s.executeExternalRequestAction("send-sms")
	waitForSMSRelay(t, s)
	if attempts != 2 || !slices.Equal(b.cleared, []uint64{17}) || s.panel != nil || s.status != "Virtual SMS sent" {
		t.Fatalf("sent action attempts=%d cleared=%v status=%q", attempts, b.cleared, s.status)
	}
	s.syncExternalRequests()
	if s.pendingExternalRequest.request.Sequence != 18 {
		t.Fatal("next external request was lost")
	}
}

func TestExplicitVirtualSMSNetworkReceive(t *testing.T) {
	b := &relayTestBackend{}
	s := externalRequestTestShell(b)
	s.menus = defaultMenus()
	const id = "tools.receive_network_sms"
	command, _ := s.findCommand(id)
	tools := s.menus[3]
	visible := func() bool {
		return slices.ContainsFunc(tools.visibleCommands(s), func(c Command) bool { return c.ID == id })
	}
	if visible() {
		t.Fatal("unconfigured receive command visible")
	}
	b.configured = true
	if !visible() || command.IsEnabled(s) {
		t.Fatal("receive must require a guest inbox")
	}
	b.inbox = true
	attempts := 0
	b.receive = func() (bool, error) {
		attempts++
		switch attempts {
		case 1:
			return false, errors.New("offline")
		case 2:
			return false, nil
		default:
			return true, nil
		}
	}
	if !command.IsEnabled(s) || attempts != 0 {
		t.Fatal("checking availability must not fetch SMS")
	}
	for i, want := range []string{"Could not receive virtual SMS: offline", "No virtual SMS waiting", "Virtual SMS delivered"} {
		s.dispatchCommand(id)
		if command.IsEnabled(s) {
			t.Fatal("receive still enabled during exchange")
		}
		waitForSMSRelay(t, s)
		if s.status != want || attempts != i+1 {
			t.Fatalf("status=%q attempts=%d", s.status, attempts)
		}
	}
}

func TestOpenToolsMenuTracksVirtualSMSAvailability(t *testing.T) {
	isolateSettledSettings(t)
	b := &relayTestBackend{inbox: true}
	s := NewShell(b, nil, "")
	s.input = &InputInfo{DisplayName: "SMS title"}
	s.settings.Language = string(LanguageKorean)
	view := s.interfaceUI
	view.openMenu(3)
	t.Cleanup(view.closeMenu)
	const id = "tools.receive_network_sms"
	if view.commandButtons[id] != nil {
		t.Fatal("unconfigured relay is visible")
	}
	b.configured = true
	view.sync(s)
	if button := view.commandButtons[id]; button == nil || button.GetWidget().Disabled {
		t.Fatal("open Tools menu did not enable the configured relay")
	}
	cmd, _ := s.findCommand(id)
	if cmd.DisplayLabel(s) != "가상 네트워크에서 문자 받기" {
		t.Fatal("receive action missing its Korean label")
	}
	b.configured = false
	view.sync(s)
	if view.commandButtons[id] != nil || view.commandButtons["tools.receive_sms"] == nil {
		t.Fatal("Tools failed to retain the local injection control")
	}
}
