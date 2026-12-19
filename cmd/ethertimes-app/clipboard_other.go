//go:build !darwin

package main

// setRichClipboard puts text alone on the clipboard where the app is
// built for another system than a Mac, which ships only for a Mac, see
// clipboard_darwin.go.
func setRichClipboard(_, text string, plain func(string) bool) bool {
	return plain(text)
}
