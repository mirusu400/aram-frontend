//go:build js && wasm

package frontend

import (
	"errors"
	"syscall/js"
	"testing"
	"time"
)

// newFakeWebDocument builds the small DOM surface the web picker uses. Each
// input records click() and showPicker() calls; showPicker is present only
// when showPicker is non-empty, and throws a DOMException-like error with that
// name unless it is "ok".
func newFakeWebDocument(t *testing.T, showPicker string) js.Value {
	t.Helper()
	factory := js.Global().Get("Function").New("showPicker", `
		function element(tag) {
			const e = { tagName: tag.toUpperCase(), children: [], parentNode: null,
				style: { cssText: "" }, attributes: {}, listeners: {},
				clicks: 0, showPickerCalls: 0, files: { length: 0 } };
			e.setAttribute = (name, value) => { e.attributes[name] = String(value); };
			e.appendChild = child => {
				if (child.parentNode) child.parentNode.removeChild(child);
				child.parentNode = e;
				e.children.push(child);
				return child;
			};
			e.removeChild = child => {
				const index = e.children.indexOf(child);
				if (index >= 0) e.children.splice(index, 1);
				child.parentNode = null;
				return child;
			};
			e.addEventListener = (type, fn) => { (e.listeners[type] = e.listeners[type] || []).push(fn); };
			e.removeEventListener = (type, fn) => {
				const list = e.listeners[type] || [];
				const index = list.indexOf(fn);
				if (index >= 0) list.splice(index, 1);
			};
			e.listenerCount = () => Object.values(e.listeners).reduce((n, list) => n + list.length, 0);
			e.dispatch = type => { for (const fn of (e.listeners[type] || []).slice()) fn({ type }); };
			e.click = () => { e.clicks++; };
			return e;
		}
		const doc = { body: element("body"), inputs: [] };
		doc.createElement = tag => {
			const e = element(tag);
			if (tag === "input") {
				doc.inputs.push(e);
				if (showPicker) {
					e.showPicker = () => {
						e.showPickerCalls++;
						if (showPicker !== "ok") {
							const error = new Error("refused");
							error.name = showPicker;
							throw error;
						}
					};
				}
			}
			return e;
		};
		return doc;
	`)
	return factory.Invoke(showPicker)
}

func onlyFakeInput(t *testing.T, doc js.Value) js.Value {
	t.Helper()
	inputs := doc.Get("inputs")
	if inputs.Length() != 1 {
		t.Fatalf("created %d file inputs, want 1", inputs.Length())
	}
	return inputs.Index(0)
}

func TestWebFileRequestUsesShowPickerFromFrameLoop(t *testing.T) {
	doc := newFakeWebDocument(t, "ok")
	err := openWebFileRequest(doc, ".dat,.jar,.zip", false, false)
	t.Cleanup(func() { closeActiveWebFileSession() })
	if !errors.Is(err, ErrPickerDeferred) {
		t.Fatalf("request error = %v, want ErrPickerDeferred", err)
	}
	input := onlyFakeInput(t, doc)
	if got := input.Get("showPickerCalls").Int(); got != 1 {
		t.Fatalf("showPicker calls = %d, want 1", got)
	}
	if got := input.Get("clicks").Int(); got != 0 {
		t.Fatalf("click calls = %d, want 0 once showPicker succeeded", got)
	}
	if got := input.Get("accept").String(); got != ".dat,.jar,.zip" {
		t.Fatalf("accept = %q", got)
	}
	if !input.Get("parentNode").Equal(doc.Get("body")) {
		t.Fatal("file input is not attached to the document")
	}
	if got := doc.Get("body").Get("children").Length(); got != 1 {
		t.Fatalf("body children = %d, want only the hidden input", got)
	}
}

// TestWebFileRequestFallsBackToTapPromptWhenActivationIsGone reproduces the
// iPhone failure: the browser refuses a script-opened dialog because the tap's
// event handler has already returned. The request must then put the file input
// itself under the user's next tap instead of failing silently.
func TestWebFileRequestFallsBackToTapPromptWhenActivationIsGone(t *testing.T) {
	doc := newFakeWebDocument(t, "NotAllowedError")
	err := openWebFileRequest(doc, "", true, false)
	t.Cleanup(func() { closeActiveWebFileSession() })
	if !errors.Is(err, ErrPickerDeferred) {
		t.Fatalf("request error = %v, want ErrPickerDeferred", err)
	}
	input := onlyFakeInput(t, doc)
	if got := input.Get("clicks").Int(); got != 0 {
		t.Fatalf("click calls = %d, want 0: WebKit ignores it outside the tap handler", got)
	}
	body := doc.Get("body")
	if got := body.Get("children").Length(); got != 1 {
		t.Fatalf("body children = %d, want the prompt only", got)
	}
	prompt := body.Get("children").Index(0)
	if got := prompt.Get("attributes").Get("role").String(); got != "dialog" {
		t.Fatalf("prompt role = %q", got)
	}
	if !fakeContains(prompt, input) {
		t.Fatal("prompt does not contain the file input as its tap target")
	}
	if got := input.Get("accept"); got.Type() != js.TypeUndefined {
		t.Fatalf("iOS accept = %v, want none", got)
	}

	cancel := fakeFind(prompt, "BUTTON")
	if cancel.IsUndefined() {
		t.Fatal("prompt has no cancel button")
	}
	cancel.Call("dispatch", "click")
	if got := body.Get("children").Length(); got != 0 {
		t.Fatalf("body children after cancel = %d, want 0", got)
	}
	if got := input.Call("listenerCount").Int(); got != 0 {
		t.Fatalf("input listeners after cancel = %d, want 0", got)
	}
}

func TestWebFileRequestUsesClickWhenShowPickerIsMissingOrRestricted(t *testing.T) {
	for _, showPicker := range []string{"", "SecurityError"} {
		doc := newFakeWebDocument(t, showPicker)
		if err := openWebFileRequest(doc, ".zip", false, false); !errors.Is(err, ErrPickerDeferred) {
			t.Fatalf("showPicker %q: request error = %v", showPicker, err)
		}
		input := onlyFakeInput(t, doc)
		if got := input.Get("clicks").Int(); got != 1 {
			t.Fatalf("showPicker %q: click calls = %d, want 1", showPicker, got)
		}
		if got := doc.Get("body").Get("children").Length(); got != 1 {
			t.Fatalf("showPicker %q: body children = %d, want the hidden input only", showPicker, got)
		}
		closeActiveWebFileSession()
	}
}

func TestWebFileRequestPromptsOnOldIOSWithoutShowPicker(t *testing.T) {
	doc := newFakeWebDocument(t, "")
	_ = openWebFileRequest(doc, "", true, false)
	t.Cleanup(func() { closeActiveWebFileSession() })
	input := onlyFakeInput(t, doc)
	if got := input.Get("clicks").Int(); got != 0 {
		t.Fatalf("click calls = %d, want the tap prompt instead", got)
	}
	if !fakeContains(doc.Get("body").Get("children").Index(0), input) {
		t.Fatal("old iOS did not get the tap prompt")
	}
}

func TestWebFileRequestDeliversChosenBytesAndCleansUp(t *testing.T) {
	delivered := make(chan string, 1)
	setWebInputSink(func(name string, data []byte, firmware bool) {
		if firmware {
			name = "firmware:" + name
		}
		delivered <- name + "=" + string(data)
	})
	t.Cleanup(func() { setWebInputSink(nil) })

	doc := newFakeWebDocument(t, "NotAllowedError")
	_ = openWebFileRequest(doc, "", true, false)
	input := onlyFakeInput(t, doc)
	file := js.Global().Get("Function").New(`
		const bytes = new TextEncoder().encode("game bytes");
		return { name: "game.dat", arrayBuffer: () => Promise.resolve(bytes.buffer) };
	`).Invoke()
	files := js.Global().Get("Array").New(file)
	input.Set("files", files)
	input.Call("dispatch", "change")

	select {
	case got := <-delivered:
		if got != "game.dat=game bytes" {
			t.Fatalf("delivered %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("chosen file bytes were not delivered")
	}
	if got := doc.Get("body").Get("children").Length(); got != 0 {
		t.Fatalf("body children after choice = %d, want 0", got)
	}
	if got := input.Call("listenerCount").Int(); got != 0 {
		t.Fatalf("input listeners after choice = %d, want 0", got)
	}
}

func TestWebFileRequestReplacesAnEarlierUnfinishedRequest(t *testing.T) {
	first := newFakeWebDocument(t, "NotAllowedError")
	_ = openWebFileRequest(first, "", true, false)
	second := newFakeWebDocument(t, "ok")
	_ = openWebFileRequest(second, "", false, false)
	t.Cleanup(func() { closeActiveWebFileSession() })
	if got := first.Get("body").Get("children").Length(); got != 0 {
		t.Fatalf("earlier prompt left %d elements behind", got)
	}
	if got := onlyFakeInput(t, first).Call("listenerCount").Int(); got != 0 {
		t.Fatalf("earlier input kept %d listeners", got)
	}
}

func closeActiveWebFileSession() {
	activeWebFileSession.Lock()
	session := activeWebFileSession.session
	activeWebFileSession.Unlock()
	if session != nil {
		session.close()
	}
}

func fakeContains(root, target js.Value) bool {
	if root.Equal(target) {
		return true
	}
	children := root.Get("children")
	for i := 0; i < children.Length(); i++ {
		if fakeContains(children.Index(i), target) {
			return true
		}
	}
	return false
}

func fakeFind(root js.Value, tag string) js.Value {
	if root.Get("tagName").String() == tag {
		return root
	}
	children := root.Get("children")
	for i := 0; i < children.Length(); i++ {
		if found := fakeFind(children.Index(i), tag); !found.IsUndefined() {
			return found
		}
	}
	return js.Undefined()
}
