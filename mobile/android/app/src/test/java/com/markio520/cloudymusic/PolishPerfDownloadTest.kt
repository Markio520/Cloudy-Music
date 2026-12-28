package com.markio520.cloudymusic

import android.app.Application
import android.content.res.AssetFileDescriptor
import android.database.Cursor
import android.net.Uri
import android.os.Bundle
import android.provider.DocumentsContract
import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.download.CoverCache
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.download.DownloadStateCodec
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.QueueStreams
import java.io.File
import java.io.FileNotFoundException
import java.io.IOException
import java.util.concurrent.CopyOnWriteArrayList
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishPerfDownloadTest {
    @Test
    fun legacyRowsKeepDefaultsAndPartialDataCannotAuthorizeCleanup() {
        val legacy = """{"id":"old","trackIdentityKey":"source:1","title":"样本","downloadedBytes":37}"""
        val original = requireNotNull(DownloadStateCodec.decodeSnapshot("[$legacy]"))
        assertEquals(true, original.complete)
        val row = original.tasks.single()
        assertEquals(DownloadStatus.PAUSED, row.status)
        assertEquals(37L, row.downloadedBytes)
        assertEquals("", row.partValidator)
        val partial = requireNotNull(DownloadStateCodec.decodeSnapshot("[$legacy,{}]"))
        assertFalse(partial.complete)
        assertEquals("old", partial.tasks.single().id)
        assertFalse(requireNotNull(DownloadStateCodec.decodeSnapshot("[]x")).complete)
        assertEquals(true, requireNotNull(DownloadStateCodec.decodeSnapshot(" [ ] ")).complete)
    }

    class RefusingProvider : ReadOnlyProvider() {
        var documentDeletes = 0
        override fun getType(uri: Uri): String = "audio/flac"

        companion object {
            val mediaCases = listOf("denied", "invalid", "io", "null", "loading", "offline", "present", "error", "gone")
        }

        private fun case(uri: Uri): String? = uri.lastPathSegment?.toIntOrNull()?.let { mediaCases[it - 1] }
            ?: uri.lastPathSegment

        // SAF uses ContentResolver.call, not ContentProvider.delete. A normal return signals success.
        override fun call(method: String, arg: String?, extras: Bundle?): Bundle? {
            if (method != "android:deleteDocument") return super.call(method, arg, extras)
            documentDeletes++
            throw SecurityException("fixture: document permission revoked")
        }

        override fun openAssetFile(uri: Uri, mode: String): AssetFileDescriptor? = when (case(uri)) {
            "denied" -> throw SecurityException()
            "invalid" -> throw IllegalArgumentException()
            "io" -> throw IOException()
            "null" -> null
            else -> throw FileNotFoundException()
        }

        override fun query(
            uri: Uri, projection: Array<out String>?, selection: String?, args: Array<out String>?, sort: String?,
        ): Cursor? {
            if (case(uri) == "offline") return null
            val rows = if (case(uri) == "present") listOf(emptyMap<String, Any?>()) else emptyList()
            return cursor(requireNotNull(projection), rows).apply {
                extras = Bundle().apply {
                    if (case(uri) == "loading") putBoolean(DocumentsContract.EXTRA_LOADING, true)
                    if (case(uri) == "error") putString(DocumentsContract.EXTRA_ERROR, "offline")
                }
            }
        }
    }

    @Test
    fun zeroDeletesRequireConfirmedAbsenceAndKeepUncertainLibraryRows() = runBlocking {
        val app = RuntimeEnvironment.getApplication()
        val repository = CloudyRepository(app)
        Robolectric.buildContentProvider(RefusingProvider::class.java).create("media")
        val saf = Robolectric.buildContentProvider(RefusingProvider::class.java).create("synthetic.documents").get()
        val unknown = listOf("denied", "invalid", "io", "null", "loading", "offline", "present", "error")
        val tasks = (unknown + "gone" + "saf" + "blank").map { id ->
            val uri = when (id) {
                "saf" -> "content://synthetic.documents/document/invalid"
                "blank" -> ""
                else -> "content://media/external/audio/media/${RefusingProvider.mediaCases.indexOf(id) + 1}"
            }
            DownloadTask(id, "src:$id", id, "合成", targetUri = uri, status = DownloadStatus.COMPLETED)
        }
        repository.db.putState("downloads_tasks_json", DownloadStateCodec.encodeTasks(tasks))
        repository.db.upsertTracks(tasks.map {
            TrackItem("local:dl:${it.id}", it.title, it.artist, uri = it.targetUri, sourceKey = "dl:${it.id}")
        })
        val manager = DownloadManager(
            app, repository, CoverCache(File(app.cacheDir, "test-art"), { 128 }, {}), online = { false },
        )
        try {
            manager.deleteRecordsAndFiles(tasks.map { it.id })
            val kept = withTimeout(10_000) {
                manager.awaitRestored()
                manager.tasks.first { rows -> rows.none { it.id == "gone" } }
            }
            val expected = (unknown + "saf" + "blank").toSet()
            assertEquals(1, saf.documentDeletes)
            assertEquals(expected, kept.map { it.id }.toSet())
            assertEquals(expected, kept.filter { it.errorMessage.isNotBlank() }.map { it.id }.toSet())
            assertEquals(expected, repository.db.getAllTracks().map { it.identityKey.removePrefix("local:dl:") }.toSet())
            // A later record-only removal is still allowed and leaves the library untouched.
            manager.deleteRecordOnly("denied")
            withTimeout(10_000) { manager.tasks.first { rows -> rows.none { it.id == "denied" } } }
            assertEquals(expected, repository.db.getAllTracks().map { it.identityKey.removePrefix("local:dl:") }.toSet())
        } finally {
            manager.close()
            repository.db.close()
        }
    }

    @Test
    fun failedLibraryTransactionKeepsARetryableRecordAfterTheFileIsGone() = runBlocking {
        val app = RuntimeEnvironment.getApplication()
        val repository = CloudyRepository(app)
        val target = File(app.filesDir, "fixture-delete.flac").apply { writeBytes(byteArrayOf(1)) }
        val task = DownloadTask(
            "tx", "src:tx", "样本", "合成", targetUri = target.absolutePath, status = DownloadStatus.COMPLETED,
        )
        val db = repository.db
        db.putState("downloads_tasks_json", DownloadStateCodec.encodeTasks(listOf(task)))
        db.upsertTracks(listOf(TrackItem("local:dl:tx", task.title, task.artist, uri = task.targetUri)))
        db.writableDatabase.execSQL(
            "CREATE TRIGGER fail_library BEFORE DELETE ON tracks BEGIN SELECT RAISE(ABORT, 'fixture full'); END",
        )
        val manager = DownloadManager(
            app, repository, CoverCache(File(app.cacheDir, "test-art"), { 128 }, {}), online = { false },
        )
        try {
            withTimeout(10_000) {
                manager.awaitRestored()
                manager.deleteRecordAndFile(task.id)
                val failed = manager.tasks.first { rows -> rows.singleOrNull()?.errorMessage?.isNotBlank() == true }
                assertFalse(target.exists())
                assertEquals(true, failed.single().errorMessage.contains("文件已移除"))
                assertEquals("local:dl:tx", db.getAllTracks().single().identityKey)
                db.writableDatabase.execSQL("DROP TRIGGER fail_library")
                manager.deleteRecordAndFile(task.id)
                manager.tasks.first { it.isEmpty() }
                assertEquals(0, db.getAllTracks().size)
            }
        } finally {
            manager.close()
            db.close()
        }
    }

    @Test
    fun restoredAndReappearingFilesRetireOnlyTheirOwnPrefetchBeforePublication() = runBlocking {
        val app = RuntimeEnvironment.getApplication()
        val repository = CloudyRepository(app)
        val target = File(app.filesDir, "synthetic.flac")
        val track = TrackItem("src:1", "样本", "合成", rawSourceJson = "{}")
        val task = DownloadTask(
            "1", track.identityKey, track.title, track.artist,
            targetUri = target.absolutePath, status = DownloadStatus.COMPLETED,
        )
        repository.db.putState("downloads_tasks_json", DownloadStateCodec.encodeTasks(listOf(
            task, task.copy(id = "2", trackIdentityKey = "src:2", status = DownloadStatus.FAILED),
        )))
        val events = CopyOnWriteArrayList<String>()
        var requests = 0
        lateinit var manager: DownloadManager
        val streams = QueueStreams(this, downloaded = { manager.downloadedFile(it.identityKey) }) {
            ResolvedStream("https://example.invalid/${++requests}", "", 0, 0, "", false)
        }
        lateinit var start: () -> Unit
        manager = DownloadManager(
            app, repository, CoverCache(File(app.cacheDir, "test-art"), { 128 }, {}),
            startGate = { start = it }, online = { false },
            onFileDownloaded = { key ->
                streams.fileDownloaded(key)
                events.add(key)
            },
        )
        try {
            assertFalse(target.exists())
            assertEquals(emptyList<String>(), events)
            start()
            withTimeout(10_000L) {
                manager.awaitRestored()
                manager.downloadedTrackKeys.first { it.isEmpty() }
            }
            assertEquals(listOf(track.identityKey), events)
            assertEquals("https://example.invalid/1", streams.get(track)?.url)
            target.writeBytes(byteArrayOf(1))
            withTimeout(10_000L) {
                while (!manager.isDownloaded(track.identityKey)) {
                    manager.checkDownloadedFiles()
                    delay(10)
                }
            }
            assertEquals(listOf(track.identityKey, track.identityKey), events)
            assertEquals(task.targetUri, streams.get(track)?.url)
            assertEquals(1, requests)
        } finally {
            manager.close()
            repository.db.close()
        }
    }
}
