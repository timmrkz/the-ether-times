//go:build !darwin

package main

// spellingChecked asks for nothing away from macOS. WebView2 checks
// spelling by itself, and WebKitGTK was not looked at.
func spellingChecked() spellingRaw { return spellingRaw{} }
