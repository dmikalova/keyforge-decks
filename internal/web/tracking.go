package web

import (
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The paths of the deck tracking pages.
const (
	// AccountPath is the old settings page of the deck data of a person.
	// It moves to AccountURL.
	AccountPath = "/account"
	// AccountURL is the account page of keyforge.cards, which has the
	// deck data settings.
	AccountURL = "https://keyforge.cards/account"
	// ShareLine says what the sharing toggle shares.
	ShareLine = "Shares your claimed decks, not notes or tags."
)

// The limits of the deck data that the pages show. They are the limits of
// the tracking store (tracking.MaxNote, tracking.MaxTagLen,
// tracking.MaxFieldText and the field name rule of deckindex).
const (
	MaxNote      = 5000
	MaxTagLen    = 32
	MaxFieldText = 32
	MaxFieldName = 32
)

// FieldView is a custom field of the reader and its value on a deck. Name
// is the search key, and Label the name as the reader wrote it.
type FieldView struct {
	Name  string
	Label string
	// Number is true for a number field, false for a text field.
	Number bool
	// Location is true for a location field (Location, or one of a clone):
	// the reader hides it with the Location switch and not the Details one.
	Location bool
	// Value is the value, or "" for a deck without one.
	Value string
}

// FieldCount is a custom field of a person with its number of decks.
type FieldCount struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Number bool   `json:"number"`
	Decks  int    `json:"decks"`
}

// Prefs are the built-in fields of the deck page that the reader shows, and
// the name of the Location field.
type Prefs struct {
	Mine, Notes, Tags, Details, Record, Location bool
	LocationLabel                                string
	RecordLabel                                  string
}

// SyncView is the sync settings of the reader with Master Vault: what a sync
// does when the two differ (`keep`, `mv` or `kfc`), and whether the notes sync.
type SyncView struct {
	ConflictMode string
	SyncNotes    bool
}

// SyncMode is a choice of the conflict setting, with the words that explain it.
type SyncMode struct {
	Value, Label, Help string
}

// SyncModes are the conflict settings, in the order of the dialog.
var SyncModes = []SyncMode{
	{
		"keep",
		"Keep both",
		"Nothing is overwritten. A side that has nothing gets the value of the other. " +
			"If both have a different value, both stay as they are and the extension tells you.",
	},
	{
		"mv",
		"Master Vault wins",
		"What Master Vault has replaces what is here, also when Master Vault has nothing.",
	},
	{
		"kfc",
		"keyforge.cards wins",
		"What is here is written to Master Vault. Master Vault only fills what is blank here.",
	},
}

// SyncNotesHelp says what the notes switch costs.
const SyncNotesHelp = "Off by default. Master Vault gives a note only on the page of a deck, " +
	"so the extension makes one Master Vault request for each deck."

// RecordView is the casual record of the reader on a deck, as Master Vault
// gave it. It is shown, not edited.
type RecordView struct {
	Wins, Losses, Total int
	// Source is where the numbers came from: mv.
	Source string
}

// SourceLabel is the name of the source of the record.
func (r RecordView) SourceLabel() string {
	if r.Source == "mv" {
		return "MV"
	}

	return r.Source
}

// Text is the record in a line: 5 wins, 3 losses, 8 games (MV).
func (r RecordView) Text() string {
	return count(r.Wins, "win", "wins") + ", " + count(r.Losses, "loss", "losses") + ", " +
		count(r.Total, "game", "games") + " (" + r.SourceLabel() + ")"
}

func count(n int, one, many string) string { return strconv.Itoa(n) + " " + plural(n, one, many) }

// ShownFields returns the fields that the reader shows: the location fields
// while the Location switch is on, the other details while the Details one is.
func (v OwnView) ShownFields() []FieldView {
	var out []FieldView

	for _, f := range v.Fields {
		if (f.Location && v.Prefs.Location) || (!f.Location && v.Prefs.Details) {
			out = append(out, f)
		}
	}

	return out
}

// CustomFields returns the details that the reader made, without the
// location fields.
func (v OwnView) CustomFields() []FieldView {
	var out []FieldView

	for _, f := range v.Fields {
		if !f.Location {
			out = append(out, f)
		}
	}

	return out
}

// ManageFields returns the rows of the list of details in the dialog, in the
// order of the reader: the details and the built-in Location field, without
// the field of each clone (the clones differ from deck to deck).
func (v OwnView) ManageFields() []FieldView {
	var out []FieldView

	for _, f := range v.Fields {
		if !f.Location || f.Name == "location" {
			out = append(out, f)
		}
	}

	return out
}

// OwnView is the part of a deck page for the deck data of the person who
// reads it: the Mine chip, the tag chips and the note. It also has the owner
// badge, which every reader sees.
type OwnView struct {
	// Prefs are the built-in fields that the reader shows.
	Prefs Prefs

	DeckID string
	// User is true for a signed-in reader.
	User bool
	// UserID is the ID of the signed-in reader. The note script keys its
	// local draft with it, so a draft never goes to another account.
	UserID string
	Mine   bool
	Note   string
	// Tags are the tags of the reader on the deck.
	Tags []string
	// AllTags are all the tags of the reader, by name.
	AllTags []string
	// Fields are the custom fields of the reader with their values on the
	// deck, by name.
	Fields []FieldView
	// FieldOrder is the keys of the details in the order of the reader.
	FieldOrder []string
	// FieldErr is the error of the last field change.
	FieldErr string
	// FieldErrName is the key of the detail that FieldErr is about.
	FieldErrName string
	// Sync are the sync settings of the reader with Master Vault.
	Sync SyncView
	// Record is the casual record of the reader on the deck, or nil.
	Record *RecordView
	// ManageErr is the error of the last change in the tags and fields
	// dialog, and ManageSaved its result.
	ManageErr   string
	ManageSaved string
	Owners      []OwnerView
	// MoreOwners is the number of the owners that the badge does not name.
	MoreOwners int
	// Err is the error of the last change.
	Err string
}

// TagChip is one tag of the reader on a deck page: on for a tag of the
// deck.
type TagChip struct {
	Name string
	On   bool
}

// TagChips returns a chip for each tag of the reader, by name in the case
// that the reader typed. A tag of the deck that the list of all tags does not
// have yet shows too. Two names that differ only by case are one tag.
func (v OwnView) TagChips() []TagChip {
	on := map[string]bool{}
	label := map[string]string{}

	// The tags of the reader come in the order that the reader gave (AllTags).
	var keys []string

	add := func(t string) {
		k := strings.ToLower(t)
		if _, ok := label[k]; !ok {
			keys = append(keys, k)
		}

		label[k] = t
	}

	for _, t := range v.AllTags {
		add(t)
	}

	for _, t := range v.Tags {
		on[strings.ToLower(t)] = true
		add(t)
	}

	out := make([]TagChip, 0, len(keys))
	for _, k := range keys {
		out = append(out, TagChip{Name: label[k], On: on[k]})
	}

	return out
}

// Show reports whether the deck page has the deck data column: for a
// signed-in reader, or for a deck with owners.
func (v OwnView) Show() bool { return v.User || len(v.Owners) > 0 }

// OwnerView is one owner in the badge of a deck page.
type OwnerView struct {
	Name string
	URL  string
	// AvatarURL and AvatarStyle show the avatar of the person: the card
	// image and the crop. Without them the chip shows a person icon.
	AvatarURL   string
	AvatarStyle string
}

// ProfileURL returns the public page of the decks of a person: the user
// name, or the user ID for the own page of a person without a user name.
func ProfileURL(key string) string { return "/u/" + url.PathEscape(key) }

// SignedIn reports whether the reader is signed in.
func (v OwnView) SignedIn() bool { return v.User }

// action returns the Datastar post of one change of the chips.
func (v OwnView) action(op string, params ...string) string {
	q := url.Values{"op": {op}}
	for i := 0; i+1 < len(params); i += 2 {
		q.Set(params[i], params[i+1])
	}

	return "@post('/d/" + v.DeckID + "/own?" + q.Encode() + "')"
}

// noteURL is the URL that decks.js posts the note to.
func (v OwnView) noteURL() string { return NoteURL(v.DeckID) }

// NoteURL returns the URL that saves the note of the reader on a deck.
func NoteURL(deckID string) string { return "/d/" + deckID + "/note" }

// tagSearch returns the search of the decks with a tag.
func tagSearch(tag string) string { return SearchURL("my.tag:" + tag) }

// TagCount is one tag of a person with its number of decks.
type TagCount struct {
	Name  string `json:"name"`
	Decks int    `json:"decks"`
}

// ProfileView is the page of the decks of a person: the search of their
// decks, under their user name.
type ProfileView struct {
	Chrome

	// Key is the path part of the page: the user name, or the user ID.
	Key      string
	Username string
	// Self is true when the person reads their own page.
	Self  bool
	Share bool
	// Query is the search of the page, which the search bar shows.
	Query   string
	Total   int
	Results Results
}

// Heading is the h1 of a profile page.
func (v ProfileView) Heading() string {
	if v.Username == "" {
		return "Claimed decks"
	}

	return v.Username + "'s decks"
}

// Intro is the count line under the h1.
func (v ProfileView) Intro() string {
	return commas(v.Total) + " " + plural(v.Total, "deck", "decks") + ", newest first."
}

// Meta is the head of a profile page. It is public, but it is the page of
// a person, so search engines skip it.
func (v ProfileView) Meta() Meta {
	return Meta{
		Title:       v.Heading() + " · " + siteTitle,
		Description: "The KeyForge decks that a player claimed.",
		Canonical:   Canonical(ProfileURL(v.Key), nil),
		NoIndex:     true,
	}
}

// renameTo is the script value of the new name of an item that the reader
// renames inline: the rowTo signal.
const renameTo = "encodeURIComponent($rowTo)"

// itemEdit is the inline rename and delete of a tag or a detail. Edit
// shows a name field with Save and Cancel, and Delete shows the question
// with Delete and Cancel, in the place of the item. No browser dialog asks.
type itemEdit struct {
	// Key is unique on the page, such as "tag:combo".
	Key string
	// Name is the name of the item now, and What its kind and name, such
	// as "tag combo".
	Name, What string
	// Rename posts the rowTo signal as the new name. Delete posts the
	// delete. Question asks before the delete.
	Rename, Delete, Question string
	// Kind is the kind of a detail ("text" or "number"), which its edit can
	// change. It is empty for a tag.
	Kind string
}

func (e itemEdit) key() string { return jsString(e.Key) }

// InputID is the id of the name field of the rename.
func (e itemEdit) InputID() string { return "row-to-" + e.Key }

func (e itemEdit) idle() string {
	return "$rowEdit !== " + e.key() + " && $rowDel !== " + e.key()
}

func (e itemEdit) editing() string { return "$rowEdit === " + e.key() }

func (e itemEdit) deleting() string { return "$rowDel === " + e.key() }

// startEdit opens the rename with the name in the field, and focuses it.
func (e itemEdit) startEdit() string {
	return "$rowDel = ''; $rowTo = " + jsString(
		e.Name,
	) + "; $rowKind = " + jsString(
		e.Kind,
	) + "; $rowEdit = " + e.key() +
		"; setTimeout(() => document.getElementById(" + jsString(
		e.InputID(),
	) + ")?.select())"
}

func (e itemEdit) startDelete() string { return "$rowEdit = ''; $rowDel = " + e.key() }

// save posts the rename if the name changed, and closes it.
func (e itemEdit) save() string {
	return "($rowEdit = '', $rowTo.trim() !== '' && ($rowTo !== " + jsString(
		e.Name,
	) + e.kindChanged() +
		") && " + e.Rename + ")"
}

func (e itemEdit) del() string { return "($rowDel = '', " + e.Delete + ")" }

// keys saves on Enter and closes on Escape.
func (e itemEdit) keys() string {
	return "evt.key === 'Enter' && (evt.preventDefault(), " + e.save() + "); " +
		"evt.key === 'Escape' && ($rowEdit = '')"
}

// rowSignals are the signals of the inline rename and delete.
const rowSignals = "rowEdit: '', rowDel: '', rowTo: '', rowKind: 'text'"

// tagEdit is the inline edit of a tag, without its change URLs.
func tagEdit(tag string) itemEdit {
	return itemEdit{
		Key: "tag:" + tag, Name: tag, What: "tag " + tag,
		Question: "Remove " + tag + " from all its decks?",
	}
}

// fieldEdit is the inline edit of a detail, with the URL of a change.
func fieldEdit(base, key, label string) itemEdit {
	return itemEdit{
		Key: "detail:" + key, Name: label, What: "detail " + label,
		Rename: renameFieldAction(base, key), Delete: deleteFieldAction(base, key),
		Question: "Delete " + label + " and its values on all decks?",
	}
}

// FieldURL returns the URL that sets a custom field of the reader on a deck.
func FieldURL(deckID string) string { return "/d/" + deckID + "/field" }

// setField returns the Datastar post that keeps the value of the input of
// a field on change.
func (v OwnView) setField(name string) string {
	return "@post('" + FieldURL(v.DeckID) + "?name=" + url.QueryEscape(name) +
		"&value=' + encodeURIComponent(el.value))"
}

// addField returns the Datastar post that adds n to a number field.
func (v OwnView) addField(name string, n int) string {
	return "@post('" + FieldURL(v.DeckID) + "?name=" + url.QueryEscape(name) +
		"&add=" + strconv.Itoa(n) + "')"
}

// fieldInputID is the ID of the input of a field on a deck page.
func fieldInputID(name string) string { return "own-field-" + name }

// fieldSearch returns the search of the decks with a value of a field.
func fieldSearch(key string) string { return SearchURL(MyField(key) + ":") }

// MyField returns the search field of a custom field key: my.<key>.
func MyField(key string) string { return "my." + key }

// jsString returns s as a JavaScript string literal.
func jsString(s string) string {
	b, _ := json.Marshal(s)

	return string(b)
}

// renameFieldAction posts the new name of a field to base, the URL of a
// change with its "?".
func renameFieldAction(base, key string) string {
	return "@post('" + base + "op=renamefield&field=" + url.QueryEscape(
		key,
	) + "&to=' + " + renameTo + ")"
}

// deleteFieldAction deletes a field and its values.
func deleteFieldAction(base, key string) string {
	return "@post('" + base + "op=delfield&field=" + url.QueryEscape(key) + "')"
}

// manageBase is the URL of a change in the tags and fields dialog of a
// deck page, with its "?".
func (v OwnView) manageBase() string { return "/d/" + v.DeckID + "/manage?" }

// manageAction posts a change of the dialog: "tag" adds the tag of the new
// tag box to the deck.
func (v OwnView) manageAction(op string) string {
	return "@post('" + v.manageBase() + "op=" + op + "')"
}

// tagEdit is the inline edit of a tag in the dialog.
func (v OwnView) tagEdit(tag string) itemEdit {
	e := tagEdit(tag)
	e.Rename = "@post('" + v.manageBase() + "op=rename&tag=" + url.QueryEscape(
		tag,
	) + "&to=' + " + renameTo + ")"
	e.Delete = "@post('" + v.manageBase() + "op=deltag&tag=" + url.QueryEscape(tag) + "')"

	return e
}

// fieldEdit is the inline edit of a detail in the dialog.
func (v OwnView) fieldEdit(key, label string) itemEdit {
	return fieldEdit(v.manageBase(), key, label)
}

// addFieldAction adds the field of the name and kind inputs.
func (v OwnView) addFieldAction() string {
	return "$fieldName.trim() !== '' && @post('" + v.manageBase() +
		"op=addfield&field=' + encodeURIComponent($fieldName) + '&kind=' + $fieldKind)"
}

// prefSwitchAction shows or hides a built-in field of the deck page, as the
// switch says.
func (v OwnView) prefSwitchAction(name string) string {
	return "@post('" + v.manageBase() + "op=pref&name=" + name + "&show=' + (evt.target.checked ? 1 : 0) + '')"
}

// syncModeAction sets the conflict setting from the select.
func (v OwnView) syncModeAction() string {
	return "@post('" + v.manageBase() + "op=syncmode&to=' + encodeURIComponent(evt.target.value) + '')"
}

// syncNotesAction turns the sync of the MV notes on or off, as the switch says.
func (v OwnView) syncNotesAction() string {
	return "@post('" + v.manageBase() + "op=syncnotes&show=' + (evt.target.checked ? 1 : 0) + '')"
}

// ShowRecord reports whether the record shows: the switch of the win rate is
// on and the deck has a record.
func (v OwnView) ShowRecord() bool { return v.Prefs.Record && v.Record != nil }

// MaxLocationLabel is the most characters of the name of the Location field.
const MaxLocationLabel = 32

// tagKey is the key of a tag in a list order.
func tagKey(name string) string { return strings.ToLower(name) }

// orderAction posts the new order of a list after decks.js moved an item:
// the keys are in the detail of the reorder event, one for each line.
func (v OwnView) orderAction(kind string) string {
	return "@post('" + v.manageBase() + "op=order&kind=" + kind +
		"&keys=' + encodeURIComponent(evt.detail.keys.join('\\n')) + '')"
}

// DetailRow is a row of the list of details in the dialog: a detail that the
// reader made, or a built-in one (the Location field and the win rate).
type DetailRow struct {
	// Key is the key of the row in the order of the list. A built-in row has
	// a key that no detail name can have.
	Key string
	// Name is the search key of a detail, and Label its name.
	Name, Label string
	// Number is the kind of the detail.
	Number bool
	// Builtin is "location" or "record" for a built-in row, and "" for a
	// detail of the reader. On is true while the reader shows the built-in one.
	Builtin string
	On      bool
}

// CanRename reports whether the row has an edit: a detail has its name and
// kind, and the Location field has its name. The win rate has neither.
func (r DetailRow) CanRename() bool { return true }

// recordKey is the key of the win rate row in the order of the details. A
// detail name never has a colon.
const recordKey = "builtin:record"

// DetailRows returns the rows of the list of details in the dialog: the
// details of the reader and the two built-in ones, in the order of the reader.
// The built-in rows are first until the reader moves them.
func (v OwnView) DetailRows() []DetailRow {
	label := v.Prefs.LocationLabel
	if label == "" {
		label = "Location"
	}

	record := v.Prefs.RecordLabel
	if record == "" {
		record = "Win rate"
	}

	rows := []DetailRow{
		{
			Key:     "location",
			Name:    "location",
			Label:   label,
			Builtin: "location",
			On:      v.Prefs.Location,
		},
		{
			Key:     recordKey,
			Name:    "record",
			Label:   record,
			Number:  true,
			Builtin: "record",
			On:      v.Prefs.Record,
		},
	}

	for _, f := range v.CustomFields() {
		rows = append(rows, DetailRow{Key: f.Name, Name: f.Name, Label: f.Label, Number: f.Number})
	}

	if len(v.FieldOrder) == 0 {
		return rows
	}

	order := slices.Clone(v.FieldOrder)

	for _, k := range []string{recordKey, "location"} {
		if !slices.Contains(order, k) {
			order = slices.Insert(order, 0, k)
		}
	}

	rank := func(r DetailRow) int {
		if i := slices.Index(order, r.Key); i >= 0 {
			return i
		}

		return len(order)
	}

	slices.SortStableFunc(rows, func(a, b DetailRow) int { return rank(a) - rank(b) })

	return rows
}

// eyeLabel is the label of the eye button of a built-in row.
func eyeLabel(r DetailRow) string {
	if r.On {
		return "Hide " + r.Label + " on the deck page"
	}

	return "Show " + r.Label + " on the deck page"
}

// prefToggle shows or hides a built-in field: the eye button of its row.
func (v OwnView) prefToggle(name string, show bool) string {
	n := "0"
	if show {
		n = "1"
	}

	return "@post('" + v.manageBase() + "op=pref&name=" + name + "&show=" + n + "')"
}

// detailEdit is the inline edit of a row of the details: the name and the
// kind of a detail, or the name of the Location field.
func (v OwnView) detailEdit(r DetailRow) itemEdit {
	if r.Builtin == "" {
		e := v.fieldEdit(r.Name, r.Label)
		e.Kind = kindValue(r.Number)
		e.Rename = "@post('" + v.manageBase() + "op=editfield&field=" + url.QueryEscape(r.Name) +
			"&to=' + " + renameTo + " + '&kind=' + $rowKind)"

		return e
	}

	e := itemEdit{Key: "builtin:" + r.Builtin, Name: r.Label, What: "detail " + r.Label}
	if r.Builtin == "location" {
		e.Rename = "@post('" + v.manageBase() + "op=locationlabel&to=' + " + renameTo + ")"
	}
	if r.Builtin == "record" {
		e.Rename = "@post('" + v.manageBase() + "op=recordlabel&to=' + " + renameTo + ")"
	}

	return e
}

// kindValue is the value of the kind select of a detail.
func kindValue(number bool) string {
	if number {
		return "number"
	}

	return "text"
}

// kindChanged is the part of the save condition for a changed kind.
func (e itemEdit) kindChanged() string {
	if e.Kind == "" {
		return ""
	}

	return " || $rowKind !== " + jsString(e.Kind)
}

// tagToggle posts the state that decks.js sends in the toggle event of a tag
// chip: the tag on the deck, or off it.
func (v OwnView) tagToggle(name string) string {
	return "evt.detail.on ? " + v.action(
		"pick",
		"tag",
		name,
	) + " : " + v.action(
		"untag",
		"tag",
		name,
	)
}

// tagTitle is the title of a tag chip on a deck.
func tagTitle(name string, on bool) string {
	if on {
		return "Remove the tag " + name + " from this deck"
	}

	return "Add the tag " + name + " to this deck"
}

// mineAction returns the Datastar post that flips the mark of the deck.
func (v OwnView) mineAction() string {
	if v.Mine {
		return v.action("unmark")
	}

	return v.action("mark")
}

// mineHint is the tooltip of the Mine button of a deck page: the error of the
// last change, or what a click does.
func (v OwnView) mineHint() string {
	if v.Err != "" {
		return v.Err
	}

	return mineTitle(v.Mine)
}

// mineTitle is the tooltip of the Mine button of a title bar.
func mineTitle(mine bool) string {
	if mine {
		return "Yours: click to remove this deck from your decks"
	}

	return "Click to mark this deck as yours"
}

// builtinKind is the kind that the edit of a built-in detail shows in its
// kind box: the kind does not change.
func builtinKind(builtin string) string {
	if builtin == "record" {
		return "Win rate"
	}

	return "Location"
}
