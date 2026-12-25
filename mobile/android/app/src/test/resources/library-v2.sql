CREATE TABLE tracks (
    identity_key TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    artist TEXT NOT NULL,
    album TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    uri TEXT NOT NULL DEFAULT '',
    cover_uri TEXT NOT NULL DEFAULT '',
    source_id TEXT NOT NULL DEFAULT 'local',
    source_key TEXT NOT NULL DEFAULT '',
    format TEXT NOT NULL DEFAULT '',
    bitrate_kbps INTEGER NOT NULL DEFAULT 0,
    sample_rate_hz INTEGER NOT NULL DEFAULT 0,
    lyrics_text TEXT NOT NULL DEFAULT '',
    raw_source_json TEXT NOT NULL DEFAULT '',
    added_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE favorites (
    identity_key TEXT PRIMARY KEY,
    liked_at INTEGER NOT NULL
);
CREATE TABLE playlists (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE TABLE playlist_tracks (
    playlist_id TEXT NOT NULL,
    identity_key TEXT NOT NULL,
    position INTEGER NOT NULL,
    added_at INTEGER NOT NULL,
    PRIMARY KEY (playlist_id, identity_key)
);
CREATE TABLE recent_plays (
    identity_key TEXT PRIMARY KEY,
    played_at INTEGER NOT NULL
);
CREATE TABLE sync_pending_ops (
    op_id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    list_id TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    song_source TEXT NOT NULL DEFAULT '',
    song_key TEXT NOT NULL DEFAULT '',
    song_title TEXT NOT NULL DEFAULT '',
    song_artist TEXT NOT NULL DEFAULT '',
    song_album TEXT NOT NULL DEFAULT '',
    song_duration INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL
);
CREATE TABLE sync_conflicts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    summary TEXT NOT NULL,
    detail TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE TABLE source_packs (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    version TEXT NOT NULL,
    origin TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    subscription TEXT NOT NULL DEFAULT '',
    sources_json TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1,
    installed_at INTEGER NOT NULL
);
CREATE TABLE kv_state (
    k TEXT PRIMARY KEY,
    v TEXT NOT NULL
);
CREATE TABLE playlist_imports (
    playlist_id TEXT PRIMARY KEY,
    summary_json TEXT NOT NULL
);
CREATE TABLE playlist_import_items (
    playlist_id TEXT NOT NULL,
    position INTEGER NOT NULL,
    item_json TEXT NOT NULL,
    PRIMARY KEY (playlist_id, position)
);
CREATE INDEX idx_playlist_tracks_identity ON playlist_tracks(identity_key);
INSERT INTO tracks(identity_key,title,artist) VALUES('k0','歌','歌手'),('k1','歌二','歌手');
INSERT INTO favorites VALUES('k0',5),('k1',6);
INSERT INTO recent_plays VALUES('k1',7);
INSERT INTO playlists VALUES('p1','歌单一',1,1),('p2','歌单二',1,1);
INSERT INTO playlist_tracks VALUES('p1','k0',0,1),('p1','k1',1,1),('p2','k1',0,1),('p2','local:ms:9',1,1);
INSERT INTO source_packs VALUES('pack','音源','1','https://example.invalid','00','','[]',1,1);
INSERT INTO kv_state VALUES('last_queue','k0'),('hidden_track:local:ms:9','{"sourceId":"local","sourceKey":"ms:9","title":"藏起来的歌","artist":"歌手"}');
PRAGMA user_version = 2;
