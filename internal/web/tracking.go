package web

import (
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
)

// The paths of the deck tracking pages.
const (
	// AccountPath is the settings page of the deck data of a person.
	AccountPath = "/account"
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

// OwnView is the part of a deck page for the deck data of the person who
// reads it: the Mine chip, the tag chips and the note. It also has the owner
// badge, which every reader sees.
type OwnView struct {
	DeckID string
	// User is true for a signed-in reader.
	User bool
	Mine bool
	Note string
	// Tags are the tags of the reader on the deck.
	Tags []string
	// AllTags are all the tags of the reader, by name.
	AllTags []string
	// Fields are the custom fields of the reader with their values on the
	// deck, by name.
	Fields []FieldView
	// FieldErr is the error of the last field change.
	FieldErr string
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

// TagChips returns a chip for each tag of the reader, by name. A tag of the
// deck that the list of all tags does not have yet shows too.
func (v OwnView) TagChips() []TagChip {
	names := slices.Clone(v.AllTags)
	for _, t := range v.Tags {
		if !slices.Contains(names, t) {
			names = append(names, t)
		}
	}

	slices.Sort(names)

	out := make([]TagChip, 0, len(names))
	for _, n := range names {
		out = append(out, TagChip{Name: n, On: slices.Contains(v.Tags, n)})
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

// AccountView is the settings page of the deck data of a person.
type AccountView struct {
	Chrome

	UserID string
	Name   string
	// Username is the user name of the login service, or "".
	Username string
	// LoginAccount is the account page of the login service, where the
	// person sets the user name.
	LoginAccount string
	Share        bool
	// Decks is the number of decks that the person marked as theirs.
	Decks int
	Tags  []TagCount
	// Fields are the custom deck fields of the person, by name.
	Fields []FieldCount
	// Err is the error of the last change, and Saved its result.
	Err   string
	Saved string
	// Deleted is true after the person deleted their deck data.
	Deleted bool
}

// TagCount is one tag of a person with its number of decks.
type TagCount struct {
	Name  string `json:"name"`
	Decks int    `json:"decks"`
}

// ProfileView is the public page of the decks of a person.
type ProfileView struct {
	Chrome

	UserID string
	// Key is the path part of the page: the user name, or the user ID.
	Key  string
	Name string
	// Self is true when the person reads their own page.
	Self  bool
	Share bool
	Total int
	Decks []ProfileDeck
}

// ProfileDeck is one deck of a profile page.
type ProfileDeck struct {
	Name   string
	URL    string
	Set    SetView
	Houses []Icon
}

// Heading is the h1 of a profile page.
func (v ProfileView) Heading() string {
	if v.Name == "" {
		return "Claimed decks"
	}

	return v.Name + "'s decks"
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

// accountMeta is the head of the account page.
func accountMeta() Meta {
	return Meta{
		Title:       "My decks · " + siteTitle,
		Description: "The settings of your decks on " + siteTitle + ".",
		Canonical:   Canonical(AccountPath, nil),
		NoIndex:     true,
	}
}

// starFill is the fill of the star of the Mine button.
func starFill(full bool) string {
	if full {
		return "currentColor"
	}

	return "none"
}

// renameTo is the script value of the new name of an item that the reader
// renames inline: the rowTo signal.
const renameTo = "encodeURIComponent($rowTo)"

// renameAction posts the new name of a tag.
func renameAction(tag string) string {
	return "@post('" + AccountPath + "?op=rename&tag=" + url.QueryEscape(
		tag,
	) + "&to=' + " + renameTo + ")"
}

// deleteTagAction removes a tag from all its decks.
func deleteTagAction(tag string) string {
	return "@post('" + AccountPath + "?op=deltag&tag=" + url.QueryEscape(tag) + "')"
}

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
	return "$rowDel = ''; $rowTo = " + jsString(e.Name) + "; $rowEdit = " + e.key() +
		"; setTimeout(() => document.getElementById(" + jsString(e.InputID()) + ")?.select())"
}

func (e itemEdit) startDelete() string { return "$rowEdit = ''; $rowDel = " + e.key() }

// save posts the rename if the name changed, and closes it.
func (e itemEdit) save() string {
	return "($rowEdit = '', $rowTo.trim() !== '' && $rowTo !== " + jsString(e.Name) +
		" && " + e.Rename + ")"
}

func (e itemEdit) del() string { return "($rowDel = '', " + e.Delete + ")" }

// keys saves on Enter and closes on Escape.
func (e itemEdit) keys() string {
	return "evt.key === 'Enter' && (evt.preventDefault(), " + e.save() + "); " +
		"evt.key === 'Escape' && ($rowEdit = '')"
}

// rowSignals are the signals of the inline rename and delete.
const rowSignals = "rowEdit: '', rowDel: '', rowTo: ''"

// tagEdit is the inline edit of a tag on the account page.
func tagEdit(tag string) itemEdit {
	return itemEdit{
		Key: "tag:" + tag, Name: tag, What: "tag " + tag,
		Rename: renameAction(tag), Delete: deleteTagAction(tag),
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

// ProfileLink returns the profile page of the reader of the account page.
func (v AccountView) ProfileLink() string {
	if v.Username != "" {
		return ProfileURL(v.Username)
	}

	return ProfileURL(v.UserID)
}

// CanShare reports whether the reader can turn the sharing on: the profile
// URL and the user: term need a user name.
func (v AccountView) CanShare() bool { return v.Username != "" }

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

// addFieldAction adds the field of the name and kind inputs.
const addFieldAction = "$fieldName.trim() !== '' && @post('" + AccountPath +
	"?op=addfield&field=' + encodeURIComponent($fieldName) + '&kind=' + $fieldKind)"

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

// fieldKind is the label of the kind of a field.
func fieldKind(number bool) string {
	if number {
		return "Numeric"
	}

	return "Text"
}
