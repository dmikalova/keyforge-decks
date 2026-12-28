package main

// scriptCookie checks the first visit to a shared search: the page that sets
// the script cookie loads the same URL again, and the results show.
func (c *checker) scriptCookie() {
	const page = "/?q=house%3Amars+sort%3Aname"

	c.clearCookies()
	c.open(page)
	c.expect("a first visit to a search shows the decks", c.count(".preview") > 0, page)
	c.expect("a first visit keeps the URL",
		c.eval(`location.pathname + location.search`) == page, c.eval(`location.href`))
}
