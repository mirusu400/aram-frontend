//go:build js && wasm

package frontend

import (
	"sync"
	"syscall/js"
)

// Opening the browser file dialog from Ebitengine.
//
// The shell asks for a file from a requestAnimationFrame tick, after the tap's
// event handler has returned (see web_tap_prompt.go). Chrome and Firefox
// still allow input.click(), because they gate the dialog on the page's
// transient activation, which lasts several seconds after the tap. WebKit
// gated input.click() on the event handler's own gesture token until late
// 2026 (WebKit commit 325539@main), so the shipping iOS browsers ignored the
// call without an error: tapping "Open game file" did nothing.
//
// input.showPicker() has gated on transient activation in WebKit since it was
// added in 2022, and throws NotAllowedError when no activation is left, so it
// is tried first. When the browser still refuses, or has no showPicker on
// iOS, ARAM shows a tap prompt whose button is the file input itself.

// webPickerOpen says how a file input was handed to the browser.
type webPickerOpen uint8

const (
	// webPickerOpened means the browser accepted the request, or the
	// legacy input.click() was used and gives no feedback.
	webPickerOpened webPickerOpen = iota
	// webPickerNeedsTap means the browser refused the script request, so
	// the dialog can open only from a tap on the input itself.
	webPickerNeedsTap
)

const (
	webFileInputHiddenStyle = "position:fixed;left:-10000px;top:0;width:1px;height:1px;" +
		"opacity:0;pointer-events:none"
	webFilePromptChooseStyle = "position:relative;overflow:hidden;" + webTapPromptActionStyle
	// The input covers the whole choose button, so a tap anywhere on the
	// button is a tap on the input, and the browser treats it as one.
	webFilePromptInputStyle = "position:absolute;inset:0;width:100%;height:100%;margin:0;" +
		"opacity:0;cursor:pointer;font-size:100px"
)

// webFileSession owns one transient <input type="file"> from the request to
// the user's choice, cancellation, or a newer request.
type webFileSession struct {
	input     js.Value
	prompt    js.Value
	firmware  bool
	listeners webDOMListeners
	closed    bool
}

var activeWebFileSession struct {
	sync.Mutex
	session *webFileSession
}

// currentWebAppleTouchHost reads the browser facts webAppleTouchHost needs.
// It returns false when navigator is missing or throws.
func currentWebAppleTouchHost() (appleTouch bool) {
	defer func() {
		if recover() != nil {
			appleTouch = false
		}
	}()
	navigator := js.Global().Get("navigator")
	if !navigator.Truthy() {
		return false
	}
	text := func(name string) string {
		if value := navigator.Get(name); value.Type() == js.TypeString {
			return value.String()
		}
		return ""
	}
	touchPoints := 0
	if value := navigator.Get("maxTouchPoints"); value.Type() == js.TypeNumber {
		touchPoints = value.Int()
	}
	return webAppleTouchHost(text("userAgent"), text("platform"), touchPoints)
}

// openWebFileRequest creates the file input in doc, asks the browser to open
// it, and falls back to the tap prompt when the browser refuses.
func openWebFileRequest(doc js.Value, accept string, appleTouch, firmware bool) error {
	if !doc.Truthy() {
		return ErrPickerUnavailable
	}
	body := doc.Get("body")
	if !body.Truthy() {
		return ErrPickerUnavailable
	}
	session := newWebFileSession(doc, body, accept, firmware)
	if openWebFileInput(session.input, appleTouch) == webPickerNeedsTap {
		session.showTapPrompt(doc, body)
	}
	return ErrPickerDeferred
}

func newWebFileSession(doc, body js.Value, accept string, firmware bool) *webFileSession {
	session := &webFileSession{firmware: firmware}
	input := doc.Call("createElement", "input")
	input.Set("type", "file")
	if accept != "" {
		input.Set("accept", accept)
	}
	setWebStyle(input, webFileInputHiddenStyle)
	// Keep the input in the document: some WebKit releases ignore a
	// detached file input, and the prompt reuses the same element.
	body.Call("appendChild", input)
	session.input = input
	session.listeners.listen(input, "change", session.choose)
	session.listeners.listen(input, "cancel", session.close)

	activeWebFileSession.Lock()
	previous := activeWebFileSession.session
	activeWebFileSession.session = session
	activeWebFileSession.Unlock()
	if previous != nil {
		previous.close()
	}
	return session
}

// openWebFileInput asks the browser to open input's dialog from script.
func openWebFileInput(input js.Value, appleTouch bool) webPickerOpen {
	if input.Get("showPicker").Type() == js.TypeFunction {
		exception, ok := callWebMethod(input, "showPicker")
		if ok {
			return webPickerOpened
		}
		if exception == "NotAllowedError" {
			return webPickerNeedsTap
		}
		// An older engine may reject showPicker in a cross-origin frame
		// (SecurityError) or for this input type; input.click() has
		// neither restriction.
	} else if appleTouch {
		// iOS before Safari 16 has no showPicker and opens the dialog
		// only from inside the tap's event handler, never from a frame.
		return webPickerNeedsTap
	}
	input.Call("click")
	return webPickerOpened
}

// callWebMethod calls target[method]() and reports the name of the exception
// it threw, if any.
func callWebMethod(target js.Value, method string) (exception string, ok bool) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		ok = false
		exception = "Error"
		if jsErr, isJS := recovered.(js.Error); isJS && jsErr.Value.Type() == js.TypeObject {
			if name := jsErr.Value.Get("name"); name.Type() == js.TypeString {
				exception = name.String()
			}
		}
	}()
	target.Call(method)
	return "", true
}

// showTapPrompt shows a tap prompt whose button is the file input itself.
func (s *webFileSession) showTapPrompt(doc, body js.Value) {
	choose := doc.Call("createElement", "div")
	setWebStyle(choose, webFilePromptChooseStyle)
	label := doc.Call("createElement", "span")
	label.Set("textContent", webPickerText("Choose file"))
	choose.Call("appendChild", label)
	setWebStyle(s.input, webFilePromptInputStyle)
	s.input.Call("setAttribute", "aria-label", webPickerText("Choose file"))
	choose.Call("appendChild", s.input) // moves the input out of its hidden spot

	prompt := showWebTapPrompt(doc, body,
		webPickerText("The browser needs another tap to open the file picker."), "", choose)
	s.listeners.listen(prompt.cancel, "click", s.close)
	s.prompt = prompt.overlay
}

// choose handles the input's change event: it reads the first chosen File and
// delivers its bytes, then removes the input and any prompt.
func (s *webFileSession) choose() {
	files := s.input.Get("files")
	if files.Truthy() && files.Get("length").Int() > 0 {
		file := files.Index(0)
		name := file.Get("name").String()
		firmware := s.firmware
		readBrowserFile(file, func(data []byte) {
			deliverWebInput(name, data, firmware)
		})
	}
	s.close()
}

// close removes the session's elements and releases its callbacks. It is safe
// to call more than once and from one of the session's own listeners.
func (s *webFileSession) close() {
	if s.closed {
		return
	}
	s.closed = true
	s.listeners.release()
	removeWebElement(s.input)
	removeWebElement(s.prompt)

	activeWebFileSession.Lock()
	if activeWebFileSession.session == s {
		activeWebFileSession.session = nil
	}
	activeWebFileSession.Unlock()
}
