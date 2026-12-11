package main

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// tracking checks the deck tracking: a deck page of a reader who is not
// signed in, the header and the deck data column of a signed-in reader in
// the first paint, the Mine chip, a new tag chip, the note that saves as
// the reader types and never changes under the keys, the searches is:mine
// and tag:, the account page, the owner badge and the profile page. The
// site serves /dev/sign-in for the check (mage ui:check), and keeps the
// deck data in memory.
func (c *checker) tracking() {
	c.clearCookies()

	deck := c.firstDeckPath()
	c.open(deck)
	c.expect("a reader who is not signed in gets no chips and no note box",
		c.count("#deck-own .own-mine, #deck-own textarea, .own-signin") == 0, c.text(".deck-info"))
	c.noSideScroll("signed-out deck page")
	c.viewShot("deck-signed-out")

	c.devSignIn("Dev Tester", "/dev/sign-in?next="+url.QueryEscape(deck))
	// The server renders the avatar and the column: no load moves them.
	c.expect("the header shows the avatar in the first paint",
		c.eval(`String(!document.querySelector('#mk-menu-button .mk-avatar').hidden)`) == "true",
		c.eval(`document.getElementById('mk-header').dataset.mkReader ?? ''`))
	c.expect("the deck data column is in the page", c.count("#deck-own #own-note") == 1,
		c.text(".deck-info"))

	if c.eval(
		`document.querySelector('#deck-own .own-mine').getAttribute('aria-pressed')`,
	) != "true" {
		c.jsClick("#deck-own .own-mine")
	}

	c.waitFor("the Mine chip turns on",
		`document.querySelector('#deck-own .own-mine')?.getAttribute('aria-pressed') === 'true'`)

	c.jsClick("#deck-own .own-plus")
	c.waitFor("the new tag box shows", `document.activeElement?.id === 'own-tag'`)
	c.typeInto("#own-tag", "uicheck tag")
	c.eval(`document.getElementById('own-tag').dispatchEvent(` +
		`new KeyboardEvent('keydown', {key: 'Enter', bubbles: true})); ''`)
	c.waitFor("the tag chip shows on", `[...document.querySelectorAll('#deck-own .own-tag')]`+
		`.some(b => b.textContent === 'uicheck-tag' && b.getAttribute('aria-pressed') === 'true')`)

	c.noteNoClobber()
	c.noSideScroll("signed-in deck page")
	c.viewShot("deck-signed-in")

	c.open("/?q=is:mine")
	n := c.text("#count")
	c.expect("is:mine finds the deck", strings.HasPrefix(n, "1 deck"), n)
	// A phone folds the sidebar into a dialog, so the check reads the text
	// that does not show.
	side := c.eval(`document.querySelector("#controls")?.textContent ?? ""`)
	c.expect("the sidebar has My decks", strings.Contains(side, "uicheck-tag"), side)
	rows := c.eval(
		`[...document.querySelectorAll(".preview-tags .tag-chip")].map(a => a.textContent).join(",") +
		" / " + (document.querySelector(".preview-note")?.textContent.trim() ?? "")`,
	)
	c.expect(
		"the preview shows the tag and the note",
		strings.Contains(rows, "uicheck-tag") &&
			strings.Contains(strings.ToLower(rows), "uicheck note"),
		rows,
	)
	c.noSideScroll("search with preview rows")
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

	c.devSignIn("Other Tester", "/dev/sign-in?other=1&next="+url.QueryEscape(deck))
	c.expect(
		"the badge is in the page",
		c.count("#deck-own .own-owners") == 1,
		c.text(".deck-info"),
	)
	badge := c.text("#deck-own")
	c.expect(
		"another reader sees the owner, not the note or the tag",
		strings.Contains(badge, "Owned by Dev Tester") &&
			!strings.Contains(badge, "uicheck"),
		badge,
	)

	c.expect("the profile URL has the user name", profile == "/u/dev-tester", profile)

	c.open("/?q=" + url.QueryEscape("user:dev-tester"))
	n = c.text("#count")
	c.expect("another reader finds the shared deck with user:", strings.HasPrefix(n, "1 deck"), n)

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

// noteNoClobber types a note while a slow save is on its way. The text in
// the box must stay what the reader typed, and the last save must have all
// of it.
func (c *checker) noteNoClobber() {
	c.eval(`(() => { const f = window.fetch; window.fetch = async (u, o) => { ` +
		`if (o?.method === 'POST' && String(u).endsWith('/note')) ` +
		`await new Promise(r => setTimeout(r, 1500)); return f(u, o) }; return '' })()`)

	// The keys take the place of a note of an earlier run.
	c.eval(
		`document.getElementById('own-note').focus(); document.getElementById('own-note').select(); ''`,
	)
	c.typeKeys("uicheck note")
	// The idle time starts the first save, and the keys go on while it is
	// on its way.
	c.wait(1000 * time.Millisecond)
	c.typeKeys(" more")

	want := "uicheck note more"
	c.expect("the box keeps the keys while a save is on its way",
		c.eval(`document.getElementById('own-note').value`) == want,
		c.eval(`document.getElementById('own-note').value`))

	for range 60 {
		if c.eval(`document.getElementById('own-note-status').textContent`) == "Saved" {
			break
		}

		c.wait(100 * time.Millisecond)
	}

	c.expect(
		"the note saves",
		c.eval(`document.getElementById('own-note-status').textContent`) == "Saved",
		c.eval(`document.getElementById('own-note-status').textContent`),
	)
	c.expect("the box still has all the keys",
		c.eval(`document.getElementById('own-note').value`) == want,
		c.eval(`document.getElementById('own-note').value`))

	c.open(c.eval(`location.pathname`))
	c.expect("the server has the whole note",
		c.eval(`document.getElementById('own-note').value`) == want,
		c.eval(`document.getElementById('own-note').value`))
}

// devAvatar is the avatar of the test people of /dev/sign-in, as login
// gives it in /api/me.
const devAvatar = `{"image":"https://storage.googleapis.com/mklv-keyforge-cards-public/images/cards/callofthearchons/002.webp",` +
	`"style":"width:166.667%;margin-left:-33.333%;margin-top:-22.222%"}`

// devSignIn signs a test person in at /dev/sign-in of the site. The guard
// then answers /api/me of login for that person, so the account check of
// the page agrees with the site.
func (c *checker) devSignIn(name, path string) {
	c.answerMe(stub{status: 200, typ: "application/json", body: []byte(
		`{"user":{"name":` + strconv.Quote(name) + `,"avatar":` + devAvatar + `},` +
			`"urls":{"account":"https://login.` + liveDomain + `/account"},"identities":[]}`,
	)})
	c.open(path)
}

// answerMe sets the answer of the guard to /api/me of login.
func (c *checker) answerMe(s stub) {
	if c.guard == nil {
		return
	}

	c.guard.mu.Lock()
	c.guard.stubs["https://login."+liveDomain+"/api/me"] = s
	c.guard.mu.Unlock()
}
