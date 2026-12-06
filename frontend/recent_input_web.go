//go:build js && wasm

package frontend

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"syscall/js"
)

const webRecentPrefix = "/.aram/recent/"

// Cache Storage holds the binary payloads separately from localStorage's small
// settings quota. These origin-local keys are never fetched over the network.
func webRecentCache() (js.Value, error) {
	caches := js.Global().Get("caches")
	if !caches.Truthy() {
		return js.Undefined(), errors.New("Cache Storage unavailable")
	}
	return awaitCachePromise(caches.Call("open", "aram-recent-inputs-v1"))
}

func awaitCachePromise(promise js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	done := make(chan result, 1)
	success := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- result{value: args[0]}
		return nil
	})
	defer success.Release()
	failure := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- result{err: fmt.Errorf("browser storage: %v", args[0])}
		return nil
	})
	defer failure.Release()
	promise.Call("then", success, failure)
	r := <-done
	return r.value, r.err
}

// Browser privacy settings may throw synchronously before returning a promise.
func recoverStorageError(err *error) {
	if reason := recover(); reason != nil {
		*err = fmt.Errorf("browser storage: %v", reason)
	}
}

func (webPicker) storeRecentInput(name string, data []byte) (_ string, err error) {
	defer recoverStorageError(&err)
	cache, err := webRecentCache()
	if err != nil {
		return "", err
	}
	name = path.Base(name)
	if name == "." || name == ".." || name == "/" {
		name = "document"
	}
	key := fmt.Sprintf("%s%x/%s", webRecentPrefix, sha256.Sum256(data), name)
	body := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(body, data)
	response := js.Global().Get("Response").New(body)
	_, err = awaitCachePromise(cache.Call("put", (&url.URL{Path: key}).EscapedPath(), response))
	if err != nil {
		return "", err
	}
	return key, nil
}

func (webPicker) loadRecentInput(key string) (data []byte, err error) {
	defer func() {
		if recover() != nil || err != nil {
			data, err = nil, errors.New(webPickerText("Open the original game file again. Its browser copy is unavailable."))
		}
	}()
	cache, err := webRecentCache()
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(key, webRecentPrefix) {
		return nil, errors.New("unknown recent file")
	}
	response, err := awaitCachePromise(cache.Call("match", (&url.URL{Path: key}).EscapedPath()))
	if err != nil || !response.Truthy() {
		return nil, errors.New("missing cached file")
	}
	buffer, err := awaitCachePromise(response.Call("arrayBuffer"))
	if err != nil {
		return nil, err
	}
	data = make([]byte, buffer.Get("byteLength").Int())
	js.CopyBytesToGo(data, js.Global().Get("Uint8Array").New(buffer))
	return data, nil
}

func (webPicker) forgetRecentInput(key string) {
	if !strings.HasPrefix(key, webRecentPrefix) {
		return
	}
	var err error
	defer recoverStorageError(&err)
	cache, err := webRecentCache()
	if err == nil {
		_, _ = awaitCachePromise(cache.Call("delete", (&url.URL{Path: key}).EscapedPath()))
	}
}
