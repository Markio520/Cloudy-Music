package com.markio520.cloudymusic

import android.app.Application
import android.database.Cursor
import android.net.Uri
import android.os.Bundle
import android.provider.DocumentsContract
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.download.CoverCache
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.download.DownloadStateCodec
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.downloadCounts
import com.markio520.cloudymusic.data.download.downloadedLibrary
import com.markio520.cloudymusic.data.download.sameCompletedDownloads
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.externalImportMessage
import java.io.File
import java.util.concurrent.CopyOnWriteArrayList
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
class PolishPerfSafetyTest {
    private val app: Application get() = RuntimeEnvironment.getApplication()
    private fun manager(repo: CloudyRepository, name: String) =
        DownloadManager(app, repo, CoverCache(File(app.cacheDir, name), { 128 }, {}), online = { false })

    class Documents : ReadOnlyProvider() {
        val removed = CopyOnWriteArrayList<String>()
        override fun getType(uri: Uri): String? = when (uri.lastPathSegment) {
            "folder" -> DocumentsContract.Document.MIME_TYPE_DIR
            "unknown" -> null
            else -> "audio/flac"
        }
        override fun call(method: String, arg: String?, extras: Bundle?): Bundle? {
            if (method != "android:deleteDocument") return super.call(method, arg, extras)
            val uri = requireNotNull(extras?.getParcelable("uri", Uri::class.java))
            removed.add(DocumentsContract.getDocumentId(uri))
            return Bundle()
        }
        override fun query(
            uri: Uri, projection: Array<out String>?, selection: String?, args: Array<out String>?, sort: String?,
        ): Cursor {
            fun item(id: String, name: String, type: String) = mapOf(
                DocumentsContract.Document.COLUMN_DOCUMENT_ID to id,
                DocumentsContract.Document.COLUMN_DISPLAY_NAME to name,
                DocumentsContract.Document.COLUMN_MIME_TYPE to type,
            )
            val songs = listOf("ok", "cross", "wrong", "dir", "unsaved").map { item(it, "$it.flac", "audio/flac") }
            return cursor(requireNotNull(projection), songs + listOf(
                item("lrc", "ok.lrc", "text/plain"),
                item("foreign", "cross.lrc", "text/plain"),
                item("other", "unrelated.lrc", "text/plain"),
                item("subfolder", "dir.lrc", DocumentsContract.Document.MIME_TYPE_DIR),
                item("unowned", "unsaved.lrc", "text/plain"),
            ))
        }
    }

    @Test
    fun onlyAudioAndItsOwnSavedSiblingAreDeleted() = runBlocking {
        val repo = CloudyRepository(app)
        val docs = Robolectric.buildContentProvider(Documents::class.java).create("fixture.documents").get()
        val media = Robolectric.buildContentProvider(PolishMainStorageTest.FakeCollection::class.java).create("media").get()
        fun document(id: String, root: String = "chosen") = "content://fixture.documents/tree/$root/document/$id"
        val tasks = mapOf(
            "folder" to "", "unknown" to "", "chosen" to "", "collection" to "", "nonNumeric" to "", "wrongType" to "",
            "ok" to document("lrc"), "cross" to document("foreign", "different"),
            "wrong" to document("other"), "dir" to document("subfolder"), "unsaved" to document("unowned"),
        ).map { (id, lyrics) ->
            val uri = when (id) {
                "collection" -> "content://media/external/audio/media"
                "nonNumeric" -> "content://media/external/audio/media/collection"
                "wrongType" -> "content://media/external/audio/media/123"
                else -> document(id)
            }
            DownloadTask(id, "src:$id", id, "合成", status = DownloadStatus.COMPLETED, targetUri = uri,
                lyricsSaved = lyrics.isNotEmpty() && id != "unsaved", lyricsUri = lyrics, localFileName = "$id.flac")
        }
        repo.db.putState("downloads_tasks_json", DownloadStateCodec.encodeTasks(tasks))
        val manager = manager(repo, "docs")
        try {
            withTimeout(10_000) {
                manager.awaitRestored()
                manager.deleteRecordsAndFiles(tasks.map { it.id })
                val kept = manager.tasks.first { rows -> rows.none { it.id == "ok" } }
                assertEquals(setOf("folder", "unknown", "chosen", "collection", "nonNumeric", "wrongType"), kept.map { it.id }.toSet())
                assertTrue(kept.all { it.errorMessage.isNotBlank() })
                assertEquals(0, media.deletes.get())
                assertEquals(listOf("ok", "lrc", "cross", "wrong", "dir", "unsaved"), docs.removed)
            }
        } finally {
            manager.close()
            repo.db.close()
        }
    }

    @Test
    fun retryAfterRestartAndReplayedSnapshotDoesNotDeleteAReplacement() = runBlocking {
        val repo = CloudyRepository(app)
        val file = File(app.filesDir, "old.flac").apply { writeBytes(byteArrayOf(1)) }
        val task = DownloadTask("old", "src:old", "样本", "合成", status = DownloadStatus.COMPLETED, targetUri = file.absolutePath)
        val original = DownloadStateCodec.encodeTasks(listOf(task))
        val library = TrackItem("local:dl:old", task.title, task.artist, uri = task.targetUri)
        val db = repo.db
        db.upsertTracks(listOf(library))
        db.putState("downloads_tasks_json", original)
        db.writableDatabase.execSQL(
            "CREATE TRIGGER stop_cleanup BEFORE DELETE ON tracks BEGIN SELECT RAISE(ABORT, 'fixture full'); END",
        )
        val first = manager(repo, "first")
        try {
            withTimeout(10_000) {
                first.awaitRestored()
                first.deleteRecordAndFile(task.id)
                val failed = first.tasks.first { it.singleOrNull()?.errorMessage?.isNotBlank() == true }
                assertFalse(file.exists())
                assertTrue(DownloadStateCodec.decodeTasks(db.getState("downloads_tasks_json")).single().fileRemoved)
                assertFalse(failed.sameCompletedDownloads(listOf(task)))
                assertEquals(0, failed.downloadCounts().completed)
                assertEquals(-1, downloadedLibrary(failed, listOf(library), task.id).index)
            }
        } finally {
            first.close()
        }
        val replacement = byteArrayOf(9, 8, 7)
        file.writeBytes(replacement)
        db.writableDatabase.execSQL("DROP TRIGGER stop_cleanup")
        // Neither stale copy contains the removed flag. The independent guard must still win.
        File(app.filesDir, "cloudy_downloads.json").writeText(original)
        db.putState("downloads_tasks_json", original)
        val second = manager(repo, "second")
        try {
            withTimeout(10_000) {
                second.awaitRestored()
                assertTrue(second.tasks.value.single().fileRemoved)
                assertFalse(second.isDownloaded(task.trackIdentityKey))
                assertNull(second.downloadedFile(task.trackIdentityKey))
                second.deleteRecordAndFile(task.id)
                second.tasks.first { it.isEmpty() }
                assertArrayEquals(replacement, file.readBytes())
                assertNull(db.getTrack(library.identityKey))
            }
        } finally {
            second.close()
            db.close()
        }
    }

    @Test
    fun temporaryImportFeedbackUsesTheActualImportCount() {
        assertTrue(externalImportMessage(2, 0).startsWith("未加入曲库"))
        assertTrue(externalImportMessage(3, 1).contains("另有 2 首无法保存"))
        assertEquals("已加入曲库 2 首", externalImportMessage(2, 2))
    }
}
