package frontend

import (
	"strings"
	"sync"
	"unicode"
)

// Ebitengine exposes no soft keyboard on Android or iOS: exp/textinput has no
// backend there, and a mobile window never raises the system keyboard on its
// own. A text field would therefore stay empty forever, which made the issue
// report form unusable on a handset. A tap on a field instead asks the native
// host to present its own single line editor, so the platform IME - Hangul
// composition, clipboard, autocorrect - does the typing and hands the finished
// text back.
//
// Only one editor is presented at a time, so a single pending request is
// tracked rather than a queue. A host that never answers, for example an
// Activity destroyed while its dialog is open, is released by detaching the
// host.
type NativeTextInputHost interface {
	// RequestTextInput presents the platform text editor for one field. The
	// host must answer exactly once with SubmitNativeTextInput or
	// CancelNativeTextInput, quoting the same request ID.
	RequestTextInput(requestID int64, label, hint, text string)
}

type nativeTextInputAnswer struct {
	text      string
	submitted bool
}

// NativeSearchInputHost places a live editor over the home search field.
// Bounds are fractions of the game surface, independent of its render scale.
type NativeSearchInputHost interface {
	RequestSearchInput(id int64, hint, value string, left, top, width, height float64)
	DismissSearchInput(id int64)
}

func SetNativeSearchInputHost(host NativeSearchInputHost) {
	nativeTextInput.Lock()
	defer nativeTextInput.Unlock()
	nativeTextInput.searchHost = host
}

var nativeTextInput struct {
	sync.Mutex
	host       NativeTextInputHost
	searchHost NativeSearchInputHost
	lastID     int64
	pendingID  int64
	answerID   int64
	answer     nativeTextInputAnswer
}

// SetNativeTextInputHost attaches or detaches the platform text editor.
// Detaching cancels a request the host can no longer answer.
func SetNativeTextInputHost(host NativeTextInputHost) {
	nativeTextInput.Lock()
	defer nativeTextInput.Unlock()
	nativeTextInput.host = host
	if host != nil || nativeTextInput.pendingID == 0 {
		return
	}
	nativeTextInput.answerID = nativeTextInput.pendingID
	nativeTextInput.answer = nativeTextInputAnswer{}
	nativeTextInput.pendingID = 0
}

// requestNativeTextInput asks the host to edit value and reports the request
// ID to poll for. It reports 0 when no host is attached, which is every
// desktop build, and the caller then edits the field in place as before.
func requestNativeTextInput(label, hint, value string) int64 {
	nativeTextInput.Lock()
	host := nativeTextInput.host
	if host == nil {
		nativeTextInput.Unlock()
		return 0
	}
	requestID := beginNativeTextInputLocked()
	nativeTextInput.Unlock()

	// The host presents platform UI and may block on its own main thread, so
	// it is called without holding the bridge lock.
	host.RequestTextInput(requestID, label, hint, value)
	return requestID
}

func beginNativeTextInputLocked() int64 {
	nativeTextInput.lastID++
	nativeTextInput.pendingID = nativeTextInput.lastID
	nativeTextInput.answerID = 0
	return nativeTextInput.lastID
}

// UpdateNativeSearchInput coalesces IME updates until the next game frame.
func UpdateNativeSearchInput(id int64, value string) {
	nativeTextInput.Lock()
	defer nativeTextInput.Unlock()
	if id != 0 && nativeTextInput.pendingID == id {
		nativeTextInput.answerID = id
		nativeTextInput.answer = nativeTextInputAnswer{text: singleLineText(value), submitted: true}
	}
}

// SubmitNativeTextInput reports the text the platform editor accepted.
func SubmitNativeTextInput(requestID int64, text string) {
	answerNativeTextInput(requestID, nativeTextInputAnswer{
		text:      singleLineText(text),
		submitted: true,
	})
}

// CancelNativeTextInput reports that the platform editor was dismissed
// without a change.
func CancelNativeTextInput(requestID int64) {
	answerNativeTextInput(requestID, nativeTextInputAnswer{})
}

func answerNativeTextInput(requestID int64, answer nativeTextInputAnswer) {
	nativeTextInput.Lock()
	defer nativeTextInput.Unlock()
	if requestID == 0 || requestID != nativeTextInput.pendingID {
		// A stale or duplicate answer, for example the dismissal that follows
		// the confirmation of the same dialog.
		return
	}
	nativeTextInput.pendingID = 0
	nativeTextInput.answerID = requestID
	nativeTextInput.answer = answer
}

// singleLineText folds what a platform editor may return but a single line
// field cannot render. A line break becomes a space so a pasted log keeps its
// word boundaries; every other control rune is dropped.
func singleLineText(value string) string {
	if strings.IndexFunc(value, isFoldedControlRune) < 0 {
		return value
	}
	var builder strings.Builder
	builder.Grow(len(value))
	for _, symbol := range value {
		switch {
		case symbol == '\n' || symbol == '\r' || symbol == '\t':
			builder.WriteRune(' ')
		case isFoldedControlRune(symbol):
		default:
			builder.WriteRune(symbol)
		}
	}
	return builder.String()
}

func isFoldedControlRune(symbol rune) bool {
	return symbol != ' ' && unicode.IsControl(symbol)
}

/** Widget side **/

// startNativeEdit hands the field to the platform editor and reports whether
// it took over. A field already waiting for an answer keeps waiting.
func (t *imeTextInput) startNativeEdit() bool {
	if t.nativeRequest != 0 {
		return true
	}
	if t.searchViewport != nil {
		width, height := t.searchViewport()
		rect := t.widget.Rect
		nativeTextInput.Lock()
		host := nativeTextInput.searchHost
		if host != nil && width > 0 && height > 0 && !rect.Empty() {
			id := beginNativeTextInputLocked()
			nativeTextInput.Unlock()
			t.nativeRequest = id
			host.RequestSearchInput(id, t.placeholder, t.field.Text(),
				float64(rect.Min.X)/float64(width), float64(rect.Min.Y)/float64(height),
				float64(rect.Dx())/float64(width), float64(rect.Dy())/float64(height))
			return true
		}
		nativeTextInput.Unlock()
	}
	requestID := requestNativeTextInput(t.label, t.placeholder, t.field.Text())
	if requestID == 0 {
		return false
	}
	t.nativeRequest = requestID
	t.blink = 0
	return true
}

// adoptNativeEdit takes over the request of the field this one replaces. A
// soft keyboard resizes the window, which re-lays out and rebuilds the whole
// form, so the field that asked for the editor is usually gone by the time the
// answer arrives.
func (t *imeTextInput) adoptNativeEdit(previous *imeTextInput) {
	if previous == nil || previous.nativeRequest == 0 {
		return
	}
	t.nativeRequest = previous.nativeRequest
	previous.nativeRequest = 0
}

func (t *imeTextInput) applyNativeEdit() {
	nativeTextInput.Lock()
	id := t.nativeRequest
	answer := nativeTextInput.answer
	updated := id != 0 && nativeTextInput.answerID == id
	if updated {
		nativeTextInput.answerID = 0
		nativeTextInput.answer = nativeTextInputAnswer{}
	}
	if nativeTextInput.pendingID != id {
		t.nativeRequest = 0
	}
	nativeTextInput.Unlock()
	if updated && answer.submitted {
		t.setTextValue(answer.text)
	}
}

func (t *imeTextInput) dismissNativeSearch() {
	if t == nil || t.nativeRequest == 0 || t.searchViewport == nil {
		return
	}
	nativeTextInput.Lock()
	host := nativeTextInput.searchHost
	nativeTextInput.Unlock()
	if host != nil {
		host.DismissSearchInput(t.nativeRequest)
		CancelNativeTextInput(t.nativeRequest)
		t.nativeRequest = 0
	}
}
