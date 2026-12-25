package com.markio520.cloudymusic

import android.Manifest
import android.app.Application
import android.content.ContentProvider
import android.content.ContentValues
import android.content.Intent
import android.database.Cursor
import android.database.MatrixCursor
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.provider.OpenableColumns
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** Files of the fake phone, by place: `primary:Music/a.dsf`, `1234-ABCD:Music/a.dsf`. */
private val files = linkedMapOf<String, String>()

/** A header no decoder is needed for, so that the scan takes the file as a song. */
private fun content(place: String, text: String): ParcelFileDescriptor {
    val file = File(RuntimeEnvironment.getApplication().cacheDir, Integer.toHexString(place.hashCode()))
    file.writeText(if (place.endsWith(".dsf")) "DSD xxxxxxxx" else text)
    return ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
}

abstract class ReadOnlyProvider : ContentProvider() {
    override fun onCreate() = true
    override fun getType(uri: Uri): String? = null
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun delete(uri: Uri, selection: String?, args: Array<out String>?) = 0
    override fun update(uri: Uri, values: ContentValues?, selection: String?, args: Array<out String>?) = 0

    protected fun cursor(projection: Array<out String>, rows: List<Map<String, Any?>>) =
        MatrixCursor(projection).apply { rows.forEach { row -> addRow(projection.map { row[it] }) } }
}

class FakeMediaStore : ReadOnlyProvider() {
    private fun audio() = files.keys.filter { it.endsWith(".dsf") }

    override fun query(uri: Uri, projection: Array<out String>?, selection: String?, args: Array<out String>?, sort: String?): Cursor =
        cursor(projection!!, audio().mapIndexed { i, place ->
            val (volume, path) = place.split(':', limit = 2)
            mapOf(
                MediaStore.Audio.Media._ID to i + 1L,
                MediaStore.Audio.Media.TITLE to path.substringAfterLast('/').substringBeforeLast('.'),
                MediaStore.Audio.Media.ARTIST to "歌手",
                MediaStore.Audio.Media.DURATION to 200_000L,
                MediaStore.Audio.Media.DISPLAY_NAME to path.substringAfterLast('/'),
                MediaStore.Audio.Media.RELATIVE_PATH to path.substringBeforeLast('/') + "/",
                MediaStore.MediaColumns.VOLUME_NAME to if (volume == "primary") "external_primary" else volume.lowercase(),
            )
        })

    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor =
        audio()[uri.lastPathSegment!!.toInt() - 1].let { content(it, files.getValue(it)) }
}

class FakeDocuments : ReadOnlyProvider() {
    override fun query(uri: Uri, projection: Array<out String>?, selection: String?, args: Array<out String>?, sort: String?): Cursor {
        if (uri.lastPathSegment == "children") {
            val parent = DocumentsContract.getDocumentId(uri)
            val prefix = if (parent.endsWith(':')) parent else "$parent/"
            val below = files.keys.filter { it.startsWith(prefix) }.map { it.removePrefix(prefix) }
            return cursor(projection!!, below.map { it.substringBefore('/') to ('/' in it) }.distinct().map { (name, folder) ->
                mapOf(
                    DocumentsContract.Document.COLUMN_DOCUMENT_ID to prefix + name,
                    DocumentsContract.Document.COLUMN_DISPLAY_NAME to name,
                    DocumentsContract.Document.COLUMN_MIME_TYPE to if (folder) DocumentsContract.Document.MIME_TYPE_DIR else "",
                    DocumentsContract.Document.COLUMN_LAST_MODIFIED to 1_000L,
                )
            })
        }
        val name = DocumentsContract.getDocumentId(uri).substringAfterLast('/')
        return cursor(projection!!, listOf(mapOf(OpenableColumns.DISPLAY_NAME to name)))
    }

    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor =
        DocumentsContract.getDocumentId(uri).let { content(it, files.getValue(it)) }
}

/** The same file found by the system library and by a chosen folder is one song. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class LibraryDuplicateTest {
    private val app: Application get() = RuntimeEnvironment.getApplication()
    private lateinit var repo: CloudyRepository

    @Before
    fun open() {
        files.clear()
        Robolectric.buildContentProvider(FakeMediaStore::class.java).create("media")
        Robolectric.buildContentProvider(FakeDocuments::class.java).create("com.android.externalstorage.documents")
        repo = CloudyRepository(app)
        LibraryManager.saveMinDurationSec(repo.db, 0)
    }

    @After
    fun close() = repo.db.close()

    private fun addFolder(id: String) {
        val tree = DocumentsContract.buildTreeDocumentUri("com.android.externalstorage.documents", id)
        app.contentResolver.takePersistableUriPermission(tree, Intent.FLAG_GRANT_READ_URI_PERMISSION)
        LibraryManager.saveScanFolders(repo.db, listOf(ScanFolderEntry(tree.toString(), id)))
    }

    private fun allowAudio() = shadowOf(app).grantPermissions(Manifest.permission.READ_MEDIA_AUDIO)

    private fun scan(incremental: Boolean = false) = runBlocking { repo.rescanManagedFolders(incremental) }

    private fun library() = repo.db.getAllLocalTracks().map { "${it.identityKey.substringBeforeLast(':')}/${it.title}" }.sorted()

    @Test
    fun aFolderAndTheSystemLibraryGiveOneSongPerFile() {
        files["primary:Music/专辑/晴天.dsf"] = ""
        files["primary:Music/专辑/晴天.lrc"] = "[00:01.00]故事的小黄花"
        allowAudio()
        addFolder("primary:Music")

        val result = scan()

        assertEquals(listOf("local:ms/晴天"), library())
        assertEquals("[00:01.00]故事的小黄花", repo.db.getAllLocalTracks().single().lyricsText)
        // The folder still says how many songs it holds.
        assertEquals(1, result.config.folders.single().trackCount)
        scan(incremental = true)
        scan()
        assertEquals(listOf("local:ms/晴天"), library())
    }

    @Test
    fun songsOfAFolderStayWhenTheAudioPermissionComesLater() {
        files["primary:Music/晴天.dsf"] = ""
        addFolder("primary:Music")
        scan()
        val key = repo.db.getAllLocalTracks().single().identityKey
        repo.db.setFavorite(key, true)

        allowAudio()
        scan()
        scan(incremental = true)

        assertEquals(listOf(key), repo.db.getAllLocalTracks().map { it.identityKey })
        assertEquals(setOf(key), repo.db.getFavoriteKeys())
    }

    @Test
    fun onlyTheSameFileIsTheSameSong() {
        files["primary:Music/甲/晴天.dsf"] = ""
        files["1234-ABCD:Music/甲/晴天.dsf"] = ""
        allowAudio()
        addFolder("1234-ABCD:Music")

        scan()

        assertEquals(listOf("local:ms/晴天", "local:ms/晴天"), library())
    }

    @Test
    fun anAlbumFileThatTheFolderSplitsIsNotListedAsAWholeToo() {
        files["primary:Music/现场.dsf"] = ""
        files["primary:Music/现场.cue"] = """
            FILE "现场.dsf" WAVE
              TRACK 01 AUDIO
                TITLE "开场"
                INDEX 01 00:00:00
              TRACK 02 AUDIO
                TITLE "终场"
                INDEX 01 04:00:00
        """.trimIndent()
        allowAudio()
        addFolder("primary:Music")

        scan()
        scan()

        assertEquals(listOf("开场", "终场"), repo.db.getAllLocalTracks().map { it.title }.sorted())
    }
}
