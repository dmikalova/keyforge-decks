package main

import (
	"cmp"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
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

	c.settingsType(0)
	c.settingsType(360)
	c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(c.w.w, c.w.h, 2, c.w.mobile)))
	c.open(deck)

	const titleMine = `document.querySelector('.deck-title .preview-mine')?.getAttribute('aria-pressed')`

	// The Mine button is in the title bar only: the notes column has no chip.
	c.expect("the notes column has no Mine chip", c.count("#deck-own .own-mine") == 0, "")

	if c.eval(titleMine) != "true" {
		c.click(".deck-title .preview-mine")
	}

	c.waitFor("the title button turns on", titleMine+` === 'true'`)
	c.click(".deck-title .preview-mine")
	c.waitFor("the title button turns off", titleMine+` === 'false'`)
	c.click(".deck-title .preview-mine")
	c.waitFor("the title button turns on again", titleMine+` === 'true'`)

	c.jsClick("#deck-own .own-gear")
	c.waitFor("the gear opens the dialog", `document.getElementById('own-manage')?.open === true`)
	c.typeInto("#own-tag", "uicheck tag")
	c.eval(`document.getElementById('own-tag').dispatchEvent(` +
		`new KeyboardEvent('keydown', {key: 'Enter', bubbles: true})); ''`)
	c.waitFor("the tag chip shows on", `[...document.querySelectorAll('#deck-own .own-tag')]`+
		`.some(b => b.textContent === 'uicheck-tag' && b.getAttribute('aria-pressed') === 'true')`)
	c.noSideScroll("tags and fields dialog")
	c.viewShot("deck-manage")
	c.jsClick("#own-manage .mk-close")
	c.waitFor("the dialog closes", `document.getElementById('own-manage')?.open === false`)

	// Clicks on a chip flip it at once, and the post waits for the last one: an even
	// number of clicks leaves the tag as it was.
	const chip = `#deck-own .own-tag[data-tag="uicheck-tag"]`
	for i := 0; i < 4; i++ {
		c.jsClick(chip)
	}

	c.expect("four clicks flip the chip at once and leave it on",
		c.eval(`document.querySelector('`+chip+`').getAttribute('aria-pressed')`) == "true", "")
	c.wait(1500 * time.Millisecond)
	c.open(deck)
	c.expect("the tag is still on after a load",
		c.eval(`document.querySelector('`+chip+`').getAttribute('aria-pressed')`) == "true", "")

	c.noteNoClobber()
	c.sessionExpiry(deck)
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
	c.expect("the preview of the Mine deck has the star",
		c.count(`.preview-head .preview-mine[aria-pressed="true"]`) == 1, rows)
	c.noSideScroll("search with preview rows")
	c.shot("mine")

	c.open("/")
	c.expect("only the Mine deck has the filled star, and every other deck an empty one",
		c.count(`.preview-mine[aria-pressed="true"]`) == 1 &&
			c.count(`.preview-mine[aria-pressed="false"]`) > 1, c.text("#count"))

	// A click on the star of another deck marks it, and a second click removes
	// the mark. The mark is on the server after a reload.
	other := c.eval(
		`document.querySelector('.preview-mine[aria-pressed="false"]').dataset.mineDeck`,
	)
	c.click(`.preview-mine[data-mine-deck="` + other + `"]`)
	c.wait(800 * time.Millisecond)
	c.open("/")
	c.expect(
		"the star marks a deck as mine",
		c.count(`.preview-mine[aria-pressed="true"]`) == 2,
		c.text("#count"),
	)
	c.click(`.preview-mine[data-mine-deck="` + other + `"]`)
	c.wait(800 * time.Millisecond)
	c.open("/")
	c.expect(
		"a second click removes the mark",
		c.count(`.preview-mine[aria-pressed="true"]`) == 1,
		c.text("#count"),
	)

	c.open("/?q=" + url.QueryEscape(`tag:uicheck-tag note:"uicheck NOTE"`))
	n = c.text("#count")
	c.expect("tag: and note: find the deck", strings.HasPrefix(n, "1 deck"), n)

	c.customFields(deck)

	// The account page of keyforge.cards sets the sharing through the API.
	c.open(deck)
	c.eval(`fetch('/api/sharing', {method: 'PUT', headers: {'Content-Type': 'application/json'},` +
		` body: '{"share":true}'}).then((r) => (window.uicheckShare = r.status)); ''`)
	c.waitFor("the sharing turns on", `window.uicheckShare === 200`)
	c.openManage()
	c.inlineEdit()
	c.reorder(deck)

	profile := "/u/dev-tester"

	c.devSignIn("Other Tester", "/dev/sign-in?as=other&next="+url.QueryEscape(deck))
	c.expect(
		"the badge is in the page",
		c.count("#deck-own .own-owners") == 1,
		c.text(".deck-info"),
	)
	badge := c.text("#deck-own")
	c.expect(
		"another reader sees the owner, not the note or the tag",
		c.count("#deck-own .owner-chip") == 1 && strings.Contains(badge, "dev-tester") &&
			!strings.Contains(badge, "Owned by") && !strings.Contains(badge, "uicheck"),
		badge,
	)
	c.shot("owner-chip")

	c.open("/?q=" + url.QueryEscape("user:dev-tester"))
	n = c.text("#count")
	c.expect("another reader finds the shared deck with user:", strings.HasPrefix(n, "1 deck"), n)

	c.open(profile)
	got := c.text("main")
	c.expect("the profile lists the deck, not the note or the tag",
		strings.Contains(got, "1 deck") && !strings.Contains(got, "uicheck"), got)
	c.noSideScroll("profile page")
	c.shot("profile")

	for _, p := range []string{deck, profile} {
		c.tapTargets(p)
	}

	c.clearCookies()
}

// customFields adds a numeric detail and a text detail on the account page,
// sets them on the deck, and finds the deck by them.
func (c *checker) customFields(deck string) {
	c.open(deck)
	c.openManage()

	for _, f := range [][2]string{{"wins", "number"}, {"Shelf", "text"}} {
		c.typeInto("#own-new-detail", f[0])
		c.eval(
			`(() => { const s = document.querySelector('#own-manage select[aria-label="New detail kind"]'); s.value = '` + f[1] +
				`'; s.dispatchEvent(new Event('change', {bubbles: true})); return '' })()`,
		)
		c.eval(
			`[...document.querySelectorAll('#own-manage button')].find((b) => b.textContent.trim() === 'Add detail').click(); ''`,
		)
		c.waitFor("the detail "+f[0]+" shows",
			`[...document.querySelectorAll('#own-manage-body li')]`+
				`.some(li => li.textContent.includes('`+f[0]+`'))`)
		c.typeInto("#own-new-detail", "")
	}

	// The wide and the narrow runs share the server, so wins counts on
	// from the value of the run before.
	c.open(deck)

	start, _ := strconv.Atoi(c.eval(`document.getElementById('own-field-wins')?.value ?? ''`))
	for i := 1; i <= 2; i++ {
		want := strconv.Itoa(start + i)
		c.jsClick(`#own-fields button[aria-label="One more wins"]`)
		c.waitFor("the wins field is "+want,
			`document.getElementById('own-field-wins')?.value === '`+want+`'`)
	}
	c.typeInto("#own-field-shelf", "Shelf 2")
	// No change event: the box saves by itself after the typing stops, and the
	// save state shows at the end of the field.
	c.waitFor(
		"the shelf shows it saved",
		`document.querySelector('#own-fields li:has(#own-field-shelf) .own-state')?.dataset.state === 'saved'`,
	)
	c.eval(`document.getElementById('deck-own').scrollIntoView({block: 'center'}); ''`)
	c.viewShot("field-saved")
	c.open(deck)
	c.waitFor("the shelf keeps its value after a new load",
		`document.getElementById('own-field-shelf')?.value === 'Shelf 2'`)
	c.noSideScroll("deck page with fields")
	c.eval(`document.getElementById('deck-own').scrollIntoView({block: 'center'}); ''`)
	c.viewShot("deck-fields")

	c.open("/?q=" + url.QueryEscape(`my.wins>=2 my.shelf:shelf`))
	n := c.text("#count")
	c.expect("my. fields find the deck", strings.HasPrefix(n, "1 deck"), n)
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
// of it. The save icon in the corner of the box spins while a save is on
// its way, then shows the note as saved.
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
	c.expect("the spinner shows in the box while a save is on its way",
		c.eval(noteIconJS) == "saving in box: Saving…", c.eval(noteIconJS))
	c.viewShot("note-saving")

	c.waitFor("the note saves",
		`document.getElementById('own-note-status').textContent === 'Saved'`)
	c.expect("the saved icon shows in the box",
		c.eval(noteIconJS) == "saved in box: Saved", c.eval(noteIconJS))
	c.expect(
		"no note status shows outside the box",
		c.eval(
			`String(document.getElementById('own-note-status').getBoundingClientRect().width <= 1)`,
		) == "true",
		c.eval(`document.getElementById('own-note-status').className`),
	)
	c.expect("the box still has all the keys",
		c.eval(`document.getElementById('own-note').value`) == want,
		c.eval(`document.getElementById('own-note').value`))
	c.viewShot("note-saved")

	c.noteError()

	c.open(c.eval(`location.pathname`))
	c.expect("the server has the whole note",
		c.eval(`document.getElementById('own-note').value`) == want,
		c.eval(`document.getElementById('own-note').value`))
}

// noteError makes the next note save fail with a long note in the box. The
// error icon shows in the box with the answer as its label, and the count
// shows beside the icon, not on it. Then the box gets its saved text back.
func (c *checker) noteError() {
	c.eval(`(() => { window.realFetch = window.fetch; window.fetch = async (u, o) => ` +
		`o?.method === 'POST' && String(u).endsWith('/note') ` +
		`? new Response('A uicheck error.', {status: 500}) : window.realFetch(u, o); return '' })()`)
	c.eval(`(() => { const b = document.getElementById('own-note'); window.savedNote = b.value; ` +
		`b.value = 'x'.repeat(4800); b.dispatchEvent(new Event('input')); b.blur(); ` +
		`b.scrollIntoView({block: 'end'}); return '' })()`)
	c.waitFor("the note save fails",
		`document.getElementById('own-note-state').dataset.state === 'error'`)
	c.expect("the error icon shows in the box with the answer as its label",
		c.eval(noteIconJS) == "error in box: A uicheck error.", c.eval(noteIconJS))
	c.expect("the error icon has the answer as its hint",
		c.eval(`document.getElementById('own-note-state').dataset.tip`) == "A uicheck error.",
		c.eval(`document.getElementById('own-note-state').dataset.tip`))

	clear := c.eval(
		`(() => { const b = document.getElementById('own-note').getBoundingClientRect(); ` +
			`const n = document.getElementById('own-note-count'); const r = n.getBoundingClientRect(); ` +
			`const i = document.getElementById('own-note-state').getBoundingClientRect(); ` +
			`if (n.hidden) return 'count hidden'; ` +
			`if (r.left < b.left || r.right > b.right || r.bottom > b.bottom) return 'count outside the box'; ` +
			`return r.right <= i.left ? 'clear' : 'count ' + r.right + ' meets icon ' + i.left })()`,
	)
	c.expect("the count shows in the box beside the icon", clear == "clear", clear)
	c.viewShot("note-error")

	c.eval(
		`(() => { window.fetch = window.realFetch; const b = document.getElementById('own-note'); ` +
			`b.value = window.savedNote; b.dispatchEvent(new Event('input')); return '' })()`,
	)
}

// noteIconJS reports the shown save icon of the note as "<state> in box:
// <label>", or "<state> outside: <label>" when it is not inside the box. It
// measures the icon's frame, because the spinner turns inside it.
const noteIconJS = `(() => { const s = document.getElementById('own-note-state'); ` +
	`if (s.hidden) return 'hidden'; ` +
	`const b = document.getElementById('own-note').getBoundingClientRect(); ` +
	`const i = [...s.querySelectorAll('svg')].find(e => getComputedStyle(e).display !== 'none'); ` +
	`if (!i) return s.dataset.state + ' with no icon'; const r = s.getBoundingClientRect(); ` +
	`const inside = r.width > 0 && r.left >= b.left && r.right <= b.right && r.top >= b.top && r.bottom <= b.bottom; ` +
	`return s.dataset.state + (inside ? ' in box: ' : ' outside: ') + ` +
	`document.getElementById('own-note-status').textContent })()`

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

// answerMe sets the answer of the guard to /api/me of login, and to the
// settings that a page of a signed-in reader saves there.
func (c *checker) answerMe(s stub) {
	if c.guard == nil {
		return
	}

	c.guard.mu.Lock()
	c.guard.stubs[meURL] = s
	c.guard.stubs[settingsURL] = stub{status: 204}
	c.guard.mu.Unlock()
}

// forgetMe removes the answer of the guard to /api/me of login. A page of
// a signed-out reader must not ask it, so the guard blocks it again.
func (c *checker) forgetMe() {
	if c.guard == nil {
		return
	}

	c.guard.mu.Lock()
	delete(c.guard.stubs, meURL)
	delete(c.guard.stubs, settingsURL)
	c.guard.mu.Unlock()
}

// inlineEdit opens the inline rename and the delete question of the first
// tag on the account page, and closes them. No browser dialog asks.
func (c *checker) inlineEdit() {
	c.jsClick(`.tag-edit button[aria-label^="Rename"]`)
	c.waitFor("the inline rename opens with the tag name",
		`(() => { const i = document.querySelector('.tag-edit .row-rename input');`+
			` return !!i && i.offsetParent !== null && i.value !== '' })()`)
	c.shot("manage-rename")
	c.eval(`(() => { document.querySelector('.tag-edit .row-rename input').dispatchEvent(` +
		`new KeyboardEvent('keydown', {key: 'Escape', bubbles: true})); return '' })()`)
	c.waitFor("Escape closes the rename",
		`document.querySelector('.tag-edit .row-rename').offsetParent === null`)

	c.jsClick(`.tag-edit button[aria-label^="Delete"]`)
	c.waitFor("the delete question shows at the top of the tags",
		`document.querySelector('.own-manage-body .row-confirm').offsetParent !== null`)
	c.shot("manage-delete")
	c.jsClick(`.own-manage-body .row-confirm button:last-child`)
	c.waitFor("Cancel closes the question",
		`document.querySelector('.own-manage-body .row-confirm').offsetParent === null`)
}

// openManage opens the tags and details dialog of the deck page.
func (c *checker) openManage() {
	c.jsClick(`[data-mk-open="own-manage"]`)
	c.waitFor("the tags and details dialog opens", `document.getElementById('own-manage').open`)
}

// reorder moves a detail with the arrow keys on its grip in the open dialog,
// and checks that the focus stays on the grip, the dialog and the deck page
// show the new order, and the order stays after a new load.
func (c *checker) reorder(deck string) {
	gaps := c.eval(`(() => [...document.querySelectorAll('#own-manage-body > section')].map((s) => {
		const h = s.querySelector('h3').getBoundingClientRect();
		const next = [...s.children].slice(1).find((e) => e.getBoundingClientRect().height > 0);
		return Math.round(next.getBoundingClientRect().top - h.bottom);
	}).join())()`)
	c.expect(
		"each section of the dialog has the same space under its heading",
		// Two sections: the tags and the details.
		strings.Count(gaps, ",") == 1 &&
			allSame(strings.Split(gaps, ",")),
		gaps,
	)

	const keys = `[...document.querySelectorAll('[data-reorder][aria-label="Your details"] > [data-key]')]` +
		`.map((li) => li.dataset.key).filter((k) => !k.includes('location') && !k.startsWith('builtin:')).join()`

	before := c.eval(keys)
	c.expect("the dialog has two details to move", strings.Count(before, ",") == 1, before)

	c.eval(
		`document.querySelector('[data-reorder][aria-label="Your details"] > [data-key]:not([data-key="location"]):not([data-key^="builtin:"]) .grip').focus(); ''`,
	)
	c.eval(`document.activeElement.dispatchEvent(new KeyboardEvent('keydown',` +
		` {key: 'ArrowDown', bubbles: true, cancelable: true})); ''`)
	c.waitFor("the dialog shows the detail moved down, and the focus is on its grip",
		`(() => { const k = `+keys+`; const a = document.activeElement;`+
			` return k !== '`+before+`' && a.classList.contains('grip') &&`+
			` a.closest('[data-key]').dataset.key === k.split(',')[1] })()`)
	c.shot("manage-reorder")

	after := c.eval(keys)

	c.open(deck)
	c.openManage()
	c.expect("the new order stays after a new load", c.eval(keys) == after, c.eval(keys))

	// Put it back, so the checks after this one see the default order.
	c.eval(
		`document.querySelector('[data-reorder][aria-label="Your details"] > [data-key]:last-child .grip').focus(); ''`,
	)
	c.eval(`document.activeElement.dispatchEvent(new KeyboardEvent('keydown',` +
		` {key: 'ArrowUp', bubbles: true, cancelable: true})); ''`)
	c.waitFor("the detail moves back", keys+` === '`+before+`'`)
}

// allSame reports whether all the strings are the same.
func allSame(s []string) bool {
	for _, x := range s {
		if x != s[0] {
			return false
		}
	}

	return true
}

// settingsType opens the Display dialog of a signed-in reader and reports the
// type of its rows: the text size and weight of each switch and choice, the
// legends and the indent of a row under its legend.
func (c *checker) settingsType(width int64) {
	if width > 0 {
		c.must(chromedp.Run(c.ctx, emulation.SetDeviceMetricsOverride(width, c.w.h, 2, true)))
		c.open(c.firstDeckPath())
	}

	c.jsClick("#view-btn")
	c.waitFor("the display dialog has the switches of the reader",
		`document.querySelectorAll('#view-menu input[data-pref]').length === 4`)

	got := c.eval(`(() => {
		const dlg = document.getElementById('view-menu');
		const s = (e) => { const k = getComputedStyle(e); return k.fontSize + '/' + k.fontWeight + '/' + Math.round(e.getBoundingClientRect().height); };
		const rows = [...dlg.querySelectorAll('input[data-token], input[data-pref]')].map((i) => i.closest('label'));
		const kinds = new Set(rows.map((l) => getComputedStyle(l).fontSize + '/' + getComputedStyle(l).fontWeight));
		const legends = [...dlg.querySelectorAll('legend')].map((l) => getComputedStyle(l).fontSize + '/' + getComputedStyle(l).fontWeight);
		const fs = dlg.querySelector('input[data-pref]').closest('fieldset');
		const lg = fs.querySelector('legend').getBoundingClientRect().left;
		const indent = Math.round(rows.find((l) => fs.contains(l)).getBoundingClientRect().left - lg);
		const sw = dlg.querySelector('input[data-pref]'); const ck = dlg.querySelector('input[data-token]');
		return JSON.stringify({rowTypes: [...kinds], legends: [...new Set(legends)], indent,
			choice: s(rows[0]), pref: s(rows.at(-1)),
			prefW: Math.round(sw.getBoundingClientRect().width), swW: Math.round(ck.getBoundingClientRect().width)});
	})()`)
	at := strconv.Itoa(int(cmp.Or(width, int64(c.w.w))))
	// A switch and a choice have the same text (1rem, regular) in a 44px row, a
	// legend is 1rem and bold, and a row sits 0.75rem under its legend. The
	// classes of mklv-ui give them, and the site adds no size or weight.
	c.expect(
		"the display dialog has one type for its switches and choices at "+at+"px",
		strings.Contains(got, `"rowTypes":["16px/400"]`) &&
			strings.Contains(got, `"legends":["16px/600"]`) &&
			strings.Contains(got, `"indent":12`) &&
			strings.Contains(got, `"choice":"16px/400/44"`) &&
			strings.Contains(got, `"pref":"16px/400/44"`) &&
			strings.Contains(got, `"swW":18`) &&
			strings.Contains(got, `"prefW":40`),
		got,
	)

	// The body of the dialog is the scroller, not the dialog: a row wider than the
	// body would scroll it sideways.
	side := c.eval(
		`(() => { const b = document.querySelector('#view-menu .view-menu-body'); return b.scrollWidth + ' of ' + b.clientWidth; })()`,
	)
	c.expect(
		"the display dialog body has no sideways scroll at "+at+"px",
		func() bool {
			var sw, cw int

			_, err := fmt.Sscanf(side, "%d of %d", &sw, &cw)

			return err == nil && cw > 0 && sw <= cw+1
		}(),
		side,
	)
	c.viewShot(fmt.Sprintf("display-signed-in-%d", width))
	c.eval(`document.getElementById('view-menu').close(); ''`)
}
