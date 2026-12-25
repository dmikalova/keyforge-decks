package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// lab checks the card art overlay lab: it is not for search engines, the
// composed images draw, and the canvas exports a PNG (no tainted canvas).
func (c *checker) lab() {
	c.open("/lab/cardart-overlay")

	robots := c.eval(`document.querySelector('meta[name="robots"]')?.content ?? ''`)
	c.expect(
		"the lab page has noindex",
		robots != "" && strings.Contains(robots, "noindex"),
		robots,
	)

	done := ""
	for range 120 {
		done = c.eval(`document.body.dataset.enhDone ?? ''`)
		if done != "" {
			break
		}

		c.wait(time.Second)
	}

	c.expect("the lab page draws all of its parts", done == "1", done)

	errs := c.count(".enh-error")
	first := c.eval(`document.querySelector(".enh-error")?.textContent ?? ""`)
	c.expect("the lab page shows no errors", errs == 0, strconv.Itoa(errs)+" "+first)

	broken := c.eval(
		`String([...document.querySelectorAll('.enh-fig img')].filter(i => !i.complete || i.naturalWidth === 0).length) + ' of ' + document.querySelectorAll('.enh-fig img').length`,
	)
	c.expect(
		"the composed images show",
		len(broken) > 5 && broken[:5] == "0 of " && broken != "0 of 0",
		broken,
	)

	png := c.evalAsync(
		`(async () => { const a = document.querySelector('.enh-fig a.enh-download'); if (!a) return 'none'; const b = await (await fetch(a.href)).blob(); return b.type + ' ' + a.download.endsWith('.png') })()`,
	)
	c.expect("the Download link gives a PNG", png == "image/png true", png)
	// The page is too tall for a full screenshot.
	c.viewShot("lab")
}

// evalAsync runs js that gives a promise and returns its value.
func (c *checker) evalAsync(js string) string {
	var s string
	c.must(chromedp.Run(c.ctx, chromedp.Evaluate(
		js,
		&s,
		func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) },
	)))

	return s
}
