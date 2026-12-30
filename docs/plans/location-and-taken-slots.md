# Location as a detail, and the taken slots

Design note for T-66 (location is an ordinary editable detail with hidden
structure) and the server part of T-68 (taken slots of a box). The extension
and the layout editor are not part of this repo.

## What a copy holds today

`deck_copies` has, for each copy of a person: the copy ID (the code hash, or
`deck:<deck ID>`), the hash, the deck ID, the slot (text such as `C123`), the
status (pending, owned, claimed, invalid, error, clone), a `clone` flag, and a
history of (time, slot, status) rows. There is **no link from a clone to its
main copy**: the only link is the same deck ID. The site does not know the box
layout: a slot is opaque text.

## Part 1: Location as a detail (T-66)

Decisions of the user: the Location is an ordinary text detail that the person
can edit. Its text is the slot of the main copy. Each clone has its own,
separate field. The extension's copies are the source, and a manual edit wins
until the copy changes.

**Fields.** The deck has these location fields, all text:

- `location`, labeled with the Location name of the person: the slots of the
  copies that are not clones, in slot order, joined by ", " (one copy in the
  usual case).
- `location_clone_1`, labeled `<label> (clone 1)`: the slot of the first clone.
- `location_clone_2`, labeled `<label> (clone 2)`, and so on.

A clone is a copy with the `clone` flag and a slot, on the deck. Clones are
numbered by the time that the site first saw the copy (`deck_copies.created_at`),
then by copy ID, so a clone keeps its number when it moves or when its history
is trimmed to the newest 50 rows. A delete of a clone shifts the numbers of the
clones after it. A deck with no clone has one field only. The keys
are reserved: a person cannot name a detail `location` or `location_clone_N`
(`ErrFieldLocation`). The search reads them as `my.location` and
`my.location_clone_1`. `my.location.status` stays the status of a copy.

**Manual text.** A person edits the text of a location field like any detail.
The store keeps it in `location_texts` (user, deck, owner, text, **base**). The
owner is `location` for the main field and the ID of the copy for a clone, so
the text stays with its copy when the numbers shift; the delete of a copy
removes its text (the export shows the copy ID in `field`).
The base is the derived text at the time of the edit. The rule: *the manual
text wins while the derived text is still the base*. When the copy changes (a
new slot, a delete, a clone that appears), the derived text is not the base any
more, the manual text is ignored, and the derived text shows. An empty text
removes the manual text. A deck without a copy has the derived text "", so a
manual text there stays until a copy gets a slot.

**Shown.** The "Show location" switch of the dialog shows the location fields
as text boxes at the top of the details of the deck page, and as rows on the
tile. They are no longer a separate chip list, and the status is no longer on
the page (the search has it: `my.location.status`).

**Search.** `my.location`, and `my.location_clone_N`, match the text that the
person sees (the manual text, or the derived text): `=` is the text, `:` is
the start of the text (a box such as `B2`, a column such as `B`), an empty
value is any text, and `!=` is the complement of `=` (see AGENTS.md).

## Part 2: taken slots (T-68, server part)

The extension asks which positions of a box are taken, without the site
reading all the copies on each visit, and without the site knowing the layout.

**Input.** The copy `PUT` has two new optional fields, `box` (text, at most 16
characters) and `pos` (a whole number, 0 to 99,999), that the extension
computes with the layout v2 rule (slot = prefix + primary + secondary +
zero-padded position + suffix). The site stores them and trusts them. A copy
without them, or without a slot, is **not tracked**: old copies stay as they
are.

**Table.** `taken_ranges` (user, box, lo, hi): disjoint, sorted ranges of
taken positions, inclusive, with a gap between two ranges (`[0,14]` and
`[16,59]` leave 15 free). The copy write updates it in the same transaction,
under the row lock of the person (the account row that every write takes), so
two writes of one person do not mix:

- **save**: if the copy had a tracked (box, pos), release it, then take the
  new one. Take = add the position, joining the ranges next to it. Release =
  remove the position, splitting its range, unless another tracked copy of the
  person is still on the position (two copies can share a position).
- **delete**: release the position of the copy.
- **slot cleared**, or `box`, `pos` not sent: release, and the copy is not tracked.

**Limits.** At most 500 boxes for a person and 1,000 ranges in a box. A
position that would pass a limit is not tracked: the copy is saved, with no box
and no position, so the table never grows past the limits and the copy never
fails because of it. The memory of a person is bounded: 500 × 1,000 ranges.

A rebuild never drops a position: the input is bounded (at most `MaxCopies`
copies, each with a position up to 99,999), so a rebuild can hold more than
1,000 ranges in a box, for example after deletes split a range past the limit.
The limits apply to the incremental takes only.

**Routes** (extension token, no CORS, like the other `/api/amasser` routes):

- `GET /api/amasser/taken` answers `{"boxes": {"A1": [[0,14],[16,59]]}}` (boxes
  with no taken position are left out).
- `POST /api/amasser/taken/rebuild` rebuilds the table of the person from
  their tracked copies, for a repair. It answers the same body as the GET.

**Migration.** Additive and safe on live data: nullable `box` and `pos` on
`deck_copies` (with a check that both or none are set), and the new tables
`taken_ranges` and `location_texts`. Old rows have no box, so they are not
tracked. The deploy of the schema comes before the deploy of the code.

**Runbook: a rollback.** Older code does not know `box` and `pos`, so while it
runs, copy writes and deletes do not keep `taken_ranges` and the ranges can go
stale. After a rollback, and again after the roll-forward, call `POST
/api/amasser/taken/rebuild` (the extension does it for the person, or the
person with the token). `location_texts` needs no repair: it is read with the
copies each time.

**Runbook: a destructive schema plan.** The deploy guard refuses a plan that
drops a table, a schema or a column, so it stops the whole deploy, also the
additive changes in the same plan. Run `mage db:diff`, apply the plan by hand
with `mage db:apply`, and start the workflow again. The schema of this feature
(`box`, `pos`, `taken_ranges`, `location_texts`) was applied this way on
2026-12-30, together with the drop of `accounts.view`.
