package web

import (
	"encoding/json"
	"net/url"
)

// The paths of the deck tracking pages.
const (
	// AccountPath is the settings page of the deck data of a person.
	AccountPath = "/account"
	// ShareLine says what the sharing toggle shares.
	ShareLine = "Shares your claimed decks, not notes or tags."
)

// OwnView is the part of a deck page for the deck data of the person who
// reads it: the Mine button, the tags and the note. It also has the owner
// badge, which every reader sees.
type OwnView struct {
	DeckID string
	// SignIn is the sign-in link for a reader who is not signed in. Empty
	// for a signed-in reader.
	SignIn string
	Mine   bool
	Note   string
	Tags   []string
	// AllTags are the tags of the reader, for the completion of the tag box.
	AllTags []string
	Owners  []OwnerView
	// MoreOwners is the number of the owners that the badge does not name.
	MoreOwners int
	// Share is the sharing setting of the reader.
	Share bool
	// Err is the error of the last change, and Saved its result.
	Err   string
	Saved string
}

// OwnerView is one owner in the badge of a deck page.
type OwnerView struct {
	Name string
	URL  string
}

// ProfileURL returns the public page of the decks of a person.
func ProfileURL(userID string) string { return "/u/" + userID }

// SignedIn reports whether the reader is signed in.
func (v OwnView) SignedIn() bool { return v.SignIn == "" }

// action returns the Datastar post of one change of the deck data.
func (v OwnView) action(op string, params ...string) string {
	q := url.Values{"op": {op}}
	for i := 0; i+1 < len(params); i += 2 {
		q.Set(params[i], params[i+1])
	}

	return "@post('/d/" + v.DeckID + "/own?" + q.Encode() + "')"
}

// signals are the Datastar signals of the note box and the tag box.
func (v OwnView) signals() string {
	b, err := json.Marshal(map[string]string{"ownNote": v.Note, "ownTag": ""})
	if err != nil {
		return "{}"
	}

	return string(b)
}

// tagSearch returns the search of the decks with a tag.
func tagSearch(tag string) string { return SearchURL("tag:" + tag) }

// AccountView is the settings page of the deck data of a person.
type AccountView struct {
	Chrome

	UserID string
	Name   string
	Share  bool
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
	Name   string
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
		Canonical:   Canonical(ProfileURL(v.UserID), nil),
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
