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

  // The avatar of the login service at the last write, as the JSON of
  // client.Avatar, or NULL. The owner chips show it.
  column "avatar" {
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

  // False until the location texts of the person are plain texts: the first
  // read or write moves the data of the first design and sets it (T-294).
  column "locations_plain" {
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
// the mark. A sync from Master Vault (the Amasser extension) adds rows with
// its own source. With deletes on, it removes the row of a deck that left
// Master Vault, whatever its source.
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

  // Where the mark comes from: "site" for the Mine button, "amasser" for
  // the Amasser extension.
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
// has a key in lower case, with a dash for a space, for the search and the
// unique key, and a label in the case that the person typed. A row without a
// label (a tag from before the label) shows its key.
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

  column "label" {
    type = text
    null = true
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

  check "tags_label_length" {
    expr = "label IS NULL OR char_length(label) BETWEEN 1 AND 32"
  }
}

// The custom deck fields of a person (keyforge-data ADR 0015): a whole
// number or a short text on each deck. Only the person sees them. The
// search reads a field as my.<name>.
table "fields" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "name" {
    type = text
    null = false
  }

  // The name as the person wrote it. The name column is its search key
  // (keyforge-data deckindex.FieldKey). An older row has no label.
  column "label" {
    type    = text
    null    = false
    default = ""
  }

  column "kind" {
    type = text
    null = false
  }

  column "created_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id, column.name]
  }

  foreign_key "fields_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  // The app makes the key: lower case, without spaces. The query parser
  // reads it after my.
  check "fields_name" {
    expr = "char_length(name) BETWEEN 1 AND 32 AND name !~ '[[:space:]]' AND name NOT IN ('tag', 'tags', 'note', 'notes')"
  }

  check "fields_label_length" {
    expr = "char_length(label) <= 32"
  }

  check "fields_kind" {
    expr = "kind IN ('number', 'text')"
  }
}

// The value of a custom field of a person on a deck. A number field keeps
// num and a text field keeps body.
table "field_values" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "deck_id" {
    type = uuid
    null = false
  }

  column "name" {
    type = text
    null = false
  }

  column "num" {
    type = integer
    null = true
  }

  column "body" {
    type = text
    null = true
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id, column.deck_id, column.name]
  }

  // A rename of a field moves its values, and a delete removes them.
  foreign_key "field_values_field_fk" {
    columns     = [column.user_id, column.name]
    ref_columns = [table.fields.column.user_id, table.fields.column.name]
    on_update   = CASCADE
    on_delete   = CASCADE
  }

  // A my.<name> search reads the values of one field of one person.
  index "field_values_user_name" {
    columns = [column.user_id, column.name]
  }

  check "field_values_one_value" {
    expr = "(num IS NULL) <> (body IS NULL)"
  }

  check "field_values_body_length" {
    expr = "char_length(body) BETWEEN 1 AND 32"
  }
}

// The settings of the Amasser extension of a person, as the extension
// writes them. The extension keeps its own copy, and the newer copy wins.
table "amasser_settings" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "data" {
    type = jsonb
    null = false
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id]
  }

  foreign_key "amasser_settings_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  check "amasser_settings_size" {
    // The app keeps the input under 16 KiB. jsonb adds spaces to its text.
    expr = "octet_length(data::text) <= 65536"
  }
}

// The daily use of each old query spelling that the canonical form
// rewrites (keyforge-data ADR 0015). The counts tell when an alias can go.
table "alias_uses" {
  schema = schema.keyforge_decks

  column "day" {
    type = date
    null = false
  }

  column "alias" {
    type = text
    null = false
  }

  column "uses" {
    type    = bigint
    null    = false
    default = 0
  }

  primary_key {
    columns = [column.day, column.alias]
  }

  check "alias_uses_alias_length" {
    expr = "char_length(alias) BETWEEN 1 AND 64"
  }
}

// A copy of a deck in a place of a person: the slot in a box, with the status
// of the scan. The copy ID is the hash of the scan code or "deck:<deck ID>".
// A clone has no deck until the person links it. Only the person sees it.
table "deck_copies" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "copy_id" {
    type = text
    null = false
  }

  column "hash" {
    type = text
    null = true
  }

  column "deck_id" {
    type = uuid
    null = true
  }

  column "slot" {
    type = text
    null = true
  }

  column "status" {
    type = text
    null = false
  }

  column "clone" {
    type    = boolean
    null    = false
    default = false
  }

  // The ordinal of the clone text of the copy: location_clone_<clone_n>. NULL
  // for a copy that is not a clone, or has none.
  column "clone_n" {
    type = integer
    null = true
  }

  // Deprecated (T-294): box, pos and the table taken_ranges are no longer
  // written or read. Drop them in a later release.
  column "box" {
    type = text
    null = true
  }

  column "pos" {
    type = integer
    null = true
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
    columns = [column.user_id, column.copy_id]
  }

  foreign_key "deck_copies_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  // A scan asks whether the person has a copy with a code hash.
  index "deck_copies_hash" {
    columns = [column.user_id, column.hash]
  }

  // The search of a slot reads the copies of a person by deck.
  index "deck_copies_deck_id" {
    columns = [column.user_id, column.deck_id]
  }

  check "deck_copies_copy_id" {
    expr = "copy_id ~ '^([0-9a-f]{64}|deck:[0-9a-f-]{36})$'"
  }

  check "deck_copies_hash" {
    expr = "hash IS NULL OR hash ~ '^[0-9a-f]{64}$'"
  }

  // A release reads the other copies on a position.
  index "deck_copies_box_pos" {
    columns = [column.user_id, column.box, column.pos]
  }

  check "deck_copies_box_pos" {
    expr = "(box IS NULL) = (pos IS NULL) AND (box IS NULL OR (char_length(box) BETWEEN 1 AND 16 AND pos BETWEEN 0 AND 99999))"
  }

  check "deck_copies_clone_n" {
    expr = "clone_n IS NULL OR clone_n BETWEEN 1 AND 50"
  }

  check "deck_copies_slot" {
    expr = "slot IS NULL OR char_length(slot) BETWEEN 1 AND 32"
  }

  check "deck_copies_status" {
    expr = "status IN ('pending', 'owned', 'claimed', 'invalid', 'error', 'clone')"
  }
}

// Deprecated (T-294): no longer written or read. Drop it in a later release.
// The taken positions of a box of a person, as sorted ranges with a gap
// between two of them, both ends included. The copy writes keep it, from the
// box and the position of the copies (docs/plans/location-and-taken-slots.md).
table "taken_ranges" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "box" {
    type = text
    null = false
  }

  column "lo" {
    type = integer
    null = false
  }

  column "hi" {
    type = integer
    null = false
  }

  primary_key {
    columns = [column.user_id, column.box, column.lo]
  }

  foreign_key "taken_ranges_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  check "taken_ranges_range" {
    expr = "lo >= 0 AND hi >= lo AND hi <= 99999 AND char_length(box) BETWEEN 1 AND 16"
  }
}

// The location texts of a person: plain text, one line, like a detail value.
// field is location, or location_clone_<N> for the clone with ordinal N. base is
// not used any more and is written as ''. The extension and the person write the
// text (docs/plans/location-and-taken-slots.md).
table "location_texts" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "deck_id" {
    type = uuid
    null = false
  }

  column "field" {
    type = text
    null = false
  }

  column "body" {
    type = text
    null = false
  }

  column "base" {
    type = text
    null = false
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id, column.deck_id, column.field]
  }

  foreign_key "location_texts_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  check "location_texts_body" {
    expr = "char_length(body) BETWEEN 1 AND 32 AND char_length(base) <= 5000 AND char_length(field) BETWEEN 1 AND 64"
  }
}

// The history of a copy: each slot and status that it had. The newest row is
// the current slot. The app keeps the newest 50 rows of a copy.
table "deck_copy_history" {
  schema = schema.keyforge_decks

  column "id" {
    type = bigint
    null = false

    identity {
      generated = ALWAYS
    }
  }

  column "user_id" {
    type = uuid
    null = false
  }

  column "copy_id" {
    type = text
    null = false
  }

  column "at" {
    type = timestamptz
    null = false
  }

  column "slot" {
    type = text
    null = true
  }

  column "status" {
    type = text
    null = false
  }

  primary_key {
    columns = [column.id]
  }

  foreign_key "deck_copy_history_copy_fk" {
    columns     = [column.user_id, column.copy_id]
    ref_columns = [table.deck_copies.column.user_id, table.deck_copies.column.copy_id]
    on_delete   = CASCADE
  }

  // A row that two devices both send is kept once.
  index "deck_copy_history_row" {
    unique = true
    on {
      column = column.user_id
    }
    on {
      column = column.copy_id
    }
    on {
      column = column.at
    }
    on {
      expr = "coalesce(slot, '')"
    }
    on {
      column = column.status
    }
  }

  check "deck_copy_history_slot" {
    expr = "slot IS NULL OR char_length(slot) BETWEEN 1 AND 32"
  }
}

// Which built-in fields of the deck page a person shows, and the name that
// the person gave the Location field. A person without a row has the
// defaults: the Mine button, the notes, the tags and the details shown, the
// record and the location hidden.
table "view_prefs" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "mine" {
    type    = boolean
    null    = false
    default = true
  }

  column "notes" {
    type    = boolean
    null    = false
    default = true
  }

  column "details" {
    type    = boolean
    null    = false
    default = true
  }

  column "tags" {
    type    = boolean
    null    = false
    default = true
  }

  column "record" {
    type    = boolean
    null    = false
    default = false
  }

  column "location" {
    type    = boolean
    null    = false
    default = false
  }

  column "location_label" {
    type    = text
    null    = false
    default = "Location"
  }

  column "record_label" {
    type    = text
    null    = false
    default = "Win rate"
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id]
  }

  foreign_key "view_prefs_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  check "view_prefs_label" {
    expr = "char_length(location_label) BETWEEN 1 AND 32"
  }

  check "view_prefs_record_label" {
    expr = "char_length(record_label) BETWEEN 1 AND 32"
  }
}

// list_orders keeps the order that a person gave to their tags or their
// details. keys are the tag keys or the detail keys, first to last. A key that
// is not in the list (a new item) goes after the others.
table "list_orders" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "kind" {
    type = text
    null = false
  }

  column "keys" {
    type = sql("text[]")
    null = false
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id, column.kind]
  }

  foreign_key "list_orders_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  check "list_orders_kind" {
    expr = "kind IN ('tag', 'field')"
  }
}

// The casual wins and losses of a person on a deck (T-322). 0 wins and 0
// losses is no record (no row). The total and the rate are computed. source
// tags where the numbers came from: mv (Master Vault) or site.
table "deck_records" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "deck_id" {
    type = uuid
    null = false
  }

  column "wins" {
    type = integer
    null = false
  }

  column "losses" {
    type = integer
    null = false
  }

  column "source" {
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

  foreign_key "deck_records_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  check "deck_records_counts" {
    expr = "wins BETWEEN 0 AND 1000000 AND losses BETWEEN 0 AND 1000000 AND (wins > 0 OR losses > 0)"
  }

  check "deck_records_source" {
    expr = "char_length(source) BETWEEN 1 AND 16"
  }
}

// The sync with Master Vault (T-322): what happens when the two have different
// values (conflict_mode: mv, kfc or keep = fill blanks only), and whether the
// MV notes are synced at all (sync_notes, off by default).
table "sync_settings" {
  schema = schema.keyforge_decks

  column "user_id" {
    type = uuid
    null = false
  }

  column "conflict_mode" {
    type    = text
    null    = false
    default = "keep"
  }

  column "sync_notes" {
    type    = boolean
    null    = false
    default = false
  }

  column "updated_at" {
    type    = timestamptz
    null    = false
    default = sql("now()")
  }

  primary_key {
    columns = [column.user_id]
  }

  foreign_key "sync_settings_user_fk" {
    columns     = [column.user_id]
    ref_columns = [table.accounts.column.user_id]
    on_delete   = CASCADE
  }

  check "sync_settings_modes" {
    expr = "conflict_mode IN ('mv', 'kfc', 'keep')"
  }
}
