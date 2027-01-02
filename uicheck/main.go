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
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/page"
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
	guard  *liveGuard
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

	var guard *liveGuard
	if localSite(base) {
		guard = newLiveGuard([]string{base}, maps.Clone(accountStubs))
		c.guard = guard
		c.must(guard.start(ctx))
	}

	c.must(chromedp.Run(ctx, emulation.SetDeviceMetricsOverride(w.w, w.h, 2, w.mobile)))

	if w.mobile {
		c.must(chromedp.Run(ctx, emulation.SetTouchEmulationEnabled(true)))
	} else {
		// A headless Chrome has no mouse, so the hover peek and the focus of the
		// search bar (which ask for a hover and a fine pointer) would not run.
		c.must(chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := page.AddScriptToEvaluateOnNewDocument(deskPointer).Do(ctx)

			return err
		})))
	}

	c.intro()
	c.search()
	c.complete()
	c.deck()
	c.matchMarks()
	c.together()
	c.newTabs()
	c.scriptCookie()
	c.dialogCovers()
	c.missing()

	// The mklv-ui frame and the SEO parts.
	c.header()
	c.themeDialog()
	c.aboutDialog()
	c.helpDialog()
	c.modes()
	c.notFound()
	c.seo()
	c.browse()
	c.statsRight()
	c.lab()

	for _, p := range []string{"/", "/syntax", "/house/mars", "/set/windsofexchange/house/mars"} {
		c.tapTargets(p)
	}

	c.tapTargets(c.firstDeckPath())

	// The checks so far have no sign-in hint cookie.
	c.noMeRequests(guard)

	// The deck tracking signs a test person in, so it runs last.
	c.tracking()

	c.noLiveRequests(guard)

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

// viewShot saves a screenshot of the screen only, at the scroll place.
func (c *checker) viewShot(name string) {
	var b []byte
	c.must(
		chromedp.Run(c.ctx, chromedp.Sleep(400*time.Millisecond), chromedp.CaptureScreenshot(&b)),
	)
	c.must(os.WriteFile(filepath.Join(c.out, c.w.name+"-"+name+".png"), b, 0o600))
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

// firstPage is the number of decks of a page, and batchSize the number of
// each batch of the infinite scroll. They mirror FirstPageSize and BatchSize
// of internal/web, which this module does not import.
const (
	firstPage = 3
	batchSize = 12
)

// search checks the search page: the deck previews, no banner, the
// infinite scroll, the live search, the sidebar controls, the preview
// peek, and a parse error.
func (c *checker) search() {
	c.open("/")

	decks := c.count("#decks .preview")
	c.expect("search page previews", decks == firstPage, strconv.Itoa(decks))
	c.expect("preview cards", c.count("#decks .preview .card-row") >= firstPage*36,
		strconv.Itoa(c.count("#decks .preview .card-row")))
	c.expect("no banner", c.count(".banner") == 0, strconv.Itoa(c.count(".banner")))
	c.expect("sidebar sets and houses", c.count(".mk-facet a[data-term]") > 10,
		strconv.Itoa(c.count(".mk-facet a[data-term]")))
	c.noSideScroll("search page")
	c.shot("search")

	c.eval(
		`(() => { document.querySelector('#decks .preview-name a').textContent = 'Man Lam, "Cừu Non Dễ Chịu"'; return '' })()`,
	)
	c.eval(
		`(() => { document.querySelectorAll('dialog[open]').forEach(d => d.close()); return '' })()`,
	)

	var marks []byte
	c.must(chromedp.Run(c.ctx, chromedp.Sleep(400*time.Millisecond),
		chromedp.Screenshot("#decks .preview-head", &marks, chromedp.ByQuery)))
	c.must(os.WriteFile(filepath.Join(c.out, c.w.name+"-search-stacked-marks.png"), marks, 0o600))

	c.eval(`(() => { document.getElementById('sentinel').scrollIntoView(); return '' })()`)
	c.wait(1500 * time.Millisecond)

	more := c.count("#decks .preview")
	c.expect("infinite scroll", more == firstPage+batchSize, strconv.Itoa(more))

	// When the first page does not fill the screen, the sentinel is on the
	// screen at the start, and the first batch loads without a scroll.
	// On a phone the houses are one after the other, so a deck is about 2000px
	// tall: three decks need a taller screen.
	tall := int64(4000)
	if c.w.mobile {
		tall = 9000
	}

	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, tall, 2, c.w.mobile)))
	c.open("/")
	c.waitFor(
		"a tall screen loads the first batch without a scroll",
		`document.querySelectorAll('#decks .preview').length === `+strconv.Itoa(
			firstPage+batchSize,
		),
	)
	c.expect("a tall screen does not scroll", c.eval(`String(window.scrollY)`) == "0",
		c.eval(`String(window.scrollY)`))
	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, c.w.h, 2, c.w.mobile)))

	c.open("/")
	c.must(chromedp.Run(c.ctx,
		chromedp.SendKeys("#q", "house:mars"),
		chromedp.Sleep(1500*time.Millisecond),
	))

	count := c.text(".count")
	url := c.eval(`location.search`)
	c.expect("live search", !strings.HasPrefix(count, "2,000") && strings.Contains(url, "mars"),
		count+" "+url)

	c.sidebar()

	c.open("/?q=" + "houze:mars")
	c.expect("parse error", c.count(".error mark") == 1, c.text(".error"))
	c.shot("error")
}

// sidebar uses the controls: a house, an exclusion, a number range, a card,
// and the sort. Each one must write the query.
func (c *checker) sidebar() {
	if c.w.mobile {
		// On a phone the sidebar is closed under its Filters button. Open, the
		// sets, the houses and the flags sit in a strip of columns above the
		// results, as in the card gallery, and each name is on one line.
		shut := c.eval(
			`String(document.querySelector("#controls .mk-facets-strip")?.getBoundingClientRect().height || 0)`,
		)
		c.expect("phone sidebar starts closed", shut == "0", shut+"px")
		c.jsClick(`#controls .mk-facets-toggle`)
		c.wait(200 * time.Millisecond)

		wrapped := c.eval(
			`String([...document.querySelectorAll("#controls .mk-facets-strip .mk-facet-label")].filter(l => l.getBoundingClientRect().height > 30).map(l => l.textContent.trim()).join(", "))`,
		)
		c.expect("phone filter names stay on one line", wrapped == "", wrapped)

		cols := c.eval(
			`String(document.querySelector('#controls .mk-facets-strip')?.getBoundingClientRect().height || 0)`,
		)
		n, _ := strconv.Atoi(strings.Split(cols, ".")[0])
		c.expect("phone sidebar strip shows and stays short", n > 0 && n <= 300, cols+"px")
	}

	q := func() string { return c.eval(`new URLSearchParams(location.search).get('q') ?? ''`) }

	if c.jsClick(`.mk-facet a[data-term="house:brobnar"]`) {
		c.wait(1200 * time.Millisecond)
		c.expect("house checkbox adds a term", strings.Contains(q(), "house:brobnar"), q())
	}

	c.eval(
		`(() => { document.querySelector('.mk-facet a[data-term="set:DT"]').dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true, altKey: true})); return '' })()`,
	)
	c.wait(1200 * time.Millisecond)
	c.expect("alt-click excludes a set", strings.Contains(q(), "-set:darktidings"), q())

	c.eval(
		`(() => { const i = document.querySelector('.range[data-field="power"] [data-min]'); i.value = '60'; i.dispatchEvent(new Event('change', {bubbles: true})); return '' })()`,
	)
	c.wait(1200 * time.Millisecond)
	c.expect("power range writes a term", strings.Contains(q(), "power>=60"), q())

	c.eval(
		`(() => { document.querySelector('[data-card-name]').value = 'bumpsy'; document.querySelector('[data-card-copies]').value = '2'; document.querySelector('.card-picker button').click(); return '' })()`,
	)
	c.wait(1200 * time.Millisecond)
	c.expect("card picker adds a subquery", strings.Contains(q(), `card("bumpsy")>=2`), q())
	c.expect("card term listed", c.count(".terms li") == 1, strconv.Itoa(c.count(".terms li")))

	clickSort := func(label string) {
		c.eval(
			`(() => { [...document.querySelectorAll('[data-facet="Sort"] a')].find(a => a.textContent.trim() === ` + strconv.Quote(
				label,
			) + `)?.click(); return '' })()`,
		)
		c.wait(1200 * time.Millisecond)
	}

	clickSort("Power")
	c.expect("sort chip writes a directive", strings.Contains(q(), "sort:power"), q())
	clickSort("Power")
	c.expect("a second click turns the order", strings.Contains(q(), "sort:-power"), q())
	mode := c.eval(
		`document.querySelector('[data-facet="Sort"] a.active .mk-facet-mode')?.dataset.mode || ""`,
	)
	c.expect("the turned chip shows the order", mode == "rcount", mode)
	c.expect(
		"sidebar reads the query back",
		c.eval(`document.querySelector('.range[data-field="power"] [data-min]').value`) == "60",
		c.eval(`document.querySelector('.range[data-field="power"] [data-min]').value`),
	)
	c.shot("sidebar")
	c.eval(`window.scrollTo(0, 0); ""`)
	c.viewShot("sidebar-top")

	c.peekIn(".preview .card-row a.title", "preview-peek")
}

// deck checks a deck page: the houses, the cards with images, the gallery
// links, and the peek.
func (c *checker) deck() {
	c.open("/")
	href := c.eval(`document.querySelector('.preview-name a')?.getAttribute('href') ?? ''`)
	c.open(href)

	c.expect("deck houses", c.count(".house") >= 3, strconv.Itoa(c.count(".house")))
	c.expect("deck cards", c.count(".card-row") >= 36, strconv.Itoa(c.count(".card-row")))
	c.expect("gallery links",
		strings.HasPrefix(c.eval(`document.querySelector('.card-row a.title').href`),
			"https://gallery.keyforge.cards/card/"),
		c.eval(`document.querySelector('.card-row a.title').href`))
	c.noSideScroll("deck page")
	c.shot("deck")

	c.peekIn(".card-row a.title", "peek")
	c.lockKeepsWidth()

	if c.jsClick("#refresh button") {
		c.wait(1200 * time.Millisecond)
		c.expect(
			"refresh turns the arrows of its button",
			c.count("#refresh button.refresh-spin .refresh-icon") == 1 &&
				c.count("#refresh .hourglass") == 0,
			c.text("#refresh"),
		)
	}

	c.anchorClearsTitle()
	c.cardLink()
	c.decklistPop()
}

// anchorClearsTitle jumps to an anchor of the deck page by its hash, as a
// "same as" link does, and checks that its top is below the sticky deck
// name. A spacer gives the page room to scroll the anchor to the top.
func (c *checker) anchorClearsTitle() {
	got := c.eval(`(() => {
		const el = [...document.querySelectorAll('.deck [id]')].find((e) => e.offsetParent);
		if (!el) return 'no anchor';
		const pad = document.createElement('div');
		pad.style.height = '200vh';
		document.querySelector('.deck').append(pad);
		document.documentElement.style.scrollBehavior = 'auto';
		location.hash = el.id;
		const title = document.querySelector('.deck > .deck-title').getBoundingClientRect();
		const top = el.getBoundingClientRect().top;
		pad.remove();
		return (top >= title.bottom - 1 ? 'clear' : 'under') + ' #' + el.id + ' ' + top + ' ' + title.bottom;
	})()`)
	c.expect("an anchor clears the deck name", strings.HasPrefix(got, "clear"), got)
	c.eval(
		`history.replaceState(null, '', location.pathname + location.search); scrollTo(0, 0); ''`,
	)
}

// decklistPop opens the deck list image and checks that the blank deck
// list shows behind it, and that the image keeps its place while it loads
// and the scroll lock starts.
func (c *checker) decklistPop() {
	if !c.jsClick(".decklist-toggle") {
		return
	}

	left := `String(Math.round(document.querySelector('#decklist img').getBoundingClientRect().left))`
	first := c.eval(left)

	bg := c.eval(`getComputedStyle(document.querySelector('#decklist img')).backgroundImage`)
	c.expect("the blank deck list shows behind the deck list image",
		strings.Contains(bg, "decklist-blank.webp"), bg)

	c.wait(1500 * time.Millisecond)

	after := c.eval(left)
	c.expect("the deck list image keeps its place", first == after, first+" -> "+after)
	c.shot("decklist-pop")
	c.key("Escape")
	c.wait(500 * time.Millisecond)
}

// cardLink checks that the open card view is in the URL, and that a page
// load of that URL opens the view again.
func (c *checker) cardLink() {
	link := c.eval(`document.querySelector('.decklist .card-row').dataset.mkPeekLink || ''`)
	c.expect("a card row has a link name", link != "", link)

	c.jsClick(".decklist .card-row")
	c.wait(800 * time.Millisecond)

	got := c.eval(`new URL(location.href).searchParams.get('card') || ''`)
	c.expect("the open card view is in the URL", got == link, got)

	c.key("Escape")
	c.wait(500 * time.Millisecond)

	got = c.eval(`new URL(location.href).searchParams.get('card') || ''`)
	c.expect("closing the card view takes it out of the URL", got == "", got)

	c.open(c.eval(`location.pathname`) + "?card=" + link)

	open := c.eval(`String(!!document.querySelector('.mk-peek-dialog[open]'))`)
	c.expect("a card link opens its card view on load", open == "true", open)
	c.shot("card-link")
	c.stickyBanner()
	c.key("Escape")
	c.wait(500 * time.Millisecond)
}

// peekIn shows the card view of the first match of sel (mklv-ui peek): the
// hover peek on a desk, and the dialog after a tap on a phone.
func (c *checker) peekIn(sel, name string) {
	c.eval(
		`document.querySelector(` + strconv.Quote(sel) + `).scrollIntoView({block: "center"}); ""`,
	)
	c.wait(300 * time.Millisecond)

	xy := c.eval(
		`(() => { const r = document.querySelector(` + strconv.Quote(
			sel,
		) + `).getBoundingClientRect(); ` +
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

	view := `document.querySelector(".mk-peek:not([hidden])")`
	if c.w.mobile {
		view = `document.querySelector(".mk-peek-dialog[open]")`
	}

	img := c.eval(`(() => { const p = ` + view + `; ` +
		`const i = p && p.querySelector('.mk-card-image img'); ` +
		`return i ? (i.complete && i.naturalWidth > 0 ? 'loaded ' + i.src : 'broken ' + i.src) : 'hidden' })()`)
	c.expect(name+" shows the card image", strings.HasPrefix(img, "loaded"), img)

	c.shot(name)

	if c.w.mobile {
		// The dialog covers the page below the header, and the header stays
		// usable: a click on the scrim, just under the header, closes it.
		top := c.eval(`String(` + view + `.getBoundingClientRect().top)`)

		var y float64
		if _, err := fmt.Sscanf(top, "%g", &y); err != nil {
			c.fail("peek scrim", top)

			return
		}

		c.must(chromedp.Run(c.ctx, chromedp.MouseClickXY(5, y+5)))
	} else {
		c.must(chromedp.Run(c.ctx, input.DispatchMouseEvent(input.MouseMoved, 1, 1)))
	}

	c.wait(300 * time.Millisecond)
	hidden := c.eval(`String(` + view + ` === null)`)
	c.expect(name+" hides", hidden == "true", hidden)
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

// click clicks the element with a real mouse event and waits.
func (c *checker) click(sel string) {
	c.must(chromedp.Run(c.ctx, chromedp.Click(sel, chromedp.ByQuery)))
	c.wait(500 * time.Millisecond)
}

// waitFor waits up to 5 seconds until the script is true.
func (c *checker) waitFor(label, js string) {
	for range 50 {
		var ok bool
		c.must(chromedp.Run(c.ctx, chromedp.Evaluate(js, &ok)))

		if ok {
			return
		}

		c.wait(100 * time.Millisecond)
	}

	c.fail(label, "timed out: "+js)
}

// noLiveRequests fails the run for each live request that the guard
// blocked.
func (c *checker) noLiveRequests(g *liveGuard) {
	if g == nil {
		return
	}

	if hits := g.blocked(); len(hits) > 0 {
		c.fail("no request to a live "+liveDomain+" host", strings.Join(hits, " "))
	}
}

// noMeRequests checks that a signed-out page sends no request to /api/me
// of login: only a page with the sign-in hint cookie asks it.
func (c *checker) noMeRequests(g *liveGuard) {
	if g == nil {
		return
	}

	asks := g.meAsks()
	c.expect("no request to /api/me while signed out", len(asks) == 0, strings.Join(asks, " "))
}

// lockKeepsWidth opens the card view dialog of a card row and checks that
// the scroll lock keeps the width of the page: the page does not move
// sideways when the scroll bar goes away.
func (c *checker) lockKeepsWidth() {
	width := `String(document.querySelector('main').getBoundingClientRect().width)`
	before := c.eval(width)

	c.jsClick(".decklist .card-row")
	c.wait(800 * time.Millisecond)

	locked := c.eval(`String(document.documentElement.classList.contains('mk-locked'))`)
	c.expect("card view locks the page scroll", locked == "true", locked)

	after := c.eval(width)
	c.expect("card view keeps the page width", before == after, before+" -> "+after)

	c.key("Escape")
	c.wait(500 * time.Millisecond)

	locked = c.eval(`String(document.documentElement.classList.contains('mk-locked') || ` +
		`document.documentElement.classList.contains('mk-gutter'))`)
	c.expect("closing the card view unlocks the page", locked == "false", locked)
}

// dialogCovers opens the card view dialog of a deck preview on the search
// page and checks that its scrim covers the whole screen below the header.
func (c *checker) dialogCovers() {
	c.open("/")
	c.jsClick(".preview .card-row")
	c.wait(1200 * time.Millisecond)

	got := c.eval(`(() => { const d = document.querySelector('.mk-peek-dialog[open]'); ` +
		`if (!d) return 'no dialog'; const r = d.getBoundingClientRect(); ` +
		`return Math.round(r.left) + ' ' + Math.round(r.right) + ' ' + Math.round(r.bottom) + ' ' + ` +
		`document.documentElement.clientWidth + ' ' + innerHeight })()`)
	f := strings.Fields(got)
	ok := len(f) == 5 && f[0] == "0" && f[1] == f[3] && f[2] == f[4]
	c.expect("card view scrim covers the screen", ok, got)
	c.shot("dialog-covers")
	c.key("Escape")
}

// deskPointer makes a desk run report a mouse: matchMedia says hover and fine
// pointer for the queries of mklv-ui.
const deskPointer = `(() => {
  const real = matchMedia.bind(window);
  window.matchMedia = (q) => {
    const m = real(q);
    if (!/hover: ?hover|pointer: ?fine/.test(q)) return m;
    return new Proxy(m, { get: (t, k) => (k === 'matches' ? !/any-|not |none|coarse/.test(q) : typeof t[k] === 'function' ? t[k].bind(t) : t[k]) });
  };
})();`
