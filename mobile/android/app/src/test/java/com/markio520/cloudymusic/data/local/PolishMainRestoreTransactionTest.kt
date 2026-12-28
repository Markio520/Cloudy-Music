package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import android.database.sqlite.SQLiteException
import com.markio520.cloudymusic.core.CloudProfileChild
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.cloud.BackupList
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Sync
import com.markio520.cloudymusic.data.cloud.CloudSyncFailure
import com.markio520.cloudymusic.data.cloud.PersonalBackupPreferences
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.data.cloud.PortableSourceRef
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield
import org.json.JSONArray
import org.junit.After
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PolishMainRestoreTransactionTest {
    @get:Rule val temp = TemporaryFolder()
    private val root by lazy { temp.newFolder() }
    private val repo by lazy {
        CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String) = File(root, name)
            override fun getFilesDir() = root
            override fun getApplicationContext(): Context = this
        })
    }
    @After fun close() = repo.db.close()

    private val publisher = "a".repeat(64)
    private val pack = InstalledSourcePack(
        id = "sample", name = "模拟音源", version = "2", origin = "", fingerprint = publisher,
        subscription = "", enabled = true,
        childrenJson = """[{"id":"a","enabled":true},{"id":"b","enabled":true}]""",
    )
    private val list = listOf(PortableSourceRef(pack.id, publisher, false, listOf(CloudProfileChild("b", false))))
    private val target = PersonalBackupSnapshot(
        createdAtMs = 1500,
        preferences = PersonalBackupPreferences(appearance = "DARK", lyricDisplayMode = "ORIGINAL"),
        portableSources = list, library = listOf(BackupList("new", "新歌单")),
    )

    @Test fun rejectedTransactionDoesNotPublishLyricsOrReplayAnOldSnapshot() = runBlocking {
        val db = repo.db
        val sql = db.writableDatabase
        db.upsertPlaylist("existing", "保留的歌单")
        val received = mutableListOf<LyricDisplayMode>()
        val observer = launch(start = CoroutineStart.UNDISPATCHED) { repo.lyricsPrefs.collect { received += it.displayMode } }
        try {
            val json = Sync.serializeBackupSnapshot(target)
            var attempts = 0
            sql.beforeWrite = { query ->
                if (Sync.KEY_SYNC_SCOPE_PREFS in query && ++attempts == 1) throw SQLiteException("disk full")
            }
            val failed = runCatching { repo.cloud.restore(json, BackupRestoreScope()) }
            sql.beforeWrite = null
            yield()
            assertTrue(failed.exceptionOrNull() is CloudSyncFailure)
            assertEquals(listOf("existing"), db.getPlaylists().map { it.id })
            assertEquals(ThemePreference.SYSTEM, repo.getThemePreference())
            assertTrue(db.getPendingSyncOps().isEmpty())
            assertEquals(emptyList<LyricDisplayMode>(), received)
            assertEquals(1, attempts)
            assertTrue(Sync.listLocalBackups(repo.cloud.filesDir).isNotEmpty())
            repo.cloud.restore(json, BackupRestoreScope())
            yield()
            assertEquals(setOf("existing", "new"), db.getPlaylists().map { it.id }.toSet())
            assertEquals(listOf(LyricDisplayMode.ORIGINAL), received)
            assertEquals(ThemePreference.DARK, repo.getThemePreference())
        } finally {
            observer.cancelAndJoin()
        }
    }

    @Test fun missingLocalFilesKeepTheirPlaceInBackupsAndRecoveryPoints() = runBlocking {
        val songs = (1..3).map { i ->
            TrackItem(identityKey = "local:ms:$i", title = "合成曲目$i", artist = "甲", durationMs = 10_000L * i,
                uri = "content://media/$i", sourceKey = "ms:$i")
        }
        for (track in songs) repo.toggleFavorite(track)
        val playlist = repo.createPlaylist("列表")
        repo.addTracksToPlaylist(playlist.id, songs)
        val before = repo.cloud.snapshot(library = true)
        assertEquals(3, before.favoritesCount)
        assertEquals(1, repo.db.removeTracks(listOf(songs[1].identityKey)))
        val after = repo.cloud.snapshot(library = true)
        val serialized = Sync.serializeBackupSnapshot(after)
        assertFalse(serialized.contains("content://"))
        assertEquals(before.library, Sync.parseBackupSnapshot(serialized).library)
        assertEquals(2, repo.db.getFavoriteTracks().size)
        repo.cloud.restore(Sync.serializeBackupSnapshot(target), BackupRestoreScope())
        val point = Sync.listLocalBackups(repo.cloud.filesDir).single()
        assertEquals(before.library, Sync.parseBackupSnapshot(File(point.filePath).readText()).library)
        assertEquals(2, repo.db.getFavoriteTracks().size)
        repo.db.upsertTracks(listOf(songs[1]))
        assertEquals(before.library!!.first().songs.map { it.key }, repo.db.getFavoriteTracks().map { it.sourceKey })
    }

    @Test fun changedSourceDuringRestoreAbortsTheWholeTransaction() {
        val db = repo.db
        db.upsertSourcePack(pack)
        db.writableDatabase.execSQL("""CREATE TEMP TRIGGER change_source AFTER INSERT ON main.kv_state
            WHEN NEW.k = 'theme_pref' BEGIN DELETE FROM source_packs WHERE id='sample'; END""")
        val failed = runCatching { repo.cloud.restore(Sync.serializeBackupSnapshot(target), BackupRestoreScope()) }
        assertTrue(failed.exceptionOrNull() is CloudSyncFailure)
        assertEquals(pack, db.getSourcePacks().single())
        assertTrue(db.getPlaylists().isEmpty())
        assertEquals(ThemePreference.SYSTEM, repo.getThemePreference())
    }

    @Test fun ignoredSourceUpdateCannotPartiallyChangeItsChildren() {
        val db = repo.db
        db.upsertSourcePack(pack)
        val json = Sync.serializeBackupSnapshot(target)
        db.writableDatabase.execSQL("""CREATE TEMP TRIGGER ignore_source BEFORE UPDATE ON main.source_packs
            BEGIN SELECT RAISE(IGNORE); END""")
        val failed = runCatching { repo.cloud.restore(json, BackupRestoreScope()) }
        assertTrue(failed.exceptionOrNull() is CloudSyncFailure)
        assertEquals(pack, db.getSourcePacks().single())
        assertTrue(db.getPlaylists().isEmpty())
        db.writableDatabase.execSQL("DROP TRIGGER ignore_source")
        repo.cloud.restore(json, BackupRestoreScope())
        val result = db.getSourcePacks().single()
        assertFalse(result.enabled)
        val children = JSONArray(result.childrenJson)
        assertEquals("b", children.getJSONObject(0).getString("id"))
        assertFalse(children.getJSONObject(0).getBoolean("enabled"))
        assertEquals("a", children.getJSONObject(1).getString("id"))
        assertTrue(children.getJSONObject(1).getBoolean("enabled"))
    }
}
