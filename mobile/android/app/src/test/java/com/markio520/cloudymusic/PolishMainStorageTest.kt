package com.markio520.cloudymusic

import android.app.Application
import android.content.ContentProvider
import android.content.ContentValues
import android.database.Cursor
import android.database.MatrixCursor
import android.net.Uri
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.download.CoverCache
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.download.DownloadStateCodec
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.restoreRemovedOrder
import java.io.File
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishMainStorageTest {
    class FakeCollection : ContentProvider() {
        val deletes = AtomicInteger()
        override fun onCreate() = true
        override fun getType(uri: Uri) = "vnd.android.cursor.dir/audio"
        override fun query(uri: Uri, projection: Array<out String>?, selection: String?, args: Array<out String>?, sort: String?): Cursor =
            MatrixCursor(arrayOf("_display_name"))
        override fun delete(uri: Uri, selection: String?, args: Array<out String>?): Int {
            deletes.incrementAndGet()
            return 5
        }
        override fun update(uri: Uri, values: ContentValues?, selection: String?, args: Array<out String>?) = 0
        override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    }

    @Test fun aDamagedDownloadRowCanNeverRemoveAFolderOrACollection() = runBlocking {
        val app = RuntimeEnvironment.getApplication()
        val repo = CloudyRepository(app)
        val media = Robolectric.buildContentProvider(FakeCollection::class.java).create("media").get()
        val directory = File(app.filesDir, "empty-music-fixture").also { check(it.mkdir()) }
        val records = listOf("content://media/external/audio/media", directory.absolutePath, "content://example.invalid/tree/music")
            .mapIndexed { index, uri ->
                DownloadTask("f$index", "sample:$index", "测试", "合成", targetUri = uri, status = DownloadStatus.COMPLETED)
            }
        repo.db.putState("downloads_tasks_json", DownloadStateCodec.encodeTasks(records))
        val manager = DownloadManager(app, repo, CoverCache(File(app.cacheDir, "probe"), { 128 }, {}), online = { false })
        try {
            withTimeout(10_000) {
                manager.awaitRestored()
                manager.deleteRecordsAndFiles(records.map { it.id })
                val remaining = manager.tasks.first { rows -> rows.isEmpty() || rows.all { it.errorMessage.isNotBlank() } }
                assertEquals(0, media.deletes.get())
                assertTrue(directory.isDirectory)
                assertEquals(records.map { it.id }.toSet(), remaining.map { it.id }.toSet())
            }
        } finally {
            manager.close()
            repo.db.close()
        }
    }

    @Test fun anInterruptedFolderResetKeepsItsLocationAndLabelAndAllowsRetry() = runBlocking {
        val app = RuntimeEnvironment.getApplication()
        val repo = CloudyRepository(app)
        val db = repo.db
        val original = "content://example.invalid/tree/fixture"
        db.putState("downloads_tree_uri", original)
        db.putState("downloads_dir_label", "原目录")
        val manager = DownloadManager(app, repo, CoverCache(File(app.cacheDir, "fixture"), { 128 }, {}), online = { false })
        try {
            withTimeout(10_000) {
                manager.awaitRestored()
                db.writableDatabase.execSQL(
                    "CREATE TRIGGER stop_label BEFORE INSERT ON kv_state WHEN NEW.k='downloads_dir_label' " +
                        "BEGIN SELECT RAISE(ABORT, 'storage full'); END",
                )
                val error = async(start = CoroutineStart.UNDISPATCHED) { manager.notices.first() }
                manager.clearDownloadTreeUri()
                assertTrue(error.await().contains("未保存"))
                assertEquals(original, db.getState("downloads_tree_uri"))
                assertEquals("原目录", db.getState("downloads_dir_label"))
                assertEquals(original, manager.settings.value.downloadTreeUri)
                db.writableDatabase.execSQL("DROP TRIGGER stop_label")
                val done = async(start = CoroutineStart.UNDISPATCHED) { manager.notices.first() }
                manager.clearDownloadTreeUri()
                assertTrue(done.await().contains("已恢复"))
                assertEquals("", db.getState("downloads_tree_uri"))
                assertEquals("", manager.settings.value.downloadTreeUri)
                assertEquals(manager.settings.value.downloadDirLabel, db.getState("downloads_dir_label"))
            }
        } finally {
            manager.close()
            repo.db.close()
        }
    }

    @Test fun failedUndoDoesNotPartiallyReinsertOrQueueAnySong() = runBlocking {
        val repo = CloudyRepository(RuntimeEnvironment.getApplication())
        val db = repo.db
        try {
            val id = repo.createPlaylist("顺序测试").id
            val songs = List(4) { TrackItem("local:$it", "合成 $it", "样本", uri = "content://sample/$it", sourceKey = "s$it") }
            repo.addTracksToPlaylist(id, songs)
            val (before, removed) = repo.removeTracksFromPlaylist(id, listOf(songs[1], songs[2], songs[2]))
            assertEquals(listOf(songs[1], songs[2]), removed)
            val pending = db.getPendingSyncOps()
            suspend fun undo() = repo.undoPlaylistRemoval(id, removed) { current ->
                restoreRemovedOrder(current, before, removed.map { it.identityKey })
            }
            db.writableDatabase.execSQL(
                "CREATE TRIGGER stop_order BEFORE UPDATE OF position ON playlist_tracks BEGIN SELECT RAISE(ABORT, 'fixture'); END",
            )
            assertTrue(runCatching { undo() }.isFailure)
            assertEquals(listOf("local:0", "local:3"), db.playlistOrder(id))
            assertEquals(pending, db.getPendingSyncOps())
            db.writableDatabase.execSQL("DROP TRIGGER stop_order")
            undo()
            assertEquals(before, db.playlistOrder(id))
            val after = db.getPendingSyncOps()
            undo()
            assertEquals(after, db.getPendingSyncOps())
            repo.deletePlaylist(id)
            assertTrue(runCatching { undo() }.isFailure)
            assertFalse(db.playlistExists(id))
        } finally {
            db.close()
        }
    }
}
