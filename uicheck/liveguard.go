package main

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"
	"sync"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// liveDomain is the domain of the live sites. A local run sends no request
// to it.
const liveDomain = "keyforge.cards"

// signedOut is the answer of the login service to a reader without a
// session.
var signedOut = stub{status: 401, typ: "application/json", body: []byte(`{"error":"signed_out"}`)}

// accountStubs answer the account calls of the mklv-ui frame as the login
// service answers a signed-out reader. Each page asks /api/me, and the page
// view counter posts to /api/view.
var accountStubs = map[string]stub{
	"https://login." + liveDomain + "/api/me":   signedOut,
	"https://login." + liveDomain + "/api/view": {status: 204},
}

// stub is the answer to one live URL.
type stub struct {
	status int64
	typ    string
	body   []byte
}

// liveGuard keeps a local run off the live sites. Chrome pauses each request
// to a keyforge.cards host. The guard lets a request to a local origin go,
// answers a URL with a stub, and blocks and records every other request.
type liveGuard struct {
	local map[string]bool

	// mu guards the stubs and the hits.
	mu    sync.Mutex
	stubs map[string]stub
	hits  []string
}

// newLiveGuard returns a guard that lets the local origins through and
// answers the stubs, keyed by the URL without the query.
func newLiveGuard(local []string, stubs map[string]stub) *liveGuard {
	g := &liveGuard{local: map[string]bool{}, stubs: stubs}

	for _, o := range local {
		if u, err := url.Parse(o); err == nil {
			g.local[u.Scheme+"://"+u.Host] = true
		}
	}

	return g
}

// start makes the tab of ctx send its requests to the guard. Call it before
// the first page loads.
func (g *liveGuard) start(ctx context.Context) error {
	chromedp.ListenTarget(ctx, func(ev any) {
		if e, ok := ev.(*fetch.EventRequestPaused); ok {
			// A listener must not block, and the answer is a call to Chrome.
			go g.answer(ctx, e)
		}
	})

	return chromedp.Run(ctx, fetch.Enable().WithPatterns([]*fetch.RequestPattern{
		{URLPattern: "*" + liveDomain + "*"},
	}))
}

// localSite tells if the site under check is a local server. A check of a
// deployed site may reach the live hosts.
func localSite(base string) bool {
	u, err := url.Parse(base)

	return err == nil && !liveHost(u.Hostname())
}

// liveHost tells if a host is on the live domain.
func liveHost(host string) bool {
	return host == liveDomain || strings.HasSuffix(host, "."+liveDomain)
}

// live tells if a URL goes to a live host.
func (g *liveGuard) live(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return true
	}

	return liveHost(u.Hostname()) && !g.local[u.Scheme+"://"+u.Host]
}

func (g *liveGuard) answer(ctx context.Context, e *fetch.EventRequestPaused) {
	ctx = cdp.WithExecutor(ctx, chromedp.FromContext(ctx).Target)

	if !g.live(e.Request.URL) {
		_ = fetch.ContinueRequest(e.RequestID).Do(ctx)

		return
	}

	g.mu.Lock()
	s, ok := g.stubs[strings.SplitN(e.Request.URL, "?", 2)[0]]
	if !ok {
		g.hits = append(g.hits, e.Request.Method+" "+e.Request.URL)
	}
	g.mu.Unlock()

	if !ok {
		_ = fetch.FailRequest(e.RequestID, network.ErrorReasonBlockedByClient).Do(ctx)

		return
	}

	var headers []*fetch.HeaderEntry
	if s.typ != "" {
		headers = append(headers, &fetch.HeaderEntry{Name: "Content-Type", Value: s.typ})
	}

	// The login service allows the keyforge.cards origins with
	// credentials, and the page reads the answer only with these headers.
	if o, ok := e.Request.Headers["Origin"].(string); ok {
		headers = append(headers,
			&fetch.HeaderEntry{Name: "Access-Control-Allow-Origin", Value: o},
			&fetch.HeaderEntry{Name: "Access-Control-Allow-Credentials", Value: "true"},
		)
	}

	_ = fetch.FulfillRequest(e.RequestID, s.status).
		WithResponseHeaders(headers).
		WithBody(base64.StdEncoding.EncodeToString(s.body)).
		Do(ctx)
}

// blocked returns the live requests that the guard blocked.
func (g *liveGuard) blocked() []string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return append([]string(nil), g.hits...)
}
