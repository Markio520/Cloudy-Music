package com.markio520.cloudymusic

import android.content.ComponentName
import android.content.Intent
import android.os.Looper
import com.markio520.cloudymusic.playback.CloudyPlaybackService
import org.junit.After
import org.robolectric.Robolectric
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.lifecycle.ViewModelProvider
import androidx.test.core.app.ActivityScenario
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MainViewModel
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** The whole app: the 撤销 on the messages of this round of changes. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "zh-rCN-w390dp-h844dp-xhdpi")
class RefineBugFixAppTest {
    @get:Rule val compose = createEmptyComposeRule()
    private val app get() = RuntimeEnvironment.getApplication() as CloudyApp

    private fun pump(times: Int = 15) = repeat(times) {
        shadowOf(Looper.getMainLooper()).idle()
        Thread.sleep(10)
        compose.waitForIdle()
    }

    private fun waitUntil(what: String, done: () -> Boolean) {
        val end = System.nanoTime() + 15_000_000_000
        while (!done()) {
            assertTrue(what, System.nanoTime() < end)
            pump(1)
        }
    }

    private fun song(key: String) = TrackItem("src:one:$key", "歌$key", "手", sourceId = "one", sourceKey = key, rawSourceJson = "{}")

    private var service: org.robolectric.android.controller.ServiceController<CloudyPlaybackService>? = null

    @After
    fun stop() {
        app.playback.release(); pump()
        service?.destroy(); pump()
    }

    private fun inApp(block: (MainViewModel) -> Unit) {
        app.consent.accept()
        app.applicationInfo.uid = android.os.Process.myUid()
        org.robolectric.shadows.ShadowBinder.setCallingUid(app.applicationInfo.uid)
        val controller = Robolectric.buildService(CloudyPlaybackService::class.java).create()
        val name = ComponentName(app, CloudyPlaybackService::class.java)
        val intent = Intent("androidx.media3.session.MediaSessionService").setComponent(name)
        shadowOf(app).setComponentNameAndServiceForBindService(name, controller.get().onBind(intent))
        service = controller
        ActivityScenario.launch(MainActivity::class.java).use { scenario ->
            lateinit var vm: MainViewModel
            scenario.onActivity { vm = ViewModelProvider(it)[MainViewModel::class.java] }
            pump(40)
            block(vm)
        }
    }

    private fun tasks() = app.downloadManager.tasks.value

    @Test
    fun crossingOutADownloadOffersUndoOnThePage() = inApp { vm ->
        runBlocking { app.downloadManager.enqueueTracks(listOf(song("1"))) }
        app.downloadManager.pauseAllActive()
        waitUntil("settled") { tasks().singleOrNull()?.status.let { it == DownloadStatus.PAUSED || it == DownloadStatus.FAILED } }
        val id = tasks().single().id
        val failed = tasks().single().status == DownloadStatus.FAILED
        vm.openOverlay(AppOverlay.DOWNLOADS)
        pump()
        compose.onNodeWithContentDescription(if (failed) "删除记录" else "取消").performClick()
        waitUntil("removed") { tasks().isEmpty() }
        pump()
        compose.onNodeWithText(if (failed) "已删除下载记录" else "已取消下载《歌1》").assertExists()
        compose.onNodeWithText("撤销").performClick()
        waitUntil("back") { tasks().map { it.id } == listOf(id) }
    }

    @Test
    fun undoingDownloadAllLeavesWhatWasAlreadyInTheList() = inApp { vm ->
        runBlocking { app.downloadManager.enqueueTracks(listOf(song("1"))) }
        app.downloadManager.pauseAllActive()
        waitUntil("settled") { tasks().singleOrNull()?.isActive == true }
        val before = tasks().single().id
        vm.downloadAllUndoable(listOf(song("1"), song("2")))
        waitUntil("added") { tasks().size == 2 && vm.ui.value.snackbarAction != null }
        pump()
        compose.onNodeWithText("撤销").performClick()
        waitUntil("only the new one goes") { tasks().map { it.id } == listOf(before) }
    }

    @Test
    fun undoingASavedOrderGoesToTheListItWasSavedOn() = inApp { vm ->
        val songs = (1..5).map { song("$it") }
        val (a, b) = runBlocking {
            app.repository.db.upsertTracks(songs)
            val a = app.repository.createPlaylist("甲")
            val b = app.repository.createPlaylist("乙")
            app.repository.addTracksToPlaylist(a.id, songs.take(3))
            app.repository.addTracksToPlaylist(b.id, songs.drop(3))
            a to b
        }
        fun stored(id: String) = runBlocking { app.repository.getPlaylistTracks(id) }.map { it.title }
        val first = stored(a.id)
        val other = stored(b.id)
        fun open(id: String, name: String) {
            vm.openPlaylist(runBlocking { app.repository.getPlaylists() }.first { it.id == id })
            waitUntil("open $name") { vm.ui.value.activePlaylist?.id == id && vm.ui.value.activePlaylistTracks?.isNotEmpty() == true }
            pump()
        }

        // Still on the same list.
        open(a.id, "甲")
        vm.saveOpenOrder(vm.ui.value.activePlaylistTracks!!.reversed(), announce = true)
        waitUntil("saved") { stored(a.id) == first.reversed() && vm.ui.value.snackbarAction != null }
        pump()
        compose.onNodeWithText("撤销").performClick()
        waitUntil("restored") { stored(a.id) == first }

        // Another list is open by the time 撤销 is tapped.
        pump()
        vm.saveOpenOrder(vm.ui.value.activePlaylistTracks!!.reversed(), announce = true)
        waitUntil("saved again") { stored(a.id) == first.reversed() && vm.ui.value.snackbarAction != null }
        val undo = vm.ui.value.snackbarAction!!.second
        open(b.id, "乙")
        undo()
        waitUntil("restored the first list") { stored(a.id) == first }
        pump()
        assertEquals(other, stored(b.id))
        assertEquals(other, vm.ui.value.activePlaylistTracks!!.map { it.title })
    }
}
