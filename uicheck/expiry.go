package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// sessionExpiry ends the session of the reader on a deck page, then changes
// a tag and the note. The icons turn to a sign-in link, and the changes stay
// in the browser. The reader signs in again, and the changes are on the
// server: the tag chip and the note show after the page loads again.
func (c *checker) sessionExpiry(deck string) {
	c.open(deck)

	var href string
	c.must(chromedp.Run(c.ctx, chromedp.Location(&href)))
	c.must(chromedp.Run(c.ctx, network.DeleteCookies("kf_session").WithURL(href)))

	// A chip keeps the state that the reader chose, although the post got 401:
	// the change is kept and goes after the sign-in. Two changes, so it ends on.
	const chip = `#deck-own .own-tag[data-tag="uicheck-tag"]`
	c.jsClick(chip)
	c.wait(1500 * time.Millisecond)
	c.expect("the chip keeps its new state after the 401",
		c.eval(`document.querySelector('`+chip+`').getAttribute('aria-pressed')`) == "false", "")
	c.jsClick(chip)
	c.wait(1500 * time.Millisecond)
	c.expect("the chip keeps its second state after the 401",
		c.eval(`document.querySelector('`+chip+`').getAttribute('aria-pressed')`) == "true", "")
	c.eval(`document.getElementById('deck-own').scrollIntoView({block: 'center'}); ''`)
	c.viewShot("session-expired-tags")

	// A new tag, as the dialog of the gear makes it.
	c.jsClick("#deck-own .own-gear")
	c.waitFor("the gear opens the dialog", `document.getElementById('own-manage')?.open === true`)
	c.typeInto("#own-tag", "expiry tag")
	c.eval(`document.getElementById('own-tag').dispatchEvent(` +
		`new KeyboardEvent('keydown', {key: 'Enter', bubbles: true})); ''`)
	c.waitFor("the manage dialog shows the sign-in icon",
		`!!document.querySelector('#own-manage .own-state[data-signin]')`)
	c.expect(
		"the icon has a hint that shows at once",
		c.eval(
			`document.querySelector('#own-manage .own-state[data-signin]').dataset.tip`,
		) != "",
		"",
	)
	c.jsClick("#own-manage .mk-close")

	c.eval(`(() => { const b = document.getElementById('own-note'); b.focus(); ` +
		`b.value = 'kept over sign-in'; b.dispatchEvent(new Event('input')); b.blur(); return '' })()`)
	c.waitFor("the note shows the sign-in icon",
		`document.getElementById('own-note-state').hasAttribute('data-signin')`)
	c.expect("the note has no text link beside the icon",
		c.count(".own-signin") == 0, "")
	c.expect(
		"the changes are kept in the browser",
		c.eval(
			`String(Object.keys(localStorage).filter(k => k.startsWith('mk-autosave:')).length)`,
		) != "0",
		"",
	)
	c.viewShot("session-expired")

	// The hint shows at once on a hover, and the browser title does not.
	pos := c.eval(
		`(() => { const r = document.getElementById('own-note-state').getBoundingClientRect(); ` +
			`return Math.round(r.left + r.width / 2) + ',' + Math.round(r.top + r.height / 2) })()`,
	)
	var x, y float64
	if _, err := fmt.Sscanf(pos, "%g,%g", &x, &y); err != nil {
		c.fail("the position of the note icon", pos)
	}
	c.must(chromedp.Run(c.ctx, input.DispatchMouseEvent(input.MouseMoved, x, y)))
	c.waitFor("the hint shows on a hover",
		`getComputedStyle(document.getElementById('own-note-state'), '::after').content.length > 2`)
	c.viewShot("session-expired-hint")
	c.must(chromedp.Run(c.ctx, input.DispatchMouseEvent(input.MouseMoved, 1, 1)))

	// The icon goes to the sign-in, and the reader comes back to the page.
	// The reader signs in and lands on another page: the kept changes go from
	// there, and the deck page is not needed.
	c.devSignIn("Dev Tester", "/dev/sign-in?next=%2F")
	// The queue is empty; the draft of the note goes when the deck page loads.
	c.waitFor("no change is left in the queue",
		`Object.keys(localStorage).filter(k => k.startsWith('mk-autosave:queue:')).length === 0`)
	// The note goes from its draft when the deck page loads. Then the server has
	// both, and the page loads again from it.
	c.open(deck)
	c.waitFor("the draft of the note is saved",
		`Object.keys(localStorage).filter(k => k.startsWith('mk-autosave:')).length === 0`)
	c.open(deck)
	c.expect(
		"the server has the tag",
		c.eval(`String([...document.querySelectorAll('#deck-own .own-tag')]`+
			`.some(b => b.textContent === 'expiry-tag'))`) == "true",
		"",
	)
	c.expect("the server has the note",
		c.eval(`document.getElementById('own-note').value`) == "kept over sign-in",
		c.eval(`document.getElementById('own-note').value`))

	// The later checks read the note of the earlier one.
	c.eval(
		`(() => { const b = document.getElementById('own-note'); b.value = 'uicheck note more'; ` +
			`b.dispatchEvent(new Event('input')); b.blur(); return '' })()`,
	)
	c.waitFor("the note saves again",
		`document.getElementById('own-note-status').textContent === 'Saved'`)
}

// stickyBanner checks that the title and the close button of the open card
// view stay at the top while a long view scrolls, also when the part under
// the picture (the rulings) is the tall one. A phone has the button at the
// corner, so the check is for the desk width.
func (c *checker) stickyBanner() {
	if c.w.mobile {
		return
	}

	got := c.eval(`(() => {
		const d = document.querySelector('.mk-peek-dialog[open]');
		const body = d.querySelector('.mk-peek-body');
		const card = d.querySelector('.mk-card');
		if (!body || !card) return 'no parts';
		// A card of the fixture may have no rulings: the part under the picture is
		// made here, as the view makes it for a card with rulings.
		const below = card.querySelector('.mk-card-below') || card.appendChild(Object.assign(document.createElement('div'), {className: 'mk-card-below'}));
		const pad = document.createElement('div');
		pad.style.height = '3000px';
		below.append(pad);
		const t = d.querySelector('.mk-card-info > .mk-card-title');
		const x = d.querySelector('.mk-card-info > .mk-card-close');
		const top = (e) => Math.round(e.getBoundingClientRect().top);
		body.scrollTop = 0;
		const a = [top(t), top(x)];
		body.scrollTop = 1500;
		const b = [top(t), top(x)];
		pad.remove();
		return (a[0] === b[0] && a[1] === b[1] ? 'sticks' : 'moves') + ' ' + a + ' ' + b;
	})()`)
	c.expect("the title and the close button stay at the top of a long card view",
		strings.HasPrefix(got, "sticks"), got)
}
