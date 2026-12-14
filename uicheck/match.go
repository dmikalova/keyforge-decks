package main

import (
	"net/url"
	"strconv"
)

// matchMarks checks the card marks of a search with a card condition: the
// tiles mark the matching cards, and the deck link opens the deck page with
// the same marks.
func (c *checker) matchMarks() {
	c.open("/?q=" + url.QueryEscape("card(type:creature)"))
	n := c.count(".preview .card-row.match")
	c.expect("search marks the matching cards", n > 0, strconv.Itoa(n))

	bg := c.eval(`getComputedStyle(document.querySelector(".card-row.match")).backgroundColor`)
	c.expect("a marked card has a background", bg != "" && bg != "rgba(0, 0, 0, 0)", bg)
	c.viewShot("match-search")

	searched := c.eval(`document.querySelector("#q").value`)
	href := c.eval(`document.querySelector(".preview-name a").getAttribute("href")`)
	c.open(href)
	n = c.count(".decklist .card-row.match")
	c.expect("deck page marks the matching cards", n > 0, href+" "+strconv.Itoa(n))
	q := c.eval(`document.querySelector("#q").value`)
	c.expect(
		"deck page keeps the query in the search bar",
		q != "" && q == searched,
		searched+" then "+q,
	)
	c.viewShot("match-deck")
}
