//go:build js && wasm

package frontend

import (
	"strings"
	"syscall/js"
	"testing"
	"time"
)

// TestWebURLPopupBlockOffersTapPrompt reproduces the iPhone failure: WebKit
// blocks window.open() from the frame loop because the tap's event handler has
// already returned. The link must then be put under the user's next tap
// instead of failing.
func TestWebURLPopupBlockOffersTapPrompt(t *testing.T) {
	blockTestWindowOpen(t)
	target := "https://example.invalid/issues/new?title=a%20b#body"

	if platformURLAwaitsTap() {
		t.Fatal("a link awaits a tap before any was opened")
	}
	if err := openPlatformURL(target); err != nil {
		t.Fatalf("blocked popup with a tap prompt returned %v", err)
	}
	prompt := onlyWebTapPrompt(t)
	if !platformURLAwaitsTap() {
		t.Fatal("blocked link with a tap prompt does not report that it awaits a tap")
	}
	link := prompt.Call("querySelector", "a")
	if !link.Truthy() {
		t.Fatal("tap prompt has no link")
	}
	if got := link.Call("getAttribute", "href").String(); got != target {
		t.Fatalf("link href = %q, want %q", got, target)
	}
	if got := link.Get("target").String(); got != "_blank" {
		t.Fatalf("link target = %q", got)
	}
	if got := link.Get("rel").String(); !strings.Contains(got, "noopener") || !strings.Contains(got, "noreferrer") {
		t.Fatalf("link rel = %q, want noopener and noreferrer", got)
	}
	if text := prompt.Get("textContent").String(); !strings.Contains(text, "example.invalid") {
		t.Fatalf("tap prompt does not name the destination host: %q", text)
	}

	prompt.Call("querySelector", "button").Call("click")
	if got := webTapPromptCount(); got != 0 {
		t.Fatalf("Cancel left %d tap prompts", got)
	}
	if platformURLAwaitsTap() {
		t.Fatal("canceled link still awaits a tap")
	}
}

func TestWebURLTapPromptClosesAfterTheLinkIsFollowed(t *testing.T) {
	blockTestWindowOpen(t)
	if err := openPlatformURL("https://example.invalid/"); err != nil {
		t.Fatalf("open URL: %v", err)
	}
	link := onlyWebTapPrompt(t).Call("querySelector", "a")
	// Stand in for the browser following the link without opening a tab.
	noNavigation := js.Global().Get("Function").New("event", "event.preventDefault()")
	link.Call("addEventListener", "click", noNavigation)
	link.Call("click")
	if got := webTapPromptCount(); got != 1 {
		t.Fatalf("link click removed the prompt during its own click: %d prompts", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for webTapPromptCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("tap prompt stayed after the link was followed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if platformURLAwaitsTap() {
		t.Fatal("followed link still awaits a tap")
	}
}

func TestWebURLNewBlockedLinkReplacesAnEarlierPrompt(t *testing.T) {
	blockTestWindowOpen(t)
	for _, target := range []string{"https://first.invalid/", "https://second.invalid/"} {
		if err := openPlatformURL(target); err != nil {
			t.Fatalf("open %s: %v", target, err)
		}
	}
	link := onlyWebTapPrompt(t).Call("querySelector", "a")
	if got := link.Call("getAttribute", "href").String(); got != "https://second.invalid/" {
		t.Fatalf("remaining prompt links to %q", got)
	}
}

func TestWebURLPopupBlockWithoutDocumentReturnsError(t *testing.T) {
	blockTestWindowOpen(t)
	err := openWebURL(js.Undefined(), "https://example.invalid/")
	if err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("popup block error = %v", err)
	}
}

func TestWebURLPopupBlockNeverOffersANonHTTPLink(t *testing.T) {
	blockTestWindowOpen(t)
	for _, target := range []string{"javascript:alert(1)", "data:text/html,x", "https:no-host", "//example.invalid/"} {
		err := openPlatformURL(target)
		if err == nil || !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("%s: popup block error = %v", target, err)
		}
		if got := webTapPromptCount(); got != 0 {
			t.Fatalf("%s: offered %d tap prompts", target, got)
		}
	}
}

func TestWebURLOpenExceptionReturnsError(t *testing.T) {
	open := js.Global().Get("Function").New("throw new Error('open denied')")
	setTestWindowOpen(t, open)

	err := openPlatformURL("https://example.invalid/")
	if err == nil || !strings.Contains(err.Error(), "open denied") {
		t.Fatalf("window.open exception error = %v", err)
	}
}

func TestWebURLJavaScriptExceptionClosesBlankTabAndReturnsError(t *testing.T) {
	closed := false
	closeTab := js.FuncOf(func(js.Value, []js.Value) any {
		closed = true
		return nil
	})
	defer closeTab.Release()
	location := js.Global().Get("Object").New()
	location.Set("replace", js.Global().Get("Function").New("throw new Error('navigation denied')"))
	opened := js.Global().Get("Object").New()
	opened.Set("location", location)
	opened.Set("close", closeTab.Value)
	open := js.FuncOf(func(js.Value, []js.Value) any { return opened })
	defer open.Release()
	setTestWindowOpen(t, open.Value)

	err := openPlatformURL("https://example.invalid/")
	if err == nil || !strings.Contains(err.Error(), "navigation denied") {
		t.Fatalf("navigation exception error = %v", err)
	}
	if !closed {
		t.Fatal("navigation exception left the blank tab open")
	}
}

func TestWebURLCloseExceptionDoesNotMaskNavigationError(t *testing.T) {
	location := js.Global().Get("Object").New()
	location.Set("replace", js.Global().Get("Function").New("throw new Error('navigation denied')"))
	opened := js.Global().Get("Object").New()
	opened.Set("location", location)
	opened.Set("close", js.Global().Get("Function").New("throw new Error('close denied')"))
	open := js.FuncOf(func(js.Value, []js.Value) any { return opened })
	defer open.Release()
	setTestWindowOpen(t, open.Value)

	err := openPlatformURL("https://example.invalid/")
	if err == nil || !strings.Contains(err.Error(), "navigation denied") || strings.Contains(err.Error(), "close denied") {
		t.Fatalf("navigation error after close exception = %v", err)
	}
}

func TestWebURLSuccessSeversOpenerAndPreservesTarget(t *testing.T) {
	var navigated string
	replace := js.FuncOf(func(_ js.Value, args []js.Value) any {
		navigated = args[0].String()
		return nil
	})
	defer replace.Release()
	location := js.Global().Get("Object").New()
	location.Set("replace", replace.Value)
	opened := js.Global().Get("Object").New()
	opened.Set("location", location)
	opened.Set("close", js.Global().Get("Function").New("return undefined"))
	open := js.FuncOf(func(js.Value, []js.Value) any { return opened })
	defer open.Release()
	setTestWindowOpen(t, open.Value)

	target := "https://example.invalid/%2Fpath#fragment"
	if err := openPlatformURL(target); err != nil {
		t.Fatalf("open URL: %v", err)
	}
	if navigated != target {
		t.Fatalf("navigated target = %q", navigated)
	}
	if !opened.Get("opener").IsNull() {
		t.Fatalf("window opener was not severed: %v", opened.Get("opener"))
	}
}

// blockTestWindowOpen makes window.open() behave as a popup blocker does, and
// removes any tap prompt the test leaves behind.
func blockTestWindowOpen(t *testing.T) {
	t.Helper()
	open := js.FuncOf(func(js.Value, []js.Value) any { return js.Null() })
	setTestWindowOpen(t, open.Value)
	t.Cleanup(func() {
		activeWebLinkSession.Lock()
		session := activeWebLinkSession.session
		activeWebLinkSession.Unlock()
		if session != nil {
			session.close()
		}
		open.Release()
	})
}

func webTapPromptCount() int {
	return js.Global().Get("document").Call("querySelectorAll", "[role=dialog]").Length()
}

func onlyWebTapPrompt(t *testing.T) js.Value {
	t.Helper()
	prompts := js.Global().Get("document").Call("querySelectorAll", "[role=dialog]")
	if prompts.Length() != 1 {
		t.Fatalf("found %d tap prompts, want 1", prompts.Length())
	}
	return prompts.Index(0)
}

func setTestWindowOpen(t *testing.T, replacement js.Value) {
	t.Helper()
	global := js.Global()
	previous := global.Get("open")
	global.Set("open", replacement)
	t.Cleanup(func() {
		if previous.IsUndefined() {
			global.Delete("open")
			return
		}
		global.Set("open", previous)
	})
}
