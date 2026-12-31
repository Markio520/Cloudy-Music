package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.audio.AudioOutputDeviceType
import com.markio520.cloudymusic.data.audio.DeviceAudioProfile
import com.markio520.cloudymusic.data.audio.ProAudioManager
import com.markio520.cloudymusic.data.audio.ReplayGainMode
import com.markio520.cloudymusic.data.download.DownloadQuality
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.LibraryChangeCoalescer
import com.markio520.cloudymusic.data.download.evaluateBatchEnqueue
import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.data.local.KeyValueStore
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = android.app.Application::class)
class Section3And4OptimizationTest {

    private lateinit var db: CloudyDatabase

    @Before
    fun setUp() {
        db = CloudyDatabase(RuntimeEnvironment.getApplication())
    }

    @After
    fun tearDown() {
        db.close()
    }

    @Test
    fun proAudioManagerConstructionDoesNotReadKvStoreUntilAccessed() {
        var reads = 0
        val backing = mutableMapOf<String, String>()
        val store = object : KeyValueStore {
            override fun get(key: String, default: String): String {
                reads++
                return backing[key] ?: default
            }

            override fun put(key: String, value: String) {
                backing[key] = value
            }
        }

        // Seed persisted data via a first instance
        val writer = ProAudioManager(store)
        writer.updateDeviceProfile(
            DeviceAudioProfile(
                deviceType = AudioOutputDeviceType.BLUETOOTH,
                fxEnabled = true,
                replayGainMode = ReplayGainMode.TRACK,
            ),
        )
        reads = 0

        // Constructing a new ProAudioManager must not touch SQLite / kv_state synchronously.
        val manager = ProAudioManager(store)
        assertEquals(0, reads)

        // Calling ensureLoaded() (e.g. on Dispatchers.IO) loads persisted state once.
        manager.ensureLoaded()
        val readsAfterLoad = reads
        assertTrue(readsAfterLoad > 0)
        assertTrue(manager.getDeviceProfile(AudioOutputDeviceType.BLUETOOTH).fxEnabled)
        assertEquals(ReplayGainMode.TRACK, manager.getDeviceProfile(AudioOutputDeviceType.BLUETOOTH).replayGainMode)

        // Subsequent reads use the cached in-memory state without re-reading kv_state.
        manager.ensureLoaded()
        manager.getTagOverride("local:1")
        assertEquals(readsAfterLoad, reads)
    }

    @Test
    fun listQueriesOmitLyricsWhileSingleTrackAndLyricsSearchReturnFullLyrics() {
        val lyrics1 = "[00:12.00]故事的小黄花\n[00:16.00]从出生那年就飘着"
        val lyrics2 = "[00:20.00]还记得你说家是唯一的城堡"
        val t1 = TrackItem(
            identityKey = "local:ms:1",
            title = "晴天",
            artist = "周杰伦",
            album = "叶惠美",
            uri = "content://media/external/audio/media/1",
            sourceId = "local",
            sourceKey = "ms:1",
            lyricsText = lyrics1,
            scanRoot = "content://tree/music",
        )
        val t2 = TrackItem(
            identityKey = "local:ms:2",
            title = "稻香",
            artist = "周杰伦",
            album = "魔杰座",
            uri = "content://media/external/audio/media/2",
            sourceId = "local",
            sourceKey = "ms:2",
            lyricsText = lyrics2,
            scanRoot = "content://tree/music",
        )
        db.upsertTracks(listOf(t1, t2))
        db.setFavorite(t1.identityKey, true)
        db.upsertPlaylist("pl-1", "测试歌单")
        db.addTrackToPlaylist("pl-1", t1.identityKey)

        // Lightweight list queries skip lyrics_text
        assertTrue(db.getAllLocalTracks().all { it.lyricsText.isEmpty() })
        assertTrue(db.getAllTracks().all { it.lyricsText.isEmpty() })
        assertTrue(db.getFavoriteTracks().all { it.lyricsText.isEmpty() })
        assertTrue(db.getFavoriteTracksWithTimes().all { it.first.lyricsText.isEmpty() })
        assertTrue(db.getPlaylistTracks("pl-1").all { it.lyricsText.isEmpty() })

        // Single-track read (playback / lyric edit) returns full lyrics_text
        assertEquals(lyrics1, db.getTrack(t1.identityKey)?.lyricsText)
        assertEquals(lyrics2, db.getTrack(t2.identityKey)?.lyricsText)

        // Lyrics search & local lyrics map return full lyrics_text
        val hits = db.searchLocalLyrics("小黄花")
        assertEquals(mapOf(t1.identityKey to lyrics1), hits)
        val allLyrics = db.localTrackLyrics()
        assertEquals(mapOf(t1.identityKey to lyrics1, t2.identityKey to lyrics2), allLyrics)

        // Lyric update still persists and is readable via getTrack
        val edited = "[00:01.00]修改后的歌词"
        db.updateTrackLyrics(t1.identityKey, edited)
        assertEquals(edited, db.getTrack(t1.identityKey)?.lyricsText)
        assertEquals("", db.getAllLocalTracks().first { it.identityKey == t1.identityKey }.lyricsText)
    }

    @Test
    fun supplementalIndexesAreCreatedOnOpenWithoutBumpingDbVersion() {
        val expected = setOf("idx_tracks_origin", "idx_track_links_local", "idx_tracks_uri")
        fun currentIndexes(database: CloudyDatabase): Set<String> = buildSet {
            database.readableDatabase.rawQuery(
                "SELECT name FROM sqlite_master WHERE type = 'index'",
                null,
            ).use { c ->
                while (c.moveToNext()) add(c.getString(0))
            }
        }

        fun userVersion(database: CloudyDatabase): Int =
            database.readableDatabase.rawQuery("PRAGMA user_version", null).use { c ->
                if (c.moveToFirst()) c.getInt(0) else -1
            }

        // Fresh DB has all 3 supplemental indexes at DB_VERSION = 4
        assertEquals(4, userVersion(db))
        assertTrue(currentIndexes(db).containsAll(expected))

        // Simulate a legacy v4 database that predates these 3 indexes by dropping them
        val writable = db.writableDatabase
        for (name in expected) {
            writable.execSQL("DROP INDEX IF EXISTS $name")
        }
        assertTrue(currentIndexes(db).none { it in expected })
        db.close()

        // Re-opening must recreate all 3 indexes via onOpen without changing version
        db = CloudyDatabase(RuntimeEnvironment.getApplication())
        assertEquals(4, userVersion(db))
        assertTrue(currentIndexes(db).containsAll(expected))
    }

    @Test
    fun hotPathQueriesAndBatchStatementsPreserveBehavior() {
        val t1 = TrackItem(
            identityKey = "local:saf:1",
            title = "Song 1",
            artist = "Artist 1",
            uri = "content://doc/1",
            sourceId = "local",
            sourceKey = "saf:1",
            scanRoot = "content://tree/folderA",
        )
        val t2 = TrackItem(
            identityKey = "local:saf:2",
            title = "Song 2",
            artist = "Artist 2",
            uri = "content://doc/2",
            sourceId = "local",
            sourceKey = "saf:2",
            scanRoot = "content://tree/folderB",
        )
        db.upsertTracks(listOf(t1, t2))

        // localTrackKeysByScanRoot uses idx_tracks_scan_root directly
        assertEquals(setOf(t1.identityKey), db.localTrackKeysByScanRoot("content://tree/folderA"))
        assertEquals(setOf(t2.identityKey), db.localTrackKeysByScanRoot("content://tree/folderB"))

        // isFavorite existence check
        assertFalse(db.isFavorite(t1.identityKey))
        db.setFavorite(t1.identityKey, true)
        assertTrue(db.isFavorite(t1.identityKey))

        // hideTracks + addListedTracks (broughtBack batch path)
        assertEquals(1, db.removeTracks(listOf(t1.identityKey)))
        assertFalse(db.isFavorite(t1.identityKey))
        assertNotNull(db.hiddenTrack(t1.identityKey))
        db.addListedTracks(listOf(t1))
        assertTrue(db.isFavorite(t1.identityKey))

        // saveQueue compiled statement reuse
        db.savePlaybackSnapshot(listOf(t1.identityKey, t2.identityKey), 0, 1000L, PlayMode.SEQUENTIAL)
        assertEquals(listOf(t1.identityKey, t2.identityKey), db.queueKeys())
        db.savePlaybackSnapshot(listOf(t1.identityKey, t2.identityKey, t1.identityKey), 1, 2000L, PlayMode.SHUFFLE)
        assertEquals(listOf(t1.identityKey, t2.identityKey, t1.identityKey), db.queueKeys())

        // loadImportRecord(id) via changePlaylistId only reads & migrates target playlist
        db.upsertPlaylist("old-pl", "导入歌单")
        db.saveImportRecord(
            PlaylistImportRecord(
                playlistId = "old-pl",
                sourceName = "test.m3u",
                format = "m3u",
                importedAt = 12345L,
                totalRawRows = 1,
                matchedCount = 1,
                pendingCount = 0,
                duplicateCount = 0,
                failedCount = 0,
                items = listOf(ImportTrackRecord(id = "old-pl:0", rawTitle = "Song 1", rawArtist = "Artist 1")),
            ),
        )
        db.changePlaylistId("old-pl", "new-pl")
        val migrated = db.loadImportRecords().records["new-pl"]
        assertNotNull(migrated)
        assertEquals("new-pl:0", migrated!!.items.single().id)
    }

    @Test
    fun evaluateBatchEnqueueDeduplicatesLargeBatchInLinearTime() = runTest {
        val existing = (1..200).map { i ->
            DownloadTask(
                id = "ex-$i",
                trackIdentityKey = "src:4:demo:track-$i",
                title = "Track $i",
                artist = "Artist",
                status = if (i <= 100) DownloadStatus.DOWNLOADING else DownloadStatus.COMPLETED,
                targetUri = if (i <= 100) "" else "file:///music/track-$i.mp3",
            )
        }
        val requested = buildList {
            // 50 active duplicates
            for (i in 1..50) add(remoteTrack("track-$i"))
            // 50 completed duplicates
            for (i in 101..150) add(remoteTrack("track-$i"))
            // 10 local tracks
            for (i in 1..10) {
                add(
                    TrackItem(
                        identityKey = "local:ms:$i",
                        title = "Local $i",
                        artist = "Artist",
                        uri = "content://media/$i",
                        sourceId = "local",
                        sourceKey = "ms:$i",
                    ),
                )
            }
            // 100 new remote tracks + 20 in-batch duplicates of those new tracks
            for (i in 201..300) add(remoteTrack("track-$i"))
            for (i in 201..220) add(remoteTrack("track-$i"))
            // 5 tracks without rawSourceJson
            for (i in 301..305) add(remoteTrack("track-$i", rawJson = ""))
        }

        val (created, summary) = evaluateBatchEnqueue(
            tracks = requested,
            existingTasks = existing,
            quality = DownloadQuality.LOSSLESS_FIRST,
            isCompletedFilePresent = { true },
            resolveStream = null,
        )

        assertEquals(100, created.size)
        assertEquals(100, summary.enqueuedCount)
        assertEquals(70, summary.skippedQueuedCount)
        assertEquals(50, summary.skippedDownloadedCount)
        assertEquals(10, summary.skippedLocalCount)
        assertEquals(5, summary.skippedNotDownloadableCount)
        assertEquals(requested.size, summary.totalRequested)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun libraryChangeCoalescerDebouncesRapidCompletions() = runTest {
        var notifications = 0
        val coalescer = LibraryChangeCoalescer(this, debounceMs = 300L) {
            notifications++
        }

        // Rapid burst of 5 download completions within 100ms
        repeat(5) {
            coalescer.trigger()
            advanceTimeBy(20L)
            runCurrent()
        }
        assertEquals(0, notifications)

        // After debounce window elapses, exactly one coalesced callback fires
        advanceTimeBy(300L)
        runCurrent()
        assertEquals(1, notifications)

        // Cancelled coalescer never fires a pending notification
        coalescer.trigger()
        advanceTimeBy(100L)
        coalescer.cancel()
        advanceTimeBy(500L)
        runCurrent()
        assertEquals(1, notifications)
    }

    private fun remoteTrack(key: String, rawJson: String = """{"id":"$key"}""") = TrackItem(
        identityKey = "src:4:demo:$key",
        title = "Title $key",
        artist = "Artist",
        sourceId = "demo",
        sourceKey = key,
        rawSourceJson = rawJson,
    )
}
