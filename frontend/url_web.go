//go:build js && wasm

package frontend

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"syscall/js"
)

var errWebPopupBlocked = errors.New("the browser blocked the external link popup")

func openPlatformURL(rawURL string) error {
	return openWebURL(js.Global().Get("document"), rawURL)
}

// openWebURL opens rawURL in a new tab. The shell calls it from a
// requestAnimationFrame tick, or after an upload finishes, so the tap that
// asked for the link is often no longer being handled. WebKit, and so every
// iPhone and iPad browser, opens a window only while the tap's event handler
// is running, and other browsers only for a few seconds after it. When the
// browser blocks the window, a tap prompt with the link itself is shown in
// doc (see web_tap_prompt.go), and the user's next tap opens it natively.
func openWebURL(doc js.Value, rawURL string) (err error) {
	var opened js.Value
	defer func() {
		if recovered := recover(); recovered != nil {
			closeWebWindow(opened)
			err = fmt.Errorf("the browser rejected the external link: %v", recovered)
		}
	}()

	// Supplying "noopener" as a window feature makes some browsers return
	// null even when the tab opened, which is indistinguishable from a popup
	// block. Open a same-origin blank tab first, sever its opener immediately,
	// then navigate it so we retain reliable failure detection without exposing
	// the ARAM page to the guest-controlled destination.
	opened = js.Global().Call("open", "", "_blank")
	if opened.IsNull() || opened.IsUndefined() {
		if offerWebLinkTap(doc, rawURL) {
			return nil
		}
		return errWebPopupBlocked
	}
	opened.Set("opener", js.Null())
	opened.Get("location").Call("replace", rawURL)
	return nil
}

func closeWebWindow(opened js.Value) {
	if opened.IsNull() || opened.IsUndefined() {
		return
	}
	// A browser that rejected navigation may also reject close(). This is only
	// cleanup for the blank tab, so never let a second JavaScript exception mask
	// the useful error returned to the confirmation panel.
	defer func() { _ = recover() }()
	opened.Call("close")
}

// webLinkSession owns one tap prompt for a blocked link.
type webLinkSession struct {
	prompt    js.Value
	listeners webDOMListeners
	closed    bool
}

var activeWebLinkSession struct {
	sync.Mutex
	session *webLinkSession
}

// offerWebLinkTap shows a tap prompt whose button is a link to rawURL. It
// returns false, and shows nothing, when doc has no body or rawURL is not an
// absolute http or https URL: a tapped link runs in ARAM's origin, so no other
// scheme may reach it.
func offerWebLinkTap(doc js.Value, rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return false
	}
	if scheme := strings.ToLower(parsed.Scheme); scheme != "http" && scheme != "https" {
		return false
	}
	if !doc.Truthy() {
		return false
	}
	body := doc.Get("body")
	if !body.Truthy() {
		return false
	}

	link := doc.Call("createElement", "a")
	setWebStyle(link, webTapPromptActionStyle)
	link.Set("href", rawURL)
	link.Set("target", "_blank")
	link.Set("rel", "noopener noreferrer")
	link.Set("textContent", webPickerText("Open link"))

	session := &webLinkSession{}
	prompt := showWebTapPrompt(doc, body,
		webPickerText("The browser needs another tap to open the link."), parsed.Host, link)
	session.prompt = prompt.overlay
	session.listeners.listen(prompt.cancel, "click", session.close)
	// Keep the link in the document until its click has been handled, so
	// every browser follows it, then remove the prompt.
	session.listeners.listen(link, "click", session.closeSoon)

	activeWebLinkSession.Lock()
	previous := activeWebLinkSession.session
	activeWebLinkSession.session = session
	activeWebLinkSession.Unlock()
	if previous != nil {
		previous.close()
	}
	return true
}

// platformURLAwaitsTap reports whether a blocked link is still waiting on its
// tap prompt, so the shell does not claim the link has opened.
func platformURLAwaitsTap() bool {
	activeWebLinkSession.Lock()
	defer activeWebLinkSession.Unlock()
	return activeWebLinkSession.session != nil
}

func (s *webLinkSession) closeSoon() {
	var later js.Func
	later = js.FuncOf(func(js.Value, []js.Value) any {
		later.Release()
		s.close()
		return nil
	})
	js.Global().Call("setTimeout", later, 0)
}

// close removes the prompt and releases its callbacks. It is safe to call
// more than once and from one of the session's own listeners.
func (s *webLinkSession) close() {
	if s.closed {
		return
	}
	s.closed = true
	s.listeners.release()
	removeWebElement(s.prompt)

	activeWebLinkSession.Lock()
	if activeWebLinkSession.session == s {
		activeWebLinkSession.session = nil
	}
	activeWebLinkSession.Unlock()
}
