package num

import "regexp"

// wholeAddress is an address in a text, and not in a link, which it is a part
// of.
var wholeAddress = regexp.MustCompile(`(^|[^/\w])(0x[0-9a-fA-F]{4})[0-9a-fA-F]{32}([0-9a-fA-F]{4})\b`)

// CutAddresses is s with each address cut short the way explorers and
// wallets write it, 0xde36…e537, as the user asked on 27 December 2026.
func CutAddresses(s string) string { return wholeAddress.ReplaceAllString(s, "$1$2…$3") }
