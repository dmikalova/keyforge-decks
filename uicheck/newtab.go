package main

import (
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// pointedHref returns the href of a link after the reader points at it.
func (c *checker) pointedHref(sel string) string {
	return c.eval(`(() => { const a = document.querySelector(` + strconv.Quote(sel) + `);
		a.dispatchEvent(new PointerEvent('pointerover', {bubbles: true}));
		return a.getAttribute('href') ?? '' })()`)
}

// newTabs checks that a middle click and a Cmd-click (Ctrl-click off macOS)
// on a filter, a sort and a deck open a new tab, and that the page stays.
func (c *checker) newTabs() {
	if c.w.mobile {
		return
	}

	mod := input.ModifierCtrl
	if runtime.GOOS == "darwin" {
		mod = input.ModifierMeta
	}

	// A deck link has the query only if the search has a card condition. The
	// first sort chip is the default order, which writes no term.
	page := "/?q=" + url.QueryEscape("card(type:creature) house:mars")

	for _, l := range []struct{ name, sel, want string }{
		{"filter", `.mk-facet a[data-term="house:brobnar"]`, "house:brobnar"},
		{"sort", `.mk-facet-chips li:nth-child(3) a[data-mk-href]`, "sort:"},
		{"deck", ".preview-name a", "type:creature"},
	} {
		c.open(page)
		c.expect("no query URL in the HTML of a "+l.name,
			!strings.Contains(c.eval(`document.querySelector(`+strconv.Quote(l.sel)+
				`).getAttribute('href') ?? ''`), "?q="), l.sel)

		for _, k := range []struct {
			name string
			opt  chromedp.MouseOption
		}{
			{"middle click", chromedp.ButtonMiddle},
			{"modifier click", chromedp.ButtonModifiers(mod)},
		} {
			before := c.eval(`location.href`)
			got := c.clickedTab(l.sel, k.opt)
			u, err := url.Parse(got)
			c.expect(k.name+" on a "+l.name+" opens a tab",
				err == nil && strings.Contains(u.Query().Get("q"), l.want), got)
			c.expect(k.name+" on a "+l.name+" keeps the page",
				c.eval(`location.href`) == before, before)
		}
	}
}

// clickedTab clicks the center of an element and returns the URL of the tab
// that opens, or "". It closes the tab.
func (c *checker) clickedTab(sel string, opt chromedp.MouseOption) string {
	known := map[target.ID]bool{}
	for _, t := range c.tabs() {
		known[t.TargetID] = true
	}

	at := strings.Split(c.eval(`(() => { const e = document.querySelector(`+strconv.Quote(sel)+`);
		e.scrollIntoView({block: 'center'}); const r = e.getBoundingClientRect();
		return (r.x + r.width / 2) + ' ' + (r.y + r.height / 2) })()`), " ")
	x, _ := strconv.ParseFloat(at[0], 64)
	y, _ := strconv.ParseFloat(at[1], 64)
	c.must(chromedp.Run(c.ctx, chromedp.MouseClickXY(x, y, opt)))

	for range 20 {
		c.wait(100 * time.Millisecond)

		for _, t := range c.tabs() {
			if known[t.TargetID] || t.Type != "page" || !strings.HasPrefix(t.URL, c.base) {
				continue
			}

			ctx, cancel := chromedp.NewContext(c.ctx, chromedp.WithTargetID(t.TargetID))
			c.must(chromedp.Run(ctx))
			cancel()

			return t.URL
		}
	}

	return ""
}

func (c *checker) tabs() []*target.Info {
	ts, err := chromedp.Targets(c.ctx)
	c.must(err)

	return ts
}
