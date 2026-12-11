schema "keyforge_decks" {}

// One row per person with deck data. The person ID is the user ID of the
// login service. The name is the display name at the last write, for the
// public profile and the owner badge. A delete of the row removes all the
// deck data of the person.
table "accounts" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "name" {
    type    = text
    null    = false
    default = ""
  }

  // The user name of the login service at the last write, or NULL. The
  // login service keeps it unique. The profile URL and the user: term use it.
  column "username" {
    type = text
    null = true
  }

  // Others see the decks of the person on the profile page and the owner
  // badge. Never the notes or the tags.
  column "share" {
    type    = boolean
    null    = false
    default = false
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id]
  }

  index "accounts_username" {
    on {
      expr = "lower(username)"
    }
  }

  check "accounts_name_length" {
    expr = "char_length(name) <= 100"
  }
}

// One row per deck that a person marked as theirs. The site does not check
// the mark. A sync from Master Vault adds rows with its own source, and
// never removes a row.
table "marks" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "deck_id" {
    type = uuid
    null = false
  }

  // Where the mark comes from: "site" for the Mine button.
  column "source" {
    type    = text
    null    = false
    default = "site"
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id, column.deck_id]
  }

  foreign_key "marks_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  // The owner badge of a deck page reads the marks of one deck.
  index "marks_deck_id" {
    columns = [column.deck_id]
  }

  check "marks_source" {
    expr = "source <> ''"
  }
}

// The private note of a person on a deck. Only the person sees it.
table "notes" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "deck_id" {
    type = uuid
    null = false
  }

  column "body" {
    type = text
    null = false
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id, column.deck_id]
  }

  foreign_key "notes_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  check "notes_body_length" {
    expr = "char_length(body) BETWEEN 1 AND 5000"
  }
}

// The private tags of a person on a deck. Only the person sees them. A tag
// is in lower case, with a dash for a space.
table "tags" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "deck_id" {
    type = uuid
    null = false
  }

  column "tag" {
    type = text
    null = false
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id, column.deck_id, column.tag]
  }

  foreign_key "tags_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  // A tag: search reads the decks of one tag of one person.
  index "tags_user_tag" {
    columns = [column.user_id, column.tag]
  }

  check "tags_tag_length" {
    expr = "char_length(tag) BETWEEN 1 AND 32"
  }
}
