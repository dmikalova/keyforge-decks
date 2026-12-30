package main

// together checks the Houses together setting: the three houses side by side
// on a phone, on the deck page and on the search page. A card name must keep
// its room: no row of a house shows a name of less than 4 letters wide.
func (c *checker) together() {
	c.open("/")
	href := c.eval(`document.querySelector('.preview-name a')?.getAttribute('href') ?? ''`)

	c.eval(`document.cookie = "kf_view=together; path=/"; "ok"`)
	defer c.eval(`document.cookie = "kf_view=; path=/; max-age=0"; "ok"`)

	narrow := func(sel string) string {
		return c.eval(
			`(() => { const bad = [...document.querySelectorAll('` + sel + `')].filter(t => {
			const em = Number.parseFloat(getComputedStyle(t).fontSize) || 12;
			return t.clientWidth < em * 4;
		}); return bad.length + ' of ' + document.querySelectorAll('` + sel + `').length })()`,
		)
	}

	c.open(href)
	c.expect("together deck page has the class",
		c.eval(`String(document.documentElement.classList.contains('v-together'))`) == "true", "")

	got := narrow(".decklist .card-row a.title")
	c.expect(
		"together deck page: no name under 4 letters wide",
		got[0] == '0' && got[1] == ' ',
		got,
	)
	c.noSideScroll("together deck page")
	c.viewShot("together-deck")

	c.open("/")
	got = narrow(".preview .card-row a.title")
	c.expect(
		"together search page: no name under 4 letters wide",
		got[0] == '0' && got[1] == ' ',
		got,
	)
	c.viewShot("together-search")

}
