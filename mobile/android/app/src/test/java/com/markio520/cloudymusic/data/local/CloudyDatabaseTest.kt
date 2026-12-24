package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import android.database.sqlite.SQLiteBlobTooBigException
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteException
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.ImportPlan
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.ImportTrackStatus
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.CloudyAutoBrowseTree
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Runs the real database code on a real SQLite, see `android.database.sqlite.SqliteHost`. */
class CloudyDatabaseTest {
    @get:Rule
    val temp = TemporaryFolder()

    private val opened = mutableListOf<CloudyDatabase>()
    private val context by lazy {
        object : ContextWrapper(null) {
            override fun getDatabasePath(name: String): File = File(temp.root, name)
            override fun getFilesDir(): File = temp.root
            override fun getApplicationContext(): Context = this
        }
    }

    private fun open() = CloudyDatabase(context).also { opened += it }
    private fun repository() = CloudyRepository(context).also { opened += it.db }

    @After
    fun close() = opened.forEach { it.close() }

    private fun track(id: String) =
        TrackItem(identityKey = id, title = "歌$id", artist = "歌手", uri = "content://media/$id", sourceId = "local")

    private fun record(playlist: String, count: Int) = PlaylistImportRecord(
        playlistId = playlist, sourceName = "来源", format = "csv", importedAt = 1L, totalRawRows = count,
        matchedCount = count, pendingCount = 0, duplicateCount = 0, failedCount = 0,
        items = List(count) {
            ImportTrackRecord(id = "$playlist:$it", rawTitle = "导入的歌曲标题 '$it'?", rawArtist = "歌手",
                status = ImportTrackStatus.MATCHED, matchedIdentityKey = "k$it", locked = it % 2 == 0)
        },
    )

    /** A library as version 1 left it: two playlists, a favorite and the given import record row. */
    private fun oldLibrary(importRecord: String) {
        val db = SQLiteDatabase(context.getDatabasePath("cloudy_music_library.db"))
        checkNotNull(javaClass.getResource("/library-v1.sql")).readText().split(";\n").filter { it.isNotBlank() }.forEach(db::execSQL)
        db.execSQL("INSERT INTO tracks(identity_key,title,artist) VALUES('k0','歌','歌手'),('k1','歌二','歌手')")
        db.execSQL("INSERT INTO favorites VALUES('k0',5)")
        db.execSQL("INSERT INTO recent_plays VALUES('k1',7)")
        db.execSQL("INSERT INTO playlists VALUES('p1','歌单一',1,1),('p2','歌单二',1,1)")
        db.execSQL("INSERT INTO playlist_tracks VALUES('p1','k0',0,1),('p1','k1',1,1),('p2','k1',0,1)")
        db.execSQL("INSERT INTO kv_state VALUES(?,?)", arrayOf(PlaylistImportRecord.KV_KEY, importRecord))
        db.close()
    }

    private fun assertLibraryKept(db: CloudyDatabase) {
        assertEquals(setOf("歌单一" to 2, "歌单二" to 1), db.getPlaylists().map { it.name to it.trackCount }.toSet())
        assertEquals(listOf("k0", "k1"), db.getPlaylistTracks("p1").map { it.identityKey })
        assertEquals(setOf("k0"), db.getFavoriteKeys())
        assertEquals(listOf("k1"), db.getRecentTracks().map { it.identityKey })
    }

    @Test
    fun oversizedImportRecordOfAnOldLibraryIsMovedWithoutLosingAnything() {
        val old = mapOf("p1" to record("p1", 12_000), "gone" to record("gone", 2))
        val json = PlaylistImportRecord.mapToJson(old)
        assertTrue(json.length > 2 * 1024 * 1024)
        oldLibrary(json)

        val db = open()
        // The way version 1 read it, on every start.
        val direct = runCatching {
            db.readableDatabase.rawQuery("SELECT v FROM kv_state WHERE k = ?", arrayOf(PlaylistImportRecord.KV_KEY))
                .use { it.moveToFirst(); it.getString(0) }
        }
        assertTrue(direct.exceptionOrNull() is SQLiteBlobTooBigException)

        val loaded = db.loadImportRecords()
        assertFalse(loaded.dropped)
        assertEquals(mapOf("p1" to old.getValue("p1")), loaded.records)
        assertLibraryKept(db)
        assertEquals("", db.getState(PlaylistImportRecord.KV_KEY))
        db.close()

        val again = open()
        assertEquals(loaded.records, again.loadImportRecords().records)
        assertLibraryKept(again)
    }

    @Test
    fun unreadableImportRecordIsDroppedAndTheLibraryStays() {
        oldLibrary("[{\"playlistId\":\"p1\",\"items\":[{")
        val db = open()
        val loaded = db.loadImportRecords()
        assertTrue(loaded.dropped)
        assertTrue(loaded.records.isEmpty())
        assertLibraryKept(db)
        assertFalse(db.loadImportRecords().dropped)
    }

    @Test
    fun aFailedReadNeverThrowsIntoStartup() {
        oldLibrary("[]")
        val repo = repository()
        assertEquals(emptyMap<String, PlaylistImportRecord>(), repo.loadPlaylistImportRecords()?.records)
        repo.db.writableDatabase.execSQL("DROP TABLE playlist_imports")
        assertNull(repo.loadPlaylistImportRecords())
        assertLibraryKept(repo.db)
    }

    @Test
    fun newLibraryStoresImportsPerSongAndRemovesThemWithThePlaylist() = runBlocking {
        val repo = repository()
        val playlist = repo.createPlaylist("歌单")
        repo.savePlaylistImportRecord(record(playlist.id, 3))
        repo.savePlaylistImportRecord(record(playlist.id, 2))
        assertEquals(record(playlist.id, 2), repo.loadPlaylistImportRecords()?.records?.get(playlist.id))
        repo.deletePlaylist(playlist.id)
        assertTrue(repo.loadPlaylistImportRecords()!!.records.isEmpty())
        val rows = repo.db.readableDatabase.rawQuery("SELECT COUNT(*) AS n FROM playlist_import_items", null)
        rows.moveToFirst()
        assertEquals(0, rows.getInt(0))
    }

    @Test
    fun longSettingsComeBackWhole() {
        val db = open()
        val text = "歌'?\n".repeat(700_000)
        db.putState("long", text)
        assertEquals(text, db.getState("long"))
        assertEquals("x", db.getState("missing", "x"))
        db.putState("empty", "")
        assertEquals("", db.getState("empty", "x"))
    }

    @Test
    fun appendingManySongsLooksUpTheEndOnceAndMembershipUsesAnIndex() = runBlocking {
        val repo = repository()
        val db = repo.db.writableDatabase
        val playlist = repo.createPlaylist("歌单")
        val from = db.statements.size
        repo.addTracksToPlaylist(playlist.id, List(200) { track("$it") })
        assertEquals(1, db.statements.drop(from).count { "MAX(position)" in it })
        assertEquals(1, db.statements.drop(from).count { it.startsWith("SELECT identity_key FROM playlist_tracks") })
        assertEquals(List(200) { "$it" }, repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        val plan = db.queryPlan("SELECT playlist_id FROM playlist_tracks WHERE identity_key = '1'")
        assertTrue(plan, "idx_playlist_tracks_identity" in plan)
        assertEquals(setOf(playlist.id), repo.db.playlistsContaining("7"))
    }

    @Test
    fun removingFromTheLibraryKeepsFavoritesPlaylistsAndRecents() = runBlocking {
        val repo = repository()
        val songs = listOf(track("a"), track("b"), track("c"))
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        repo.toggleFavorite(songs[1])
        repo.recordRecentPlay("b")
        val pending = repo.db.getPendingSyncOps().size

        assertEquals(1, repo.removeTracksFromLibrary(listOf("b")))
        assertEquals(listOf("a", "c"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertTrue(repo.db.getFavoriteKeys().isEmpty())
        assertTrue(repo.db.getRecentTracks().isEmpty())
        assertEquals("移除曲目不改用户的列表，不应产生同步记录", pending, repo.db.getPendingSyncOps().size)

        // The next scan finds the file again.
        repo.db.replaceMediaStoreTracks(listOf(track("b")))
        repo.db.upsertTracks(listOf(track("b")))
        assertEquals(listOf("a", "b", "c"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertEquals(setOf("b"), repo.db.getFavoriteKeys())
        assertEquals(listOf("b"), repo.db.getRecentTracks().map { it.identityKey })
    }

    @Test
    fun aRemovedSongCanBeAddedAndLikedAgain() = runBlocking {
        val repo = repository()
        val songs = listOf(track("a"), track("b"))
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        repo.toggleFavorite(songs[0])
        repo.removeTracksFromLibrary(listOf("a"))
        assertEquals(1 to 0, repo.addTracksToPlaylist(playlist.id, listOf(songs[0])))
        assertEquals(listOf("a", "b"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        repo.removeTracksFromLibrary(listOf("a"))
        assertTrue(repo.toggleFavorite(songs[0]))
        assertEquals(setOf("a"), repo.db.getFavoriteKeys())
    }

    private fun failOnWrite(db: CloudyDatabase, number: Int, table: String) {
        var left = number
        db.writableDatabase.beforeWrite = { sql ->
            if (table in sql && --left == 0) throw SQLiteException("database or disk is full")
        }
    }

    @Test
    fun aFailedReimportLeavesThePlaylistAsItWas() = runBlocking {
        val repo = repository()
        val old = ImportPlan(List(4) { track("old$it") }, 0, 0)
        val playlist = repo.commitPlaylistImport("歌单", old) { record(it.id, 0).copy(items = old.tracks.map { t -> item(t) }) }
        val before = repo.loadPlaylistImportRecords()!!.records.getValue(playlist.id)
        val pending = repo.db.getPendingSyncOps().size
        val plan = ImportPlan(List(4) { track("new$it") }, 0, 0)
        val next = before.copy(items = plan.tracks.map(::item))

        failOnWrite(repo.db, 6, "playlist_tracks")
        assertTrue(runCatching { repo.reimportPlaylist(before, plan, next) }.isFailure)
        repo.db.writableDatabase.beforeWrite = null
        assertEquals(old.tracks.map { it.identityKey }, repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertEquals(before, repo.loadPlaylistImportRecords()!!.records[playlist.id])
        assertEquals(pending, repo.db.getPendingSyncOps().size)

        // A song added by hand stays when the import succeeds.
        repo.addTrackToPlaylist(playlist.id, track("manual"))
        assertEquals(5, repo.reimportPlaylist(before, plan, next))
        assertEquals(listOf("new0", "new1", "new2", "new3", "manual"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertEquals(next, repo.loadPlaylistImportRecords()!!.records[playlist.id])
    }

    private fun item(t: TrackItem) = ImportTrackRecord(
        id = t.identityKey, rawTitle = t.title, rawArtist = t.artist,
        status = ImportTrackStatus.MATCHED, matchedIdentityKey = t.identityKey,
    )

    @Test
    fun aFailedBatchRemovalRemovesNothing() = runBlocking {
        val repo = repository()
        val songs = List(5) { track("$it") }
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        failOnWrite(repo.db, 3, "DELETE FROM playlist_tracks")
        assertTrue(runCatching { repo.removeTracksFromPlaylist(playlist.id, songs.take(4)) }.isFailure)
        repo.db.writableDatabase.beforeWrite = null
        assertEquals(5, repo.getPlaylistTracks(playlist.id).size)
        repo.removeTracksFromPlaylist(playlist.id, songs.take(4))
        assertEquals(listOf("4"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
    }

    @Test
    fun savingOnlyThePositionLeavesTheQueueRowAlone() = runBlocking {
        val repo = repository()
        repo.db.upsertTracks(listOf(track("a"), track("b")))
        assertFalse(repo.hasResumableQueue())
        repo.savePlaybackSnapshot(listOf("a", "b"), 0, 0L, PlayMode.SEQUENTIAL)
        val from = repo.db.writableDatabase.statements.size
        repo.savePlaybackSnapshot(null, 1, 42_000L, PlayMode.REPEAT_ALL)
        assertTrue(repo.db.writableDatabase.statements.drop(from).none { "last_queue" in it })
        val snapshot = repo.loadPlaybackSnapshot()!!
        assertEquals(listOf("a", "b"), snapshot.queue.map { it.identityKey })
        assertEquals(1, snapshot.index)
        assertEquals(42_000L, snapshot.positionMs)
        assertTrue(repo.hasResumableQueue())
        repo.removeTracksFromLibrary(listOf("a", "b"))
        assertFalse(repo.hasResumableQueue())
    }

    @Test
    fun aSongTappedInTheCarPlaysOnThroughItsList() = runBlocking {
        val repo = repository()
        val songs = List(300) { track("local:$it") }
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        val parent = CloudyAutoBrowseTree.PREFIX_PLAYLIST + playlist.id
        val tapped = CloudyAutoBrowseTree.selection(repo, CloudyAutoBrowseTree.listedId(parent, "local:2"), "")
        assertEquals(2, tapped.index)
        assertEquals(songs.map { it.identityKey }, tapped.tracks.map { it.identityKey })
        assertEquals("local:2", CloudyAutoBrowseTree.resolveTrackItem(repo, CloudyAutoBrowseTree.listedId(parent, "local:2"))?.identityKey)
        // IDs handed out by earlier versions still play the one song.
        assertEquals(listOf("local:2"), CloudyAutoBrowseTree.selection(repo, CloudyAutoBrowseTree.PREFIX_TRACK + "local:2", "").tracks.map { it.identityKey })
        assertTrue(CloudyAutoBrowseTree.selection(repo, "", "没有这首歌").tracks.isEmpty())
        assertEquals(listOf("歌local:42"), CloudyAutoBrowseTree.selection(repo, "", "歌local:42").tracks.map { it.title })
    }
}
