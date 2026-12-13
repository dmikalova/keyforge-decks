package web

import (
	"net/url"
	"slices"
)

// The paths of the deck tracking pages.
const (
	// AccountPath is the settings page of the deck data of a person.
	AccountPath = "/account"
	// ShareLine says what the sharing toggle shares.
	ShareLine = "Shares your claimed decks, not notes or tags."
)

// The limits of the deck data that the pages show. They are the limits of
// the tracking store (tracking.MaxNote, tracking.MaxTagLen).
const (
	MaxNote   = 5000
	MaxTagLen = 32
)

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
	Owners  []OwnerView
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
	// Err is the error of the last change, and Saved its result.
	Err   string
	Saved string
	// Deleted is true after the person deleted their deck data.
	Deleted bool
}

// TagCount is one tag of a person with its number of decks.
type TagCount struct {
	Name  string
	Decks int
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

// renameAction asks for the new name of a tag and posts it. A tag has
// letters, digits, - and _ only, so it is safe in a script string.
func renameAction(tag string) string {
	return "(el.dataset.to = prompt('Rename the tag " + tag + " on all its decks', '" + tag + "') || '') && " +
		"@post('" + AccountPath + "?op=rename&tag=" + url.QueryEscape(
		tag,
	) +
		"&to=' + encodeURIComponent(el.dataset.to))"
}

// deleteTagAction asks before it removes a tag from all its decks.
func deleteTagAction(tag string) string {
	return "confirm('Remove the tag " + tag + " from all its decks?') && " +
		"@post('" + AccountPath + "?op=deltag&tag=" + url.QueryEscape(tag) + "')"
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
