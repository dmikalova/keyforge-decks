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

// meURL is the account API of the login service. A page without the
// sign-in hint cookie must not ask it, so it has no stub: the guard blocks
// it, and the check fails. devSignIn adds a stub for a signed-in check.
const meURL = "https://login." + liveDomain + "/api/me"

// settingsURL is where a page of a signed-in reader saves a setting, such
// as the choice of the first-visit dialog.
const settingsURL = meURL + "/settings"

// accountStubs answer the account calls of the mklv-ui frame for a
// signed-out reader. The page view counter posts to /api/view.
var accountStubs = map[string]stub{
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
	// asks are the requests of the pages to meURL, from the network events.
	asks []string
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
		switch e := ev.(type) {
		case *fetch.EventRequestPaused:
			// A listener must not block, and the answer is a call to Chrome.
			go g.answer(ctx, e)
		case *network.EventRequestWillBeSent:
			if strings.HasPrefix(e.Request.URL, meURL) {
				g.mu.Lock()
				g.asks = append(g.asks, e.Request.Method+" "+e.Request.URL)
				g.mu.Unlock()
			}
		}
	})

	return chromedp.Run(ctx, network.Enable(), fetch.Enable().WithPatterns([]*fetch.RequestPattern{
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

	// A PUT with JSON asks first with a preflight.
	if e.Request.Method == "OPTIONS" {
		headers = append(headers,
			&fetch.HeaderEntry{Name: "Access-Control-Allow-Methods", Value: "GET, PUT"},
			&fetch.HeaderEntry{Name: "Access-Control-Allow-Headers", Value: "Content-Type"},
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

// meAsks returns the requests of the pages to meURL.
func (g *liveGuard) meAsks() []string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return append([]string(nil), g.asks...)
}
