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

// VirtualSMSRelayBackend exchanges messages with the configured virtual handset
// network. Availability is a local configuration check. Send acknowledges the
// specified head of the external-request queue after the server accepts it.
type VirtualSMSRelayBackend interface {
	VirtualSMSRelayAvailable() bool
	SendVirtualSMS(sequence uint64) error
	ReceiveVirtualSMS() (bool, error)
}

// VirtualHandsetNumberBackend reports the virtual handset's assigned number
// from local configuration. An empty string means no number is available.
type VirtualHandsetNumberBackend interface {
	VirtualHandsetNumber() string
}

func (s *Shell) virtualHandsetNumber() string {
	if handset, ok := s.backend.(VirtualHandsetNumberBackend); ok {
		return handset.VirtualHandsetNumber()
	}
	return ""
}

type smsRelayResult struct {
	generation uint64
	sequence   uint64 // An outgoing request's token. Zero identifies a receive.
	delivered  bool
	err        error
}

func (s *Shell) hasSMSRelay() bool {
	relay, ok := s.backend.(VirtualSMSRelayBackend)
	return ok && relay.VirtualSMSRelayAvailable()
}

func (s *Shell) canReceiveNetworkSMS() bool {
	inbox, ok := s.backend.(SMSMessageBackend)
	return s.input != nil && !s.loading && s.smsRelayResults == nil && ok && inbox.AcceptsSMSMessage()
}

func (s *Shell) receiveNetworkSMS() {
	if s.hasSMSRelay() && s.canReceiveNetworkSMS() {
		s.startSMSRelay(0)
	}
}

func (s *Shell) startSMSRelay(sequence uint64) {
	relay := s.backend.(VirtualSMSRelayBackend)
	results := make(chan smsRelayResult, 1)
	s.smsRelayResults = results
	result := smsRelayResult{generation: s.frameGeneration, sequence: sequence}
	if sequence == 0 {
		s.setStatus(s.tr("Checking virtual SMS inbox..."))
	} else {
		s.setStatus(s.tr("Sending virtual SMS..."))
	}
	go func() {
		if sequence == 0 {
			result.delivered, result.err = relay.ReceiveVirtualSMS()
		} else {
			result.err = relay.SendVirtualSMS(sequence)
		}
		results <- result
	}()
}

func (s *Shell) finishSMSRelay(result smsRelayResult) {
	s.smsRelayResults = nil
	if s.frameGeneration != result.generation {
		return
	}
	if result.sequence != 0 {
		pending := s.pendingExternalRequest
		if pending == nil || pending.request.Sequence != result.sequence || pending.generation != result.generation {
			return
		}
		pending.sendingSMS = false
		if result.err != nil {
			pending.failure = result.err.Error()
			if s.panel != nil && s.panel.Kind == externalRequestPanelKind {
				s.panel = externalRequestPanel(s, pending.request, pending.failure)
			}
			s.setStatus(s.trf("Could not send virtual SMS: %s", pending.failure))
			return
		}
		s.resetExternalRequestPrompt()
		s.setStatus(s.tr("Virtual SMS sent"))
		return
	}
	switch {
	case result.err != nil:
		s.setStatus(s.trf("Could not receive virtual SMS: %s", result.err.Error()))
	case result.delivered:
		s.setStatus(s.tr("Virtual SMS delivered"))
	default:
		s.setStatus(s.tr("No virtual SMS waiting"))
	}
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
