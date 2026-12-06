//go:build js && wasm

package frontend

import "syscall/js"

// A tap prompt for actions the browser allows only from a user gesture.
//
// Ebitengine records a tap in its DOM event handler, and the shell acts on it
// later, in a requestAnimationFrame tick. Some browser actions are refused from
// there. WebKit, which every iPhone and iPad browser uses, opens a file dialog
// or a new window only while the tap's own event handler is running. When the
// browser refuses, ARAM shows this small HTML prompt. Its action is a real
// element (a file input, a link), so the user's next tap lands on that element
// and the browser performs the action natively, without any script call.

const (
	webTapPromptOverlayStyle = "position:fixed;inset:0;z-index:2147483647;display:flex;" +
		"align-items:center;justify-content:center;padding:24px;box-sizing:border-box;" +
		"background:rgba(0,0,0,.55);font:16px/1.45 system-ui,-apple-system,sans-serif"
	webTapPromptCardStyle = "max-width:340px;padding:20px;border-radius:14px;" +
		"background:Canvas;color:CanvasText;text-align:center;word-break:keep-all;" +
		"box-shadow:0 8px 32px rgba(0,0,0,.35)"
	webTapPromptMessageStyle = "margin:0 0 16px"
	webTapPromptDetailStyle  = "margin:-8px 0 16px;font-size:14px;opacity:.75;" +
		"overflow-wrap:anywhere"
	// webTapPromptActionStyle is the look of the prompt's main control.
	webTapPromptActionStyle = "display:block;margin:0 0 10px;padding:12px 18px;" +
		"border-radius:10px;background:#4c5bd4;color:#fff;font-weight:600;" +
		"text-decoration:none"
	webTapPromptCancelStyle = "width:100%;padding:10px 18px;border-radius:10px;" +
		"border:1px solid rgba(127,127,127,.5);background:transparent;color:inherit;font:inherit"
)

// webTapPrompt is a modal shown over the ARAM canvas.
type webTapPrompt struct {
	overlay js.Value
	cancel  js.Value
}

// showWebTapPrompt adds a modal to body with message, an optional detail
// line, the caller's action element and a Cancel button. The caller listens
// on action and cancel and removes overlay when done.
func showWebTapPrompt(doc, body js.Value, message, detail string, action js.Value) webTapPrompt {
	create := func(tag, style string) js.Value {
		element := doc.Call("createElement", tag)
		setWebStyle(element, style)
		return element
	}
	overlay := create("div", webTapPromptOverlayStyle)
	overlay.Call("setAttribute", "role", "dialog")
	overlay.Call("setAttribute", "aria-modal", "true")
	card := create("div", webTapPromptCardStyle)

	text := create("p", webTapPromptMessageStyle)
	text.Set("textContent", message)
	card.Call("appendChild", text)
	if detail != "" {
		line := create("p", webTapPromptDetailStyle)
		line.Set("textContent", detail)
		card.Call("appendChild", line)
	}
	card.Call("appendChild", action)

	cancel := create("button", webTapPromptCancelStyle)
	cancel.Set("type", "button")
	cancel.Set("textContent", webPickerText("Cancel"))
	card.Call("appendChild", cancel)

	overlay.Call("appendChild", card)
	body.Call("appendChild", overlay)
	return webTapPrompt{overlay: overlay, cancel: cancel}
}

type webDOMListener struct {
	target js.Value
	event  string
	fn     js.Func
}

// webDOMListeners tracks DOM listeners so they can all be removed and
// released together.
type webDOMListeners []webDOMListener

func (l *webDOMListeners) listen(target js.Value, event string, handle func()) {
	fn := js.FuncOf(func(js.Value, []js.Value) any {
		handle()
		return nil
	})
	target.Call("addEventListener", event, fn)
	*l = append(*l, webDOMListener{target: target, event: event, fn: fn})
}

// release removes every listener. It is safe to call from one of them.
func (l *webDOMListeners) release() {
	for _, listener := range *l {
		listener.target.Call("removeEventListener", listener.event, listener.fn)
		listener.fn.Release()
	}
	*l = nil
}

func setWebStyle(element js.Value, css string) {
	element.Get("style").Set("cssText", css)
}

func removeWebElement(element js.Value) {
	if !element.Truthy() {
		return
	}
	if parent := element.Get("parentNode"); parent.Truthy() {
		parent.Call("removeChild", element)
	}
}

// webPickerText translates browser prompt and picker text with the shell's language. Run
// registers the translator; without one the English catalog is used.
func webPickerText(message string) string {
	webBridge.RLock()
	tr := webBridge.translate
	webBridge.RUnlock()
	if tr != nil {
		return tr(message)
	}
	return translate(LanguageEnglish, message)
}

func setWebPickerTranslator(tr func(string) string) {
	webBridge.Lock()
	webBridge.translate = tr
	webBridge.Unlock()
}
