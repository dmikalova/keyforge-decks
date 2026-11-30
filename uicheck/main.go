// Command uicheck loads the pages of decks.keyforge.cards in headless Chrome
// at a desk width and a phone width. It checks what the Go tests do not
// reach: the pages are not blank, the live search and the facet chips
// change the results, the infinite scroll loads the next batch, a deck page
// shows its cards and their images, the hover or tap peek shows a card
// image, a missing deck shows the hourglass, and the phone layout has no
// horizontal scroll. Run it with `mage ui:check`.
//
// It is its own module, so the site's module does not depend on chromedp.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// missingID is a deck ID that the fixture does not have.
const missingID = "00000000-0000-4000-8000-000000000000"

func main() {
	base := flag.String("base", "http://localhost:8080", "the URL of the site")
	out := flag.String("out", "tmp/ui", "the directory for the screenshots")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o750); err != nil {
		fmt.Println("ERROR", err)
		os.Exit(1)
	}

	failed := false

	for _, w := range []width{{"wide", 1280, 900, false}, {"narrow", 390, 844, true}} {
		if !run(*base, *out, w) {
			failed = true
		}
	}

	if failed {
		fmt.Println("FAILED")
		os.Exit(1)
	}

	fmt.Println("ALL UI CHECKS PASS")
}

// width is one screen size.
type width struct {
	name   string
	w, h   int64
	mobile bool
}

// checker runs the checks at one width.
type checker struct {
	ctx    context.Context
	base   string
	out    string
	w      width
	failed bool
}

func run(base, out string, w width) bool {
	actx, cancel := chromedp.NewExecAllocator(
		context.Background(),
		chromedp.DefaultExecAllocatorOptions[:]...)
	defer cancel()

	ctx, cancel := chromedp.NewContext(actx)
	defer cancel()

	ctx, cancel = context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	c := &checker{ctx: ctx, base: base, out: out, w: w}

	chromedp.ListenTarget(ctx, func(ev any) {
		switch e := ev.(type) {
		case *runtime.EventConsoleAPICalled:
			if e.Type == "error" {
				for _, a := range e.Args {
					c.fail("console error", string(a.Value)+" "+a.Description)
				}
			}
		case *runtime.EventExceptionThrown:
			c.fail("exception", e.ExceptionDetails.Text+" "+exception(e.ExceptionDetails))
		}
	})

	c.must(chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(w.w, w.h, 2, w.mobile)))

	if w.mobile {
		c.must(chromedp.Run(ctx, emulation.SetTouchEmulationEnabled(true)))
	}

	c.search()
	c.deck()
	c.missing()

	return !c.failed
}

func exception(d *runtime.ExceptionDetails) string {
	if d.Exception == nil {
		return ""
	}

	return d.Exception.Description
}

func (c *checker) fail(label, got string) {
	c.failed = true
	fmt.Printf("FAIL %s %s: %s\n", c.w.name, label, got)
}

func (c *checker) expect(label string, ok bool, got string) {
	if !ok {
		c.fail(label, got)

		return
	}

	fmt.Printf("PASS %s %s: %s\n", c.w.name, label, got)
}

func (c *checker) must(err error) {
	if err != nil {
		fmt.Printf("ERROR %s: %v\n", c.w.name, err)
		os.Exit(1)
	}
}

func (c *checker) wait(d time.Duration) { c.must(chromedp.Run(c.ctx, chromedp.Sleep(d))) }

func (c *checker) eval(js string) string {
	var s string
	c.must(chromedp.Run(c.ctx, chromedp.Evaluate(js, &s)))

	return s
}

func (c *checker) open(path string) {
	c.must(chromedp.Run(c.ctx, chromedp.Navigate(c.base+path), chromedp.WaitReady("body")))
	c.wait(900 * time.Millisecond)
}

func (c *checker) shot(name string) {
	var b []byte
	c.must(
		chromedp.Run(c.ctx, chromedp.Sleep(400*time.Millisecond), chromedp.FullScreenshot(&b, 80)),
	)
	c.must(os.WriteFile(filepath.Join(c.out, c.w.name+"-"+name+".jpg"), b, 0o600))
}

func (c *checker) count(sel string) int {
	n, _ := strconv.Atoi(
		c.eval(`String(document.querySelectorAll(` + strconv.Quote(sel) + `).length)`),
	)

	return n
}

func (c *checker) text(sel string) string {
	return c.eval(`document.querySelector(` + strconv.Quote(sel) + `)?.innerText ?? ''`)
}

// jsClick clicks the first element that matches the selector.
func (c *checker) jsClick(sel string) bool {
	ok := c.eval(`(() => { const e = document.querySelector(` + strconv.Quote(sel) +
		`); if (!e) return 'missing'; e.click(); return 'ok' })()`)
	if ok != "ok" {
		c.fail("click "+sel, ok)

		return false
	}

	return true
}

// noSideScroll checks that the page is no wider than the screen.
func (c *checker) noSideScroll(label string) {
	got := c.eval(`document.documentElement.scrollWidth + ' <= ' + window.innerWidth`)
	parts := strings.Split(got, " <= ")
	a, _ := strconv.Atoi(parts[0])
	b, _ := strconv.Atoi(parts[len(parts)-1])
	c.expect(label+": no horizontal scroll", a <= b, got)
}

// search checks the search page: the rows, the banner, the infinite
// scroll, the live search, a facet chip, and a parse error.
func (c *checker) search() {
	c.open("/")

	rows := c.count("#rows .row")
	c.expect("search page rows", rows == 50, strconv.Itoa(rows))
	c.expect("banner", strings.Contains(c.text(".banner"), "decks indexed"), c.text(".banner"))
	c.expect("facet chips", c.count(".chip") > 3, strconv.Itoa(c.count(".chip")))
	c.noSideScroll("search page")
	c.shot("search")

	c.eval(`(() => { document.getElementById('sentinel').scrollIntoView(); return '' })()`)
	c.wait(1500 * time.Millisecond)

	more := c.count("#rows .row")
	c.expect("infinite scroll", more == 100, strconv.Itoa(more))

	c.open("/")
	c.must(chromedp.Run(c.ctx,
		chromedp.SendKeys("#q", "house:mars"),
		chromedp.Sleep(1500*time.Millisecond),
	))

	count := c.text(".count")
	url := c.eval(`location.search`)
	c.expect("live search", !strings.HasPrefix(count, "2,000") && strings.Contains(url, "mars"),
		count+" "+url)

	if c.jsClick(".chip:not(.active)") {
		c.wait(1500 * time.Millisecond)
		c.expect("chip adds a term", c.count(".chip.active") >= 2, c.eval(`location.search`))
	}

	c.open("/?q=" + "hous:mars")
	c.expect("parse error", c.count(".error mark") == 1, c.text(".error"))
	c.shot("error")
}

// deck checks a deck page: the houses, the cards with images, the gallery
// links, and the peek.
func (c *checker) deck() {
	c.open("/")
	href := c.eval(`document.querySelector('#rows .row')?.getAttribute('href') ?? ''`)
	c.open(href)

	c.expect("deck houses", c.count(".house") >= 3, strconv.Itoa(c.count(".house")))
	c.expect("deck cards", c.count(".card-row") >= 36, strconv.Itoa(c.count(".card-row")))
	c.expect("gallery links",
		strings.HasPrefix(c.eval(`document.querySelector('.card-row a.title').href`),
			"https://gallery.keyforge.cards/card/"),
		c.eval(`document.querySelector('.card-row a.title').href`))
	c.noSideScroll("deck page")
	c.shot("deck")

	c.peek()

	if c.jsClick("#refresh button") {
		c.wait(1200 * time.Millisecond)
		c.expect("refresh shows the hourglass", c.count("#refresh .hourglass") == 1,
			c.text("#refresh"))
	}
}

// peek shows a card image: a hover on a desk, a tap on a phone.
func (c *checker) peek() {
	xy := c.eval(
		`(() => { const r = document.querySelector('.card-row a.title').getBoundingClientRect(); ` +
			`return (r.x + 10) + ',' + (r.y + r.height / 2) })()`,
	)

	var x, y float64
	if _, err := fmt.Sscanf(xy, "%g,%g", &x, &y); err != nil {
		c.fail("peek position", xy)

		return
	}

	if c.w.mobile {
		c.must(chromedp.Run(c.ctx, chromedp.MouseClickXY(x, y)))
	} else {
		c.must(chromedp.Run(c.ctx, input.DispatchMouseEvent(input.MouseMoved, x, y)))
	}

	c.wait(1500 * time.Millisecond)

	img := c.eval(`(() => { const p = document.getElementById('peek'); ` +
		`const i = p && !p.hidden && p.querySelector('img'); ` +
		`return i ? (i.complete && i.naturalWidth > 0 ? 'loaded ' + i.src : 'broken ' + i.src) : 'hidden' })()`)
	c.expect("peek shows the card image", strings.HasPrefix(img, "loaded"), img)

	if c.w.mobile {
		c.shot("peek")
		c.must(chromedp.Run(c.ctx, chromedp.MouseClickXY(5, 5)))
	} else {
		c.must(chromedp.Run(c.ctx, input.DispatchMouseEvent(input.MouseMoved, 1, 1)))
	}

	c.wait(300 * time.Millisecond)
	hidden := c.eval(`String(document.getElementById('peek')?.hidden)`)
	c.expect("the peek hides", hidden == "true", hidden)
}

// missing checks the page of a deck that the index does not have.
func (c *checker) missing() {
	c.open("/d/" + missingID)

	c.expect("missing deck hourglass", c.count("#refresh .hourglass") == 1, c.text("#refresh"))
	c.noSideScroll("missing deck")
	c.shot("missing")

	c.open("/?q=" + "https://www.keyforgegame.com/deck-details/" + missingID)
	c.expect(
		"a deck link opens the deck",
		strings.HasSuffix(c.eval(`location.pathname`), missingID),
		c.eval(`location.pathname`),
	)
}
