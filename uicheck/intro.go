package main

import (
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// introKey is the storage key of the first-visit choice of the site.
const introKey = "kfdecks.intro"

// intro checks the first-visit dialog (#intro). The HTML has it open, so it
// paints with the page, also without JavaScript. The inline script after it
// closes it for a reader who has seen it. It runs first, while the browser
// profile has no storage.
func (c *checker) intro() {
	shown := `(() => { const d = document.getElementById('intro'); ` +
		`const r = d?.getBoundingClientRect(); ` +
		`return d?.open && r.width > 0 && r.height > 0 ? 'shown' : 'hidden' })()`

	// Without JavaScript the dialog shows. The scripts are off, so the page
	// saves nothing in the storage.
	c.must(chromedp.Run(c.ctx, emulation.SetScriptExecutionDisabled(true)))
	c.open("/")
	got := c.eval(shown)
	c.expect("the intro shows without JavaScript", got == "shown", got)
	c.viewShot("intro-no-js")
	c.must(chromedp.Run(c.ctx, emulation.SetScriptExecutionDisabled(false)))

	c.open("/")
	got = c.eval(shown + ` + ' ' + document.documentElement.classList.contains('mk-beside')`)
	c.expect("a first visit shows the intro beside the page", got == "shown true", got)
	c.waitFor("a first visit saves the intro as seen",
		`localStorage.getItem('`+introKey+`') === 'seen'`)
	c.viewShot("intro")

	c.must(chromedp.Run(c.ctx, chromedp.KeyEvent(kb.Escape)))
	c.waitFor("Esc closes the intro", `!document.getElementById('intro').open`)

	c.open("/")
	got = c.eval(shown + ` + ' ' + document.documentElement.classList.contains('mk-beside')`)
	c.expect("a reader who has seen the intro does not see it", got == "hidden false", got)

	// A linked dialog opens in place of the intro.
	c.eval(`(() => { localStorage.removeItem('` + introKey + `'); return '' })()`)
	c.open("/?dialog=mk-help")
	got = c.eval(shown + ` + ' ' + !!document.getElementById('mk-help')?.open`)
	c.expect("a linked dialog opens in place of the intro", got == "hidden true", got)
	c.eval(`(() => { document.querySelectorAll('dialog[open]').forEach(d => d.close()); ` +
		`localStorage.setItem('` + introKey + `', 'seen'); return '' })()`)
}
