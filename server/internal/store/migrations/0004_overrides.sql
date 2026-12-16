-- Library chosen by hand in the app (files are not moved); kept across
-- rescans by the item's key.
CREATE TABLE item_library_override (
  source_id  INTEGER NOT NULL,
  ext_key    TEXT NOT NULL,
  library_id INTEGER NOT NULL REFERENCES library(id) ON DELETE CASCADE,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (source_id, ext_key)
);

-- Items taken off "continue watching"; playing them again brings them back.
CREATE TABLE continue_dismissed (
  item_id      INTEGER PRIMARY KEY REFERENCES media_item(id) ON DELETE CASCADE,
  dismissed_at TEXT NOT NULL
);
