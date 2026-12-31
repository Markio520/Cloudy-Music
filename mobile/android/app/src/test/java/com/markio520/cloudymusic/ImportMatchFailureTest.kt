package com.markio520.cloudymusic

import android.content.ComponentName
import android.os.Looper
import androidx.lifecycle.ViewModelProvider
import androidx.test.core.app.ActivityScenario
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.ImportTrackStatus
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.CloudyPlaybackService
import com.markio520.cloudymusic.ui.MainViewModel
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** Choosing a match by hand for a playlist that is gone by then must not end the app. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "zh-rCN-w390dp-h844dp-xhdpi")
class ImportMatchFailureTest {
    private val app get() = RuntimeEnvironment.getApplication() as CloudyApp

    private fun waitUntil(what: String, done: () -> Boolean) {
        val end = System.nanoTime() + 15_000_000_000
        while (!done()) {
            assertTrue(what, System.nanoTime() < end)
            shadowOf(Looper.getMainLooper()).idle()
            Thread.sleep(10)
        }
    }

    private fun song(key: String) = TrackItem("local:$key", "歌$key", "手", uri = "content://test/$key", sourceKey = key)

    @Test
    fun matchingARowOfADeletedPlaylistReportsTheFailure() {
        // No playback service is needed; an unregistered one would connect with a null name here.
        shadowOf(app).declareComponentUnbindable(ComponentName(app, CloudyPlaybackService::class.java))
        app.consent.accept()
        val id = runBlocking {
            val playlist = app.repository.createPlaylist("导入")
            app.repository.addTracksToPlaylist(playlist.id, listOf(song("old")))
            app.repository.savePlaylistImportRecord(
                PlaylistImportRecord(
                    playlistId = playlist.id, sourceName = "a.m3u", format = "m3u", importedAt = 1L, totalRawRows = 1,
                    matchedCount = 1, pendingCount = 0, duplicateCount = 0, failedCount = 0,
                    items = listOf(
                        ImportTrackRecord(
                            id = "row", rawTitle = "歌", rawArtist = "手", status = ImportTrackStatus.MATCHED,
                            matchedIdentityKey = "local:old",
                        ),
                    ),
                ),
            )
            playlist.id
        }
        ActivityScenario.launch(MainActivity::class.java).use { scenario ->
            lateinit var vm: MainViewModel
            scenario.onActivity { vm = ViewModelProvider(it)[MainViewModel::class.java] }
            waitUntil("record loaded") { id in vm.ui.value.playlistImportRecords }
            // As a sync does, before the pages have read the library again.
            runBlocking { app.repository.deletePlaylist(id) }
            val crashes = mutableListOf<Throwable>()
            val previous = Thread.getDefaultUncaughtExceptionHandler()
            Thread.setDefaultUncaughtExceptionHandler { _, e -> synchronized(crashes) { crashes += e } }
            try {
                vm.replaceImportMatch(id, "row", song("new"))
                waitUntil("answered") { vm.ui.value.snackbarMessage != null || synchronized(crashes) { crashes.isNotEmpty() } }
            } finally {
                Thread.setDefaultUncaughtExceptionHandler(previous)
            }
            assertEquals(emptyList<Throwable>(), crashes)
            assertEquals("没能保存匹配，请重试", vm.ui.value.snackbarMessage)
        }
    }
}
