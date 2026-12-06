//go:build !js || !wasm

package frontend

// platformURLAwaitsTap is false where links open without a browser tap prompt.
func platformURLAwaitsTap() bool { return false }
