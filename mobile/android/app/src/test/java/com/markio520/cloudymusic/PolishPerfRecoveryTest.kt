package com.markio520.cloudymusic

import android.app.Application
import android.content.Intent
import android.database.Cursor
import android.net.Uri
import android.os.Bundle
import android.provider.DocumentsContract
import androidx.media3.common.Player
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import com.markio520.cloudymusic.data.stats.ListeningPlaySources
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackController
import com.markio520.cloudymusic.playback.PlaybackServiceGate
import com.markio520.cloudymusic.playback.externalPause
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishPerfRecoveryTest {
    class PartialFolder : ReadOnlyProvider() {
        var state = "loading"
        var queries = 0
        var mainQueries = 0
        override fun query(
            uri: Uri, projection: Array<out String>?, selection: String?, args: Array<out String>?, sort: String?,
        ): Cursor {
            queries++
            if (android.os.Looper.myLooper() == android.os.Looper.getMainLooper()) mainQueries++
            val rows = if (state == "invalid") listOf(emptyMap<String, Any?>()) else emptyList()
            return cursor(requireNotNull(projection), rows).apply {
                extras = Bundle().apply {
                    if (state == "loading") putBoolean(DocumentsContract.EXTRA_LOADING, true)
                    if (state == "error") putString(DocumentsContract.EXTRA_ERROR, "offline")
                }
            }
        }
    }

    @Test
    fun partialProviderResultsCannotRemoveTracksOrAdvanceTheScan() = runBlocking {
        val app = RuntimeEnvironment.getApplication()
        val authority = "synthetic.polish.documents"
        val provider = Robolectric.buildContentProvider(PartialFolder::class.java).create(authority).get()
        val tree = DocumentsContract.buildTreeDocumentUri(authority, "Music")
        val root = tree.toString()
        val stamp = "scan_saf:" + LocalAudioScanner.safKeyHash(root)
        val track = TrackItem(
            "local:saf:1", "样本", "合成", "专辑", scanRoot = root,
            uri = DocumentsContract.buildDocumentUriUsingTree(tree, "song.flac").toString(),
        )
        app.contentResolver.takePersistableUriPermission(tree, Intent.FLAG_GRANT_READ_URI_PERMISSION)
        val repo = CloudyRepository(app)
        val db = repo.db
        try {
            LibraryManager.saveScanFolders(db, listOf(ScanFolderEntry(root, "Music")))
            db.importSafTracks(listOf(track))
            db.putState(stamp, "12345")
            db.setFavorite(track.identityKey, true)
            db.upsertPlaylist("test", "样本")
            db.addTrackToPlaylist("test", track.identityKey)
            for (phase in listOf("loading", "error", "invalid")) {
                provider.state = phase
                val result = repo.rescanManagedFolders(incremental = true)
                assertEquals(phase, 1, result.unreadableFolders)
                assertTrue(result.removedKeys.isEmpty())
                assertEquals("12345", db.getState(stamp))
                assertEquals(setOf(track.identityKey), db.getFavoriteKeys())
                assertEquals(track.identityKey, db.getPlaylistTracks("test").single().identityKey)
            }
            provider.state = "complete"
            val success = repo.rescanManagedFolders(incremental = true)
            assertEquals(0, success.unreadableFolders)
            assertEquals(setOf(track.identityKey), success.removedKeys)
            assertTrue(db.getState(stamp).toLong() > 12345)
            assertEquals(4, provider.queries)
            assertEquals(0, provider.mainQueries)
            println("SAF queries=${provider.queries} mainQueries=${provider.mainQueries} incomplete=3 completed=1")
        } finally {
            db.close()
        }
    }

    @Test
    fun staleCarSearchCannotReplaceTheQueueAfterPauseOrRelease() {
        val app = RuntimeEnvironment.getApplication()
        val repository = CloudyRepository(app)
        val playback = PlaybackController(app, repository, proAudioProvider = { null })
        playback.connectAllowed = { false }
        val a = TrackItem("a", "同名", "甲", uri = "content://synthetic/a")
        val b = TrackItem("b", "同名", "乙", uri = "content://synthetic/b")
        try {
            assertTrue(playback.replaceExternalQueue(listOf(a), playback.controlRevision))
            playback.setPlaySource(ListeningPlaySources.FM)
            val search = playback.controlRevision
            playback.notePlaybackControl()
            assertFalse(playback.replaceExternalQueue(listOf(b), search))
            assertFalse(playback.replaceExternalQueue(emptyList(), playback.controlRevision))
            assertEquals(listOf(a), playback.state.value.queue)
            assertEquals(ListeningPlaySources.FM, playback.state.value.playSource)
            val beforeEdit = playback.controlRevision
            playback.applyExternalEdit(listOf("b", "a"), listOf(b), 1)
            assertFalse(playback.replaceExternalQueue(listOf(b), beforeEdit))
            assertEquals(ListeningPlaySources.FM, playback.state.value.playSource)
            assertTrue(playback.replaceExternalQueue(listOf(a), playback.controlRevision))
            assertEquals(ListeningPlaySources.OTHER, playback.state.value.playSource)
            val second = playback.controlRevision
            playback.release()
            assertFalse(playback.replaceExternalQueue(listOf(b), second))
            assertEquals(listOf(a), playback.state.value.queue)
        } finally {
            repository.db.close()
        }
    }

    @Test
    fun carPauseOrStopRevokesResumeEvenWhenAlreadyPaused() {
        fun commands(command: Int) = Player.Commands.Builder().add(command).build()
        val gate = PlaybackServiceGate()
        assertFalse(gate.ready)
        gate.ensureStarted(true) {}
        val toggle = commands(Player.COMMAND_PLAY_PAUSE)
        assertTrue(externalPause(toggle, playWhenReady = false))
        assertFalse(externalPause(toggle, playWhenReady = true))
        assertTrue(externalPause(commands(Player.COMMAND_STOP), playWhenReady = true))
        assertFalse(externalPause(commands(Player.COMMAND_CHANGE_MEDIA_ITEMS), playWhenReady = false))
        assertTrue(gate.ready)
        gate.close()
        assertFalse(gate.ready)
        assertFalse(gate.ensureStarted(true) { error("late callback") })
    }
}
