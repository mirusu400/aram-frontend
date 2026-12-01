package frontend

import "testing"

type inboxTestBackend struct {
	NullBackend
	sender string
	body   string
}

func (*inboxTestBackend) AcceptsSMSMessage() bool { return true }
func (b *inboxTestBackend) ReceiveTextSMS(sender, body string) error {
	b.sender, b.body = sender, body
	return nil
}

func TestVirtualSMSInboxForm(t *testing.T) {
	b := &inboxTestBackend{}
	s := &Shell{backend: b, input: &InputInfo{}, menus: defaultMenus()}
	s.dispatchCommand("tools.receive_sms")
	panel := s.panel
	if panel == nil || len(panel.Fields) != 2 {
		t.Fatal("missing inbox fields")
	}
	panel.FieldValues["sender"] = " 01012345678 "
	panel.FieldValues["body"] = "안녕하세요"
	s.loading = true
	s.deliverPanelSMS(panel)
	if b.body != "" {
		t.Fatal("delivered while a title was being replaced")
	}
	s.loading = false
	s.deliverPanelSMS(panel)
	if s.panel != nil || b.sender != "01012345678" || b.body != "안녕하세요" {
		t.Fatalf("message = %q %q", b.sender, b.body)
	}
}

type notificationTestBackend struct{ recordingHostEventBackend }

func (*notificationTestBackend) AcceptsSMSNotification() bool { return true }

func TestVirtualSMSNotificationForm(t *testing.T) {
	b := &notificationTestBackend{}
	s := &Shell{backend: b, input: &InputInfo{}, menus: defaultMenus()}
	s.dispatchCommand("tools.receive_sms")
	if s.panel == nil || s.panel.Kind != smsPanelKind {
		t.Fatal("missing notification form")
	}
	for _, bad := range []string{"", "-1", "0x100000000", "1 2 3 4 5"} {
		s.panel.FieldValues["words"] = bad
		s.deliverPanelSMS(s.panel)
		if s.panel == nil || len(b.events) != 0 {
			t.Fatalf("accepted %q", bad)
		}
	}
	panel := s.panel
	panel.FieldValues["words"] = "010 0xff 2 4294967295"
	s.frameGeneration++
	s.deliverPanelSMS(panel)
	if len(b.events) != 0 {
		t.Fatal("sent stale notification after a title change")
	}
	s.openSMSPanel()
	s.panel.FieldValues["words"] = panel.FieldValues["words"]
	s.deliverPanelSMS(s.panel)
	if s.panel != nil || len(b.events) != 1 || b.events[0].Kind != HostEventSMSReceive ||
		b.events[0].Words != ([4]uint32{10, 255, 2, 0xffffffff}) {
		t.Fatalf("delivered %+v", b.events)
	}
}
