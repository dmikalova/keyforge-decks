package main

import (
	"strings"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// complete uses the completion list of the search bar with the keys: a
// value after a field, a card name in card(...), Esc, and the card box.
// It also checks that the placeholder fits in the bar.
func (c *checker) complete() {
	c.open("/")

	fits := c.eval(`(() => {
		const q = document.getElementById('q');
		const s = getComputedStyle(q);
		const ctx = document.createElement('canvas').getContext('2d');
		ctx.font = s.font;
		const room = q.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
		return ctx.measureText(q.placeholder).width <= room ? 'yes' : q.placeholder + ' in ' + room + 'px';
	})()`)
	c.expect("placeholder fits", fits == "yes", fits)

	// The search page puts the caret in the bar on load, without the
	// completion list. A touch screen gets no focus: it would open the
	// keyboard of a phone.
	got := c.eval(`(document.activeElement?.id || 'none') + ' ' + ` +
		`(document.getElementById('q-ac')?.hidden === false ? 'open' : 'closed')`)
	want := "q closed"
	if c.w.mobile {
		want = "none closed"
	}
	c.expect("the search page focuses the bar on a desk screen, without the list", got == want, got)

	c.must(chromedp.Run(c.ctx, chromedp.Focus("#q"), chromedp.SendKeys("#q", "house:bro")))
	c.wait(300 * time.Millisecond)
	c.expect("value list", c.text("#q-ac [role=option] .mk-ac-text") == "brobnar",
		c.text("#q-ac"))
	// The search bar field is a searchbox, and a searchbox does not allow
	// aria-expanded: the open list shows in the list itself.
	c.expect(
		"list open",
		c.eval(`String(document.getElementById('q-ac').hidden)`) == "false" &&
			c.eval(`String(document.getElementById('q').hasAttribute('aria-expanded'))`) == "false",
		"q-ac hidden or aria-expanded set",
	)
	c.viewShot("complete-values")

	c.must(chromedp.Run(c.ctx, chromedp.SendKeys("#q", kb.ArrowDown)))
	c.expect(
		"active option",
		c.eval(
			`document.getElementById('q').getAttribute('aria-activedescendant') ?? ''`,
		) == "q-ac-0",
		"aria-activedescendant",
	)
	c.must(chromedp.Run(c.ctx, chromedp.SendKeys("#q", kb.Enter)))
	c.wait(300 * time.Millisecond)
	c.expect(
		"Enter takes the value",
		c.eval(`document.getElementById('q').value`) == "house:brobnar",
		c.eval(`document.getElementById('q').value`),
	)

	c.typeKeys(` card("lib`)
	c.wait(800 * time.Millisecond)

	first := c.text("#q-ac [role=option] .mk-ac-text")
	c.expect("card names", strings.HasPrefix(strings.ToLower(first), "lib"), c.text("#q-ac"))
	c.viewShot("complete-names")

	c.must(chromedp.Run(c.ctx, chromedp.SendKeys("#q", kb.Tab)))
	c.wait(200 * time.Millisecond)

	v := c.eval(`document.getElementById('q').value`)
	// The field closes the "(" that the keys typed (mklv-ui complete).
	c.expect("Tab takes the name", v == `house:brobnar card("`+first+`")`, v)

	// ")" steps over the ")" that is there.
	c.typeKeys(") h")
	c.wait(200 * time.Millisecond)
	c.must(chromedp.Run(c.ctx, chromedp.SendKeys("#q", kb.Escape)))
	c.wait(200 * time.Millisecond)
	c.expect(
		"Esc closes the list",
		c.eval(`String(document.getElementById('q-ac').hidden)`) == "true",
		"list open",
	)
	c.expect(
		"Esc keeps the text",
		strings.HasSuffix(c.eval(`document.getElementById('q').value`), " h"),
		c.eval(`document.getElementById('q').value`),
	)

	if c.w.mobile {
		return
	}

	// The card box of the sidebar completes card names.
	// The card box is in a fold that a click on its heading opens.
	c.open("/")
	c.must(
		chromedp.Run(
			c.ctx,
			chromedp.Click(`[data-facet="Contains cards"] > summary`, chromedp.ByQuery),
		),
	)
	c.must(chromedp.Run(c.ctx, chromedp.Focus("#c-card"), chromedp.SendKeys("#c-card", "lib")))
	c.wait(800 * time.Millisecond)
	c.expect("card box names", c.count("#c-card-ac [role=option]") > 0, c.text("#c-card-ac"))
}

// typeKeys types text into the focused field as a keyboard does: each key
// down carries its text, so a page that cancels the key down (the "(" of
// the completion adds its ")") also cancels the text. chromedp.SendKeys
// sends the text in a separate char event that a page cannot cancel.
func (c *checker) typeKeys(text string) {
	for _, r := range text {
		s := string(r)
		c.must(chromedp.Run(c.ctx,
			input.DispatchKeyEvent(input.KeyDown).WithKey(s).WithText(s),
			input.DispatchKeyEvent(input.KeyUp).WithKey(s),
		))
	}
}
