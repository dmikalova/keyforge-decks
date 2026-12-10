package main

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// tracking checks the deck tracking: the deck data part of a deck page for
// a reader who is not signed in, the Mine button, a tag and a note of a
// signed-in reader, the searches is:mine and tag:, the account page, the
// owner badge and the profile page. The site serves /dev/sign-in for the
// check (mage ui:check), and keeps the deck data in memory.
func (c *checker) tracking() {
	c.clearCookies()

	deck := c.firstDeckPath()
	c.open(deck)
	c.waitFor("the deck data part loads", `!!document.querySelector('#deck-own .own-signin')`)
	c.expect("a reader who is not signed in gets no Mine button",
		c.count("#deck-own .own-mine, #deck-own textarea") == 0, c.text("#deck-own"))
	c.noSideScroll("signed-out deck page")
	c.viewShot("deck-signed-out")

	c.open("/dev/sign-in?next=" + url.QueryEscape(deck))
	c.waitFor("the Mine button shows", `!!document.querySelector('#deck-own .own-mine')`)

	if c.eval(
		`document.querySelector('#deck-own .own-mine').getAttribute('aria-pressed')`,
	) != "true" {
		c.jsClick("#deck-own .own-mine")
	}

	c.waitFor("the Mine button turns on",
		`document.querySelector('#deck-own .own-mine')?.getAttribute('aria-pressed') === 'true'`)

	c.typeInto("#own-tag", "uicheck tag")
	c.jsClick(".own-add button")
	c.waitFor("the tag shows", `[...document.querySelectorAll('#deck-own .own-tag a')]`+
		`.some(a => a.textContent === 'uicheck-tag')`)

	c.typeInto("#own-note", "uicheck note")
	c.jsClick(".own-foot button")
	c.waitFor(
		"the note saves",
		`document.querySelector('#deck-own .own-status')?.innerText.includes('saved')`,
	)
	c.noSideScroll("signed-in deck page")
	c.viewShot("deck-signed-in")

	c.open("/?q=is:mine")
	n := c.text("#count")
	c.expect("is:mine finds the deck", strings.HasPrefix(n, "1 deck"), n)
	// A phone folds the sidebar into a dialog, so the check reads the text
	// that does not show.
	side := c.eval(`document.querySelector("#controls")?.textContent ?? ""`)
	c.expect("the sidebar has My decks", strings.Contains(side, "#uicheck-tag"), side)
	c.shot("mine")

	c.open("/?q=" + url.QueryEscape(`tag:uicheck-tag note:"uicheck NOTE"`))
	n = c.text("#count")
	c.expect("tag: and note: find the deck", strings.HasPrefix(n, "1 deck"), n)

	c.open("/account")
	c.expect(
		"the account page has the sharing line",
		strings.Contains(
			c.text("main"),
			"Shares your claimed decks, not notes or tags",
		),
		c.text("main"),
	)

	if c.eval(
		`String(!!document.querySelector('.share-row button[aria-pressed="false"]'))`,
	) == "true" {
		c.jsClick(".share-row button")
	}

	c.waitFor(
		"the sharing turns on",
		`!!document.querySelector('.share-row button[aria-pressed="true"]')`,
	)
	c.noSideScroll("account page")
	c.shot("account")

	profile := c.eval(
		`document.querySelector('.account-panel a[href^="/u/"]')?.getAttribute('href') ?? ''`,
	)

	c.open("/dev/sign-in?other=1&next=" + url.QueryEscape(deck))
	c.waitFor("the badge loads", `!!document.querySelector('#deck-own .own-owners')`)
	badge := c.text("#deck-own")
	c.expect(
		"another reader sees the owner, not the note or the tag",
		strings.Contains(badge, "Owned by Dev Tester") &&
			!strings.Contains(badge, "uicheck"),
		badge,
	)

	c.open(profile)
	got := c.text("main")
	c.expect("the profile lists the deck, not the note or the tag",
		strings.Contains(got, "1 deck") && !strings.Contains(got, "uicheck"), got)
	c.noSideScroll("profile page")
	c.shot("profile")

	for _, p := range []string{deck, "/account", profile} {
		c.tapTargets(p)
	}

	c.clearCookies()
}

// typeInto sets the value of a text box and sends its input event, so the
// Datastar binding reads it.
func (c *checker) typeInto(sel, text string) {
	c.eval(`(() => { const e = document.querySelector(` + strconv.Quote(sel) + `); ` +
		`e.value = ` + strconv.Quote(text) + `; ` +
		`e.dispatchEvent(new Event('input', {bubbles: true})); return '' })()`)
	c.wait(200 * time.Millisecond)
}
