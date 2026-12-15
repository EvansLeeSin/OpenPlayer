-- M3: scan bookkeeping, artwork candidates, search text.

-- Artwork candidates per role as JSON ({"poster":[{"ref":…,"remote":…,"crop":…}],…}),
-- tried in order by the artwork worker.
ALTER TABLE media_item ADD COLUMN art_json TEXT NOT NULL DEFAULT '{}';
-- Lower-case title, original title, pinyin, initials and code for search.
ALTER TABLE media_item ADD COLUMN search_text TEXT NOT NULL DEFAULT '';
-- Path of the library root the item was found under.
ALTER TABLE media_item ADD COLUMN root_id INTEGER REFERENCES library_root(id) ON DELETE CASCADE;
ALTER TABLE media_item ADD COLUMN code TEXT;
ALTER TABLE media_item ADD COLUMN unplayable INTEGER NOT NULL DEFAULT 0;
ALTER TABLE media_item ADD COLUMN art_status TEXT NOT NULL DEFAULT 'pending';  -- pending | done
CREATE INDEX media_item_root ON media_item(root_id);
CREATE INDEX media_item_art ON media_item(art_status);

ALTER TABLE season ADD COLUMN poster_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE episode ADD COLUMN thumb_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE episode ADD COLUMN episode_end INTEGER;

ALTER TABLE artwork ADD COLUMN crop TEXT NOT NULL DEFAULT '';
ALTER TABLE artwork ADD COLUMN format TEXT;      -- jpeg | png
ALTER TABLE artwork ADD COLUMN error TEXT;

ALTER TABLE play_part ADD COLUMN modified TEXT;

-- NFO bytes cached by (path, size, mtime) so rescans only read changed files.
CREATE TABLE nfo_cache (
  path     TEXT PRIMARY KEY,
  size     INTEGER NOT NULL,
  mtime    TEXT NOT NULL,
  data     BLOB NOT NULL
);

-- Persons are referenced by name; thumbs are lazy artwork.
CREATE INDEX item_person_person ON item_person(person_id);
