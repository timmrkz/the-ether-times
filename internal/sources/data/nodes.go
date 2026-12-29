package data

import (
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

// The public nodes know the user's address and block one that asks on. Each
// reading of a story hears by itself when a node refuses, see nodeAsker, and
// two researches at once do not hear each other. So the app holds one client
// for all of them, which spreads the calls to the nodes of Ethereum, a
// story that names three addresses asks about 150 things of them, and leaves a
// node alone that refused nodeRefusals times with nothing given in between.
const (
	nodeGap      = 100 * time.Millisecond
	nodeRefusals = 4
	nodeRest     = 10 * time.Minute
)

// nodeGate is the transport of that client. at and rests are by the node's host.
type nodeGate struct {
	next http.RoundTripper
	mu   sync.Mutex
	// at is when the next call may go to a host, refused how often it refused
	// in a row, and rests until when it is left alone.
	at, rests map[string]time.Time
	refused   map[string]int
}

// nodes is client for the whole life of the app, whose readings share how the
// public nodes are asked, see Lookups.
func nodes(client *http.Client) *http.Client {
	c := *client
	c.Transport = &nodeGate{next: client.Transport, at: map[string]time.Time{}, rests: map[string]time.Time{}, refused: map[string]int{}}
	return &c
}

// nodeHosts is the host of every node, and whether its calls are spread.
var nodeHosts = func() map[string]bool {
	out := map[string]bool{}
	add := func(node string) {
		if u, err := url.Parse(node); err == nil && u.Host != "" {
			out[u.Host] = slices.Contains(namedNodes, node)
		}
	}
	for _, c := range chainNodes {
		add(c.node)
		add(c.receipts)
	}
	for _, n := range namedNodes {
		add(n)
	}
	return out
}()

func (g *nodeGate) RoundTrip(r *http.Request) (*http.Response, error) {
	next := g.next
	if next == nil {
		next = http.DefaultTransport
	}
	host := r.URL.Host
	spread, node := nodeHosts[host]
	if !node {
		return next.RoundTrip(r)
	}
	g.mu.Lock()
	now := time.Now()
	resting, wait := now.Before(g.rests[host]), time.Duration(0)
	if spread && !resting {
		wait = max(g.at[host].Sub(now), 0)
		g.at[host] = now.Add(wait + nodeGap)
	}
	g.mu.Unlock()
	if resting {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return &http.Response{Status: "429 left alone", StatusCode: http.StatusTooManyRequests, Proto: r.Proto, ProtoMajor: r.ProtoMajor, ProtoMinor: r.ProtoMinor, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	}
	if wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-t.C:
		case <-r.Context().Done():
			if r.Body != nil {
				_ = r.Body.Close()
			}
			return nil, r.Context().Err()
		}
	}
	a, err := next.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if a.StatusCode != http.StatusTooManyRequests {
		g.refused[host] = 0
	} else if g.refused[host]++; g.refused[host] >= nodeRefusals {
		g.refused[host], g.rests[host] = 0, time.Now().Add(nodeRest)
	}
	return a, nil
}
