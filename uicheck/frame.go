package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// The checks of the mklv-ui page frame: the header, the menu, the dialogs,
// the themes and the modes, and the SEO parts of the page.

// scheme sets the system color scheme of the browser: "dark" or "light".
func (c *checker) scheme(mode string) {
	c.must(chromedp.Run(c.ctx, emulation.SetEmulatedMedia().WithFeatures(
		[]*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: mode}},
	)))
}

// clearCookies removes the theme cookies and the sign-in, so the page has
// the defaults and no reader.
func (c *checker) clearCookies() {
	c.must(chromedp.Run(c.ctx, network.ClearBrowserCookies()))
	c.forgetMe()
}

// key sends a key press to the page.
func (c *checker) key(k string) {
	c.eval(`(() => { document.body.dispatchEvent(new KeyboardEvent('keydown', {key: ` +
		strconv.Quote(k) + `, bubbles: true})); return '' })()`)
	c.wait(300 * time.Millisecond)
}

// header checks the parts of the header, left to right, and that it stays
// at the top.
func (c *checker) header() {
	c.clearCookies()
	c.open("/")

	got := c.eval(`(() => {
		const h = document.getElementById('mk-header');
		if (!h) return 'no header';
		const mark = h.querySelector('a.mk-mark');
		const svg = mark?.querySelector('svg rect');
		const logo = h.querySelector('.mk-brand .mk-logo-text');
		const name = h.querySelector('.mk-brand .mk-name')?.textContent.trim();
		const parts = [
			mark?.href === 'https://keyforge.cards/' ? 'mark' : 'no mark link',
			svg && svg.getAttribute('fill') === 'var(--primary-container)' ? 'themed svg' : 'no themed svg',
			logo && logo.textContent === 'KF Cards' && getComputedStyle(logo).fontFamily.includes('TeutonFett') && logo.nextElementSibling?.classList.contains('mk-brand-sep') ? 'logo' : 'no logo',
			name === 'Decks' ? 'Decks' : 'name ' + name,
			h.querySelector('.mk-brand')?.getAttribute('href') === '/' ? 'home' : 'no home',
			h.querySelector('.mk-middle #q[data-mk-search]') ? 'search' : 'no search',
			h.querySelector('.mk-middle #bar button[type=submit]') ? 'button' : 'no button',
			h.querySelector('#mk-menu-button') ? 'menu' : 'no menu',
			getComputedStyle(h).position,
		];
		return parts.join(' ');
	})()`)
	c.expect("header has the mark, logo, name, search, button and menu",
		got == "mark themed svg logo Decks home search button menu sticky", got)

	c.click("#mk-menu-button")
	items := c.eval(
		`(() => { const m = document.getElementById('mk-menu'); return m.matches(':popover-open') + ' ' + [...m.querySelectorAll('.mk-item')].filter(e => e.offsetParent !== null).map(e => e.textContent.trim()).join('|') })()`,
	)
	// At the top of the page the ? button in the header takes the place of
	// the help item, on a phone too.
	c.expect("the menu has Sign in, About and Theme",
		items == "true Sign in|Feedback|About|Theme" || items == "true Sign in|About|Theme" ||
			items == "true Sign in|Install app|About|Theme",
		items)
	shown := c.eval(`String(document.querySelector('.mk-help-btn').checkVisibility())`)
	c.expect("the header shows the ? button at the top of the page", shown == "true", shown)
	c.shot("menu")
	c.eval(`(() => { document.getElementById('mk-menu').hidePopover(); return '' })()`)

	c.eval(`(() => { window.scrollTo(0, 1500); return '' })()`)
	c.wait(500 * time.Millisecond)
	top := c.eval(
		`(() => { const r = document.getElementById('mk-header').getBoundingClientRect(); return Math.abs(r.top) < 1 && r.height > 0 ? 'top' : 'moved ' + r.top })()`,
	)
	c.expect("the header stays at the top after a scroll", top == "top", top)
	c.viewShot("scrolled")

	if c.w.mobile {
		// The phone header keeps its two lines and its buttons after a scroll.
		got := c.eval(`(() => {
			const q = document.getElementById('q').getBoundingClientRect();
			const m = document.getElementById('mk-menu-button').getBoundingClientRect();
			return [
				q.top >= m.bottom ? 'two lines' : 'one line',
				document.querySelector('.mk-help-btn').checkVisibility() ? 'help' : 'no help',
			].join(' ');
		})()`)
		c.expect("the scrolled phone header keeps its two lines and the ? button",
			got == "two lines help", got)
	}

	c.eval(`(() => { window.scrollTo(0, 0); return '' })()`)
	c.wait(400 * time.Millisecond)

	if !c.w.mobile {
		c.headerOneLine()
	} else {
		c.phoneHeaderRow()
	}
}

// phoneHeaderRow checks that the first row of the phone header holds the
// mark, the name, the ? button and the menu button at each phone width.
func (c *checker) phoneHeaderRow() {
	for _, w := range []int64{390, 375, 360} {
		c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(w, c.w.h, 2, true)))
		c.open("/")
		got := c.eval(`(() => {
			const els = ['.mk-mark', '.mk-brand', '.mk-help-btn', '#mk-menu-button'].map((s) => document.querySelector(s));
			const rs = els.map((e) => e.getBoundingClientRect());
			const mid = (r) => (r.top + r.bottom) / 2;
			const off = rs.filter((r) => !r.width || Math.abs(mid(r) - mid(rs[0])) > 8).length;
			const overlap = rs.some((r, i) => i > 0 && r.left < rs[i - 1].right);
			const right = rs[3].right <= window.innerWidth;
			return off === 0 && !overlap && right ? 'one row' : 'off ' + off + ' overlap ' + overlap + ' in ' + right;
		})()`)
		c.expect(
			fmt.Sprintf("phone header row holds the ? button at %dpx", w),
			got == "one row",
			got,
		)
	}

	c.viewShot("header-360")
	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, c.w.h, 2, c.w.mobile)))
}

// headerOneLine checks that the desk header is one line at each width.
func (c *checker) headerOneLine() {
	for _, w := range []int64{740, 860, 1000, 1280} {
		c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(w, c.w.h, 2, false)))
		c.open("/")
		got := c.eval(
			`(() => { const mid = (e) => { const r = e.getBoundingClientRect(); return r.width ? (r.top + r.bottom) / 2 : null }; const els = [document.querySelector('.mk-mark'), document.querySelector('.mk-brand'), document.getElementById('q'), document.querySelector('#bar button[type=submit]'), document.getElementById('mk-menu-button')].filter(e => e && mid(e) !== null); const ms = els.map(mid); const off = els.filter((e, i) => Math.abs(ms[i] - ms[2]) > 8).map(e => e.id || e.className); return els.length === 5 && !off.length ? 'one line' : 'off: ' + off.join(' ') + ' of ' + els.length })()`,
		)
		c.expect(fmt.Sprintf("header is one line at %dpx", w), got == "one line", got)
	}

	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, c.w.h, 2, c.w.mobile)))
}

// themeDialog checks that t opens the theme dialog, a tile applies its
// theme at once, and the mode switch works.
func (c *checker) themeDialog() {
	c.clearCookies()
	c.open("/")
	c.key("t")

	open := c.eval(`String(document.getElementById('mk-theme').open)`)
	tiles := c.count("#mk-theme .mk-tile")
	c.expect("t opens the theme dialog with the tiles", open == "true" && tiles > 10,
		open+" "+strconv.Itoa(tiles))

	c.jsClick(`#mk-theme .mk-tile[data-mk-tile="mars"]`)
	got := c.eval(
		`[document.documentElement.dataset.theme, document.getElementById('mk-theme').open, document.cookie.includes('kf-theme=mars')].join(' ')`,
	)
	c.expect("a tile applies its theme, and the dialog stays open", got == "mars true true", got)

	c.jsClick(`#mk-theme input[data-mk-mode][value="light"]`)
	mode := c.eval(`document.documentElement.dataset.mode`)
	c.expect("the mode switch sets light mode", mode == "light", mode)
	c.shot("theme-dialog")

	c.jsClick(`#mk-theme [data-mk-close]`)
	c.clearCookies()
}

// aboutDialog checks the About dialog: the footer text moved there.
func (c *checker) aboutDialog() {
	c.open("/")
	c.click("#mk-menu-button")
	c.jsClick(`#mk-menu [data-mk-open="mk-about"]`)

	got := c.eval(
		`(() => { const d = document.getElementById('mk-about'); if (!d.open) return 'closed'; const t = d.innerText; return ['Ghost Galaxy', 'Privacy policy', 'Terms of use', 'Source code', 'Search examples'].filter(w => !t.includes(w)).join(',') || (d.querySelector('a[href="https://keyforge.cards/credits"]') ? 'all' : 'no credits link') })()`,
	)
	c.expect("About shows the credits, privacy, disclaimer and source", got == "all", got)
	c.shot("about")
	c.eval(`(() => { document.getElementById('mk-about').close(); return '' })()`)

	foot := c.count("footer")
	c.expect("the page has no footer", foot == 0, strconv.Itoa(foot))
}

// helpDialog checks that ? opens the search examples, and that a dialog
// hides the card peek.
func (c *checker) helpDialog() {
	c.open("/")
	c.key("?")
	c.waitFor("help loads", `document.querySelector('#mk-help .syntax table') !== null`)
	got := c.eval(
		`(() => { const d = document.getElementById('mk-help'); return d.open + ' ' + d.querySelector('#mk-help-title')?.textContent.trim() })()`,
	)
	c.expect("? opens the search examples", got == "true Search examples", got)

	// The help is beside the page: the page is locked, and the search bar
	// over the scrim takes a click and the keys.
	c.wait(200 * time.Millisecond)
	got = c.eval(`(() => {
		const d = document.getElementById('mk-help');
		const q = document.getElementById('q');
		const r = q.getBoundingClientRect();
		const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
		const html = document.documentElement.classList;
		return [d.matches(':modal'), html.contains('mk-locked'), top === q].join(' ');
	})()`)
	c.expect("the help is beside the page, the page is locked, the bar takes a click",
		got == "false true true", got)
	c.shot("help")
	c.eval(
		`(() => { document.getElementById('q').dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true})); return '' })()`,
	)
	c.wait(200 * time.Millisecond)
	got = c.eval(
		`document.getElementById('mk-help').open + ' ' + document.documentElement.classList.contains('mk-locked')`,
	)
	c.expect("Esc closes the help and unlocks the page", got == "false false", got)

	c.key("/")
	focus := c.eval(`document.activeElement?.id || ''`)
	c.expect("/ goes to the search bar", focus == "q", focus)
	c.eval(`(() => { document.activeElement.blur(); return '' })()`)
}

// modes renders the pages in dark and in light with no cookie: the System
// default follows the browser. It takes the screenshots of both modes.
func (c *checker) modes() {
	for _, mode := range []string{"dark", "light"} {
		c.clearCookies()
		c.scheme(mode)
		c.open("/")

		got := c.eval(
			`document.documentElement.dataset.mode + ' ' + String(document.querySelectorAll('#decks .preview').length > 0)`,
		)
		c.expect(fmt.Sprintf("system %s mode renders the decks", mode), got == mode+" true", got)

		bg := c.eval(
			`(() => { const kind = (el) => { const [r, g, b] = getComputedStyle(el).backgroundColor.match(/\d+/g).map(Number); return (r + g + b) / 3 < 128 ? 'dark' : 'light' }; return kind(document.body) + ' ' + kind(document.getElementById('mk-header')) + ' ' + kind(document.querySelector('.preview')) })()`,
		)
		c.expect(
			fmt.Sprintf("%s mode has %s surfaces", mode, mode),
			bg == mode+" "+mode+" "+mode,
			bg,
		)
		c.viewShot("search-" + mode)

		c.click(`#view-btn`)
		c.wait(300 * time.Millisecond)
		open := c.eval(
			`String(document.getElementById('view-menu').open) + ' ' + document.querySelectorAll('#view-menu input[data-token]').length + ' ' + document.querySelectorAll('#view-menu .mk-lang').length`,
		)
		c.expect("the eye icon opens the display dialog", strings.HasPrefix(open, "true 1"), open)
		c.viewShot("display-" + mode)
		c.eval(
			`(() => { document.querySelector('#view-menu input[data-token="no-date"]').click(); return '' })()`,
		)
		c.wait(200 * time.Millisecond)
		date := c.eval(
			`getComputedStyle(document.querySelector('#decks .preview .data-date')).display`,
		)
		stamp := `document.querySelector('#decks .preview time.registered').textContent`
		c.expect(
			"the stamp is the hour with h",
			regexp.MustCompile(`^\d{4}-\d\d-\d\d \d\dh$`).MatchString(c.eval(stamp)),
			c.eval(stamp),
		)
		c.eval(
			`(() => { document.querySelector('#view-menu input[data-token="clock12"]').click(); return '' })()`,
		)
		c.wait(200 * time.Millisecond)
		c.expect(
			"the 12-hour clock shows am or pm",
			regexp.MustCompile(`^\d{4}-\d\d-\d\d (1[0-2]|[1-9])(am|pm)$`).
				MatchString(c.eval(stamp)),
			c.eval(stamp),
		)
		c.eval(
			`(() => { document.querySelector('#view-menu input[data-token="utc"]').click(); return '' })()`,
		)
		c.wait(200 * time.Millisecond)
		c.expect("UTC adds the zone", strings.HasSuffix(c.eval(stamp), "m UTC"), c.eval(stamp))
		c.expect("turning off the scan date hides it", date == "none", date)
		c.eval(
			`(() => { document.querySelector('#view-menu [data-reset]').click(); document.getElementById('view-menu').close(); return '' })()`,
		)

		href := c.eval(`document.querySelector('.preview-name a')?.getAttribute('href') ?? ''`)
		c.open(href)
		c.viewShot("deck-" + mode)
		c.open("/d/" + missingID)
		c.viewShot("missing-" + mode)
	}

	c.scheme("dark")
	c.clearCookies()
}

// notFound checks the 404 page: the search page with the notice at the top,
// at the same URL, and the words of the path in the search bar.
func (c *checker) notFound() {
	c.open("/d/no-such-page")
	got := c.eval(
		`[location.pathname, document.querySelector('#mk-header') !== null, document.querySelector('.mk-not-found-note')?.textContent, document.querySelector('#q')?.value, document.querySelector('#result-list') !== null].join(' / ')`,
	)
	c.expect(
		"the 404 page is the search page with the notice and the words of the path",
		got == "/d/no-such-page / true / Page not found / no such page / true",
		got,
	)
	c.shot("404")

	c.open("/syntax/")
	path := c.eval(`location.pathname`)
	c.expect("a trailing slash moves to the path without it", path == "/syntax", path)
}

// seo checks the parts of a page for search engines: one h1, the JSON-LD,
// and the deck title and type.
func (c *checker) seo() {
	c.open("/")
	got := c.eval(
		`(() => { const ld = [...document.querySelectorAll('script[type="application/ld+json"]')].map(s => JSON.parse(s.textContent)['@type']).join(','); return document.querySelectorAll('h1').length + ' ' + ld })()`,
	)
	c.expect("the search page has one h1 and a WebSite", got == "1 WebSite", got)

	href := c.eval(`document.querySelector('.preview-name a')?.getAttribute('href') ?? ''`)
	name := c.eval(`document.querySelector('.preview-name a')?.textContent.trim() ?? ''`)
	c.open(href)
	got = c.eval(
		`(() => { const ld = [...document.querySelectorAll('script[type="application/ld+json"]')].map(s => JSON.parse(s.textContent)['@type']).join(','); const og = document.querySelector('meta[property="og:type"]')?.content; return document.querySelectorAll('h1').length + ' ' + document.querySelector('h1').textContent.trim() + ' | ' + ld + ' ' + og })()`,
	)
	c.expect("the deck name is the one h1, with the breadcrumbs",
		got == "1 "+name+" | WebSite,BreadcrumbList article", got)
	title := c.eval(`document.title`)
	c.expect("the deck title is the deck name", title == name, title)
}

// tapTargets checks that the links and buttons on the first screen of a
// page are 24px tall or more (WCAG 2.5.8).
func (c *checker) tapTargets(path string) {
	c.open(path)

	got := c.eval(`(() => {
		const small = [];
		let n = 0;
		for (const e of document.querySelectorAll('a[href], button, input, select, summary')) {
			if (e.offsetParent === null || e.closest('dialog, [popover], .mk-sr')) continue;
			const r = e.getBoundingClientRect();
			if (r.bottom < 0 || r.top > innerHeight || r.width === 0) continue;
			n++;
			if (r.height < 23.5) small.push((e.className || e.tagName) + ' ' + Math.round(r.width) + 'x' + Math.round(r.height));
		}
		return small.length + ' of ' + n + (small.length ? ': ' + small.slice(0, 5).join(', ') : '');
	})()`)
	c.expect(
		"tap targets on the first screen of "+path+" are 24px tall",
		strings.HasPrefix(got, "0 of "),
		got,
	)
}

// firstDeckPath returns the path of the first deck of the search page.
func (c *checker) firstDeckPath() string {
	c.open("/")

	return c.eval(`document.querySelector('.preview-name a')?.getAttribute('href') ?? '/'`)
}

// statsRight checks that the stats of each deck preview are right of its
// houses on a desk, and under them on a phone.
func (c *checker) statsRight() {
	c.open("/")

	got := c.eval(
		`(() => { const bad = [...document.querySelectorAll('#decks .preview')].filter(p => {
		const s = p.querySelector('.preview-stats').getBoundingClientRect();
		const h = [...p.querySelectorAll('.preview-house')].map(e => e.getBoundingClientRect());
		return h.some(r => innerWidth > 720 ? r.right > s.left + 1 : r.bottom > s.top + 1);
	}); return bad.length + ' of ' + document.querySelectorAll('#decks .preview').length })()`,
	)
	c.expect("the preview stats are after the houses", strings.HasPrefix(got, "0 of "), got)

	if c.w.mobile {
		return
	}

	got = c.eval(
		`(() => { const bad = [...document.querySelectorAll('.preview-stats')].filter(s => {
		const [a, b] = [...s.children].map(e => e.getBoundingClientRect());
		return b && s.classList.contains('split') !== (a.right <= b.left + 1);
	}); return bad.length + ' of ' + document.querySelectorAll('.preview-stats').length })()`,
	)
	c.expect("long preview stats are in two columns", strings.HasPrefix(got, "0 of "), got)

	narrow := c.eval(
		`(() => { const h = document.querySelector('.preview-house'); const r = h.querySelector('.num');
		const cs = getComputedStyle(h); const roomy = h.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight) >= 14 * parseFloat(cs.fontSize);
		const shown = !!r && r.getBoundingClientRect().width > 0;
		return shown === roomy ? 'ok' : (shown ? 'shown in a squeezed house' : 'hidden in a roomy house') })()`,
	)
	// A house hides its numbers below 14em, as the container query says.
	c.expect(
		"the card numbers show beside the stats when the house has room",
		narrow == "ok",
		narrow,
	)
	c.viewShot("stats-columns")
}

// browse checks a browse page: the one h1 and the count line for screen
// readers, the deck previews, and the canonical link. A sidebar click runs a new query,
// and the h1 becomes the hidden h1 of the search page.
func (c *checker) browse() {
	c.open("/house/mars")

	got := c.eval(
		`(() => { const h = document.querySelectorAll('h1'); return h.length + ' ' + h[0].textContent.trim() + ' | ' + document.querySelector('link[rel=canonical]')?.href })()`,
	)
	c.expect("a house page has one h1 and its canonical link",
		got == "1 Mars decks | https://decks.keyforge.cards/house/mars", got)
	c.expect("a house page has the count line",
		strings.HasPrefix(c.text(".browse-head .intro"), "The catalog has "),
		c.text(".browse-head .intro"))
	c.expect("the browse heading is for screen readers only",
		c.count(".browse-head.mk-sr") == 1, strconv.Itoa(c.count(".browse-head.mk-sr")))
	c.expect("a house page shows the decks", c.count("#decks .preview") == firstPage,
		strconv.Itoa(c.count("#decks .preview")))
	c.noSideScroll("house page")
	c.viewShot("browse-house")

	c.open("/set/windsofexchange/house/mars")
	c.noSideScroll("set house page")
	c.viewShot("browse-set-house")

	c.open("/house/mars")

	if c.jsClick(`.mk-facet a[data-term="house:brobnar"]`) {
		c.wait(1200 * time.Millisecond)
		got = c.eval(
			`document.querySelectorAll('h1').length + ' ' + document.querySelector('h1').className + ' ' + location.search`,
		)
		c.expect("a new query hides the browse h1",
			strings.HasPrefix(got, "1 mk-sr ?q=") && c.count(".browse-head") == 0, got)
	}
}
