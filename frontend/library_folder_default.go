//go:build !android && (!js || !wasm)

package frontend

func platformLibraryFolderPickerAvailable() bool { return true }
