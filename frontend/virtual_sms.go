package frontend

import (
	"errors"
	"strconv"
	"strings"
)

// SMSMessageBackend delivers a text message to the emulated handset inbox.
type SMSMessageBackend interface {
	AcceptsSMSMessage() bool
	ReceiveTextSMS(sender, body string) error
}

type SMSNotificationBackend interface {
	HostEventReceiver
	AcceptsSMSNotification() bool
}

func (s *Shell) canReceiveSMS() bool {
	if s.input == nil || s.loading {
		return false
	}
	if inbox, ok := s.backend.(SMSMessageBackend); ok && inbox.AcceptsSMSMessage() {
		return true
	}
	notify, ok := s.backend.(SMSNotificationBackend)
	return ok && notify.AcceptsSMSNotification()
}

const smsPanelKind = "virtual-sms"

func (s *Shell) openSMSPanel() {
	panel := &Panel{
		Kind: smsPanelKind, Title: "Receive Virtual SMS...",
		Actions:     []ToolAction{{ID: "deliver", Label: "Deliver", Enabled: true}},
		FieldValues: make(map[string]string),
		Session:     s.frameGeneration,
	}
	if inbox, ok := s.backend.(SMSMessageBackend); ok && inbox.AcceptsSMSMessage() {
		panel.Fields = []ToolField{{ID: "sender", Label: "Sender number"}, {ID: "body", Label: "Message text"}}
	} else {
		panel.Fields = []ToolField{{ID: "words", Label: "Notification values", Placeholder: "0 0 0 0"}}
		panel.Lines = []string{"Enter up to four numbers for the game's SMS callback. Hexadecimal values start with 0x."}
		panel.FieldValues["words"] = "0"
	}
	s.panel = panel
}

func (s *Shell) deliverPanelSMS(panel *Panel) {
	if s.panel != panel || panel.Kind != smsPanelKind || panel.Session != s.frameGeneration || s.loading {
		return
	}
	var err error
	if words, notification := panel.FieldValues["words"]; notification {
		var values [4]uint32
		values, err = smsNotificationWords(words)
		if err == nil {
			err = s.ReceiveHostEvent(HostEvent{Kind: HostEventSMSReceive, Words: values})
		}
	} else if inbox, ok := s.backend.(SMSMessageBackend); ok && inbox.AcceptsSMSMessage() {
		sender, body := strings.TrimSpace(panel.FieldValues["sender"]), panel.FieldValues["body"]
		if sender == "" || body == "" {
			err = errors.New("Enter a sender number and a message")
		} else {
			err = inbox.ReceiveTextSMS(sender, body)
		}
	} else {
		err = ErrHostEventUnsupported
	}
	if err != nil {
		panel.Lines = []string{s.tr(err.Error())}
		return
	}
	s.panel = nil
	s.setStatus(s.tr("Virtual SMS delivered"))
}

func smsNotificationWords(input string) ([4]uint32, error) {
	var words [4]uint32
	fields := strings.Fields(input)
	if len(fields) == 0 || len(fields) > len(words) {
		return words, errors.New("Enter one to four unsigned 32-bit numbers")
	}
	for i, field := range fields {
		base := 10
		if strings.HasPrefix(strings.ToLower(field), "0x") {
			base, field = 16, field[2:]
		}
		value, err := strconv.ParseUint(field, base, 32)
		if err != nil {
			return words, errors.New("Enter one to four unsigned 32-bit numbers")
		}
		words[i] = uint32(value)
	}
	return words, nil
}
