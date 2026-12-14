-- OpenPlayer schema v1. See docs/design/01-architecture.md §4.
-- Times are ISO-8601 UTC text. JSON columns hold arrays/objects as text.

CREATE TABLE source (
  id          INTEGER PRIMARY KEY,
  type        TEXT NOT NULL,                 -- openlist | site
  name        TEXT NOT NULL,
  config_json TEXT NOT NULL DEFAULT '{}',
  enabled     INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE library (
  id              INTEGER PRIMARY KEY,
  name            TEXT NOT NULL,
  sort_order      INTEGER NOT NULL DEFAULT 0,
  private         INTEGER NOT NULL DEFAULT 0,
  card_shape      TEXT NOT NULL DEFAULT 'portrait',   -- portrait | landscape | auto
  metadata_mode   TEXT NOT NULL DEFAULT 'nfo_then_filename'
);

CREATE TABLE library_root (
  id              INTEGER PRIMARY KEY,
  library_id      INTEGER NOT NULL REFERENCES library(id) ON DELETE CASCADE,
  source_id       INTEGER NOT NULL REFERENCES source(id),
  root_path       TEXT NOT NULL,
  skip_globs_json TEXT NOT NULL DEFAULT '[]',
  UNIQUE(source_id, root_path)
);

CREATE TABLE artwork (
  id             INTEGER PRIMARY KEY,
  type           TEXT NOT NULL,       -- poster | fanart | thumb | logo | clearart | season_poster | extrafanart | person
  origin_kind    TEXT NOT NULL,       -- source | remote | frame
  source_id      INTEGER REFERENCES source(id),
  origin_locator TEXT NOT NULL,
  origin_mtime   TEXT,
  cache_key      TEXT,
  width          INTEGER,
  height         INTEGER,
  dominant_color TEXT,
  blurhash       TEXT,
  status         TEXT NOT NULL DEFAULT 'pending',   -- pending | ok | failed
  attempts       INTEGER NOT NULL DEFAULT 0,
  updated_at     TEXT,
  UNIQUE(origin_kind, origin_locator)
);

CREATE TABLE collection (
  id                INTEGER PRIMARY KEY,
  library_id        INTEGER NOT NULL REFERENCES library(id) ON DELETE CASCADE,
  kind              TEXT NOT NULL,     -- set | series | pack
  name              TEXT NOT NULL,
  dir_path          TEXT,              -- pack only
  expand            INTEGER NOT NULL DEFAULT 0,
  poster_artwork_id INTEGER REFERENCES artwork(id) ON DELETE SET NULL,
  UNIQUE(library_id, kind, name, dir_path)
);

CREATE TABLE media_item (
  id             INTEGER PRIMARY KEY,
  library_id     INTEGER NOT NULL REFERENCES library(id) ON DELETE CASCADE,
  source_id      INTEGER NOT NULL REFERENCES source(id),
  collection_id  INTEGER REFERENCES collection(id) ON DELETE SET NULL,
  kind           TEXT NOT NULL,          -- movie | tvshow
  ext_key        TEXT NOT NULL,          -- OpenList: dir or file path; site: canonical URL
  title          TEXT NOT NULL,
  original_title TEXT,
  sort_title     TEXT,
  sort_pinyin    TEXT,
  year           INTEGER,
  plot           TEXT,
  tagline        TEXT,
  rating         REAL,
  runtime        INTEGER,                -- minutes
  premiered      TEXT,
  mpaa           TEXT,
  studio         TEXT,
  director       TEXT,
  uniqueids_json TEXT NOT NULL DEFAULT '{}',
  genres_json    TEXT NOT NULL DEFAULT '[]',
  tags_json      TEXT NOT NULL DEFAULT '[]',
  extra_json     TEXT NOT NULL DEFAULT '{}',
  meta_origin    TEXT NOT NULL,          -- nfo | filename | site
  poster_artwork_id INTEGER REFERENCES artwork(id) ON DELETE SET NULL,
  fanart_artwork_id INTEGER REFERENCES artwork(id) ON DELETE SET NULL,
  logo_artwork_id   INTEGER REFERENCES artwork(id) ON DELETE SET NULL,
  nfo_path       TEXT,
  nfo_mtime      TEXT,
  dir_mtime      TEXT,
  status         TEXT NOT NULL DEFAULT 'ok',   -- ok | missing
  missing_scans  INTEGER NOT NULL DEFAULT 0,
  added_at       TEXT NOT NULL,
  updated_at     TEXT NOT NULL,
  UNIQUE(source_id, ext_key)
);
CREATE INDEX media_item_library ON media_item(library_id, status, added_at);
CREATE INDEX media_item_collection ON media_item(collection_id);

CREATE TABLE season (
  id                INTEGER PRIMARY KEY,
  item_id           INTEGER NOT NULL REFERENCES media_item(id) ON DELETE CASCADE,
  number            INTEGER NOT NULL,
  title             TEXT,
  plot              TEXT,
  poster_artwork_id INTEGER REFERENCES artwork(id) ON DELETE SET NULL,
  UNIQUE(item_id, number)
);

CREATE TABLE episode (
  id               INTEGER PRIMARY KEY,
  item_id          INTEGER NOT NULL REFERENCES media_item(id) ON DELETE CASCADE,
  season_id        INTEGER REFERENCES season(id) ON DELETE SET NULL,
  season_no        INTEGER NOT NULL,
  episode_no       INTEGER NOT NULL,
  ext_key          TEXT NOT NULL,
  title            TEXT,
  plot             TEXT,
  aired            TEXT,
  runtime          INTEGER,
  thumb_artwork_id INTEGER REFERENCES artwork(id) ON DELETE SET NULL,
  UNIQUE(item_id, season_no, episode_no, ext_key)
);

CREATE TABLE person (
  id               INTEGER PRIMARY KEY,
  name             TEXT NOT NULL UNIQUE,
  thumb_artwork_id INTEGER REFERENCES artwork(id) ON DELETE SET NULL
);

CREATE TABLE item_person (
  item_id   INTEGER NOT NULL REFERENCES media_item(id) ON DELETE CASCADE,
  person_id INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,
  role      TEXT NOT NULL,            -- actor | director | writer
  character TEXT,
  ord       INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(item_id, person_id, role)
);

CREATE TABLE extra_artwork (
  item_id    INTEGER NOT NULL REFERENCES media_item(id) ON DELETE CASCADE,
  artwork_id INTEGER NOT NULL REFERENCES artwork(id) ON DELETE CASCADE,
  ord        INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(item_id, artwork_id)
);

CREATE TABLE play_source (
  id          INTEGER PRIMARY KEY,
  owner_type  TEXT NOT NULL,         -- item | episode
  owner_id    INTEGER NOT NULL,
  source_id   INTEGER NOT NULL REFERENCES source(id),
  label       TEXT NOT NULL DEFAULT '',
  priority    INTEGER NOT NULL DEFAULT 0,
  container   TEXT,
  resolution  TEXT,
  video_codec TEXT,
  hdr         TEXT,
  audio_codec TEXT,
  channels    INTEGER,
  duration    INTEGER,               -- seconds, all parts
  playable    INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX play_source_owner ON play_source(owner_type, owner_id);

CREATE TABLE play_part (
  id             INTEGER PRIMARY KEY,
  play_source_id INTEGER NOT NULL REFERENCES play_source(id) ON DELETE CASCADE,
  part_no        INTEGER NOT NULL,
  locator        TEXT NOT NULL,      -- OpenList file path
  size           INTEGER,
  duration       INTEGER,
  subtitles_json TEXT NOT NULL DEFAULT '[]',
  UNIQUE(play_source_id, part_no)
);

CREATE TABLE playback_state (
  play_source_id INTEGER PRIMARY KEY REFERENCES play_source(id) ON DELETE CASCADE,
  part_no        INTEGER NOT NULL DEFAULT 0,
  position       INTEGER NOT NULL DEFAULT 0,  -- seconds within part
  duration       INTEGER,
  finished       INTEGER NOT NULL DEFAULT 0,
  updated_at     TEXT NOT NULL,
  device         TEXT
);

-- Per-directory fingerprint for incremental scans.
CREATE TABLE dir_state (
  source_id   INTEGER NOT NULL REFERENCES source(id) ON DELETE CASCADE,
  path        TEXT NOT NULL,
  mtime       TEXT,
  fingerprint TEXT,
  scanned_at  TEXT NOT NULL,
  PRIMARY KEY(source_id, path)
);

CREATE TABLE scan_job (
  id          INTEGER PRIMARY KEY,
  root_id     INTEGER REFERENCES library_root(id) ON DELETE SET NULL,
  mode        TEXT NOT NULL,          -- incremental | full
  status      TEXT NOT NULL,          -- running | done | failed | canceled
  stats_json  TEXT NOT NULL DEFAULT '{}',
  error       TEXT,
  started_at  TEXT NOT NULL,
  finished_at TEXT
);
