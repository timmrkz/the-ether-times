package sources

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// The links of a brief are written by whoever posted the items, so a
// request for one must not reach this Mac or the network it is on: a
// link to a router's page or to a server on the Mac would be asked for
// from inside. PublicClient only connects to an address on the internet,
// checked on the address the name resolved to as the connection is made,
// so a name that resolves to a private address is refused too.

// ErrNotPublic is a link that leads to this Mac or its own network.
var ErrNotPublic = errors.New("it leads to this Mac or its own network, which the app does not ask")

// Public says whether ip is an address on the internet: not this Mac,
// not a private, shared or link-local network, not multicast, not the
// unspecified address.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	// The shared address space carriers put between people and the
	// internet, 100.64.0.0/10, is no more the internet than a home's.
	return !netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// dialPublic refuses a connection to an address that is not Public.
func dialPublic(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%s: %w", address, err)
	}
	if !Public(ap.Addr()) {
		return ErrNotPublic
	}
	return nil
}

// PublicClient is a client that only reaches the internet, waits at most
// timeout for an answer, and follows a redirect only to http or https,
// a few times.
func PublicClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: timeout, Control: dialPublic}
	transport := &http.Transport{
		// No proxy: the address checked is the one the request goes to.
		Proxy:               nil,
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: timeout,
		MaxIdleConns:        8,
		IdleConnTimeout:     30 * time.Second,
	}
	return &http.Client{Timeout: timeout, Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("sent on more than %d times", maxRedirects)
		}
		if req.URL.Scheme != "https" && req.URL.Scheme != "http" {
			return fmt.Errorf("sent on to %s, which is no web page", req.URL.Scheme)
		}
		return nil
	}}
}
