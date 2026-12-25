package com.markio520.cloudymusic

import android.content.ComponentName
import android.content.Intent
import android.net.Uri
import android.os.Looper
import androidx.lifecycle.ViewModelProvider
import androidx.test.core.app.ActivityScenario
import com.markio520.cloudymusic.model.TapSongMode
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.CloudyPlaybackService
import com.markio520.cloudymusic.ui.MainViewModel
import java.io.File
import java.nio.ByteBuffer
import java.nio.ByteOrder
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** The whole app with the real service and player: what a tap on a song does to the queue. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "zh-rCN-w360dp-h800dp-xhdpi")
class TapSongFlowTest {
    private val app get() = RuntimeEnvironment.getApplication() as CloudyApp
    private var service: org.robolectric.android.controller.ServiceController<CloudyPlaybackService>? = null

    private fun pump(times: Int = 40) = repeat(times) {
        shadowOf(Looper.getMainLooper()).idleFor(java.time.Duration.ofMillis(40))
        Thread.sleep(10)
    }

    @After
    fun stop() {
        app.playback.release(); pump()
        service?.destroy(); pump()
    }

    private fun wav(name: String): File {
        val rate = 8000
        val data = rate * 2 * 120
        val b = ByteBuffer.allocate(44 + data).order(ByteOrder.LITTLE_ENDIAN)
        b.put("RIFF".toByteArray()).putInt(36 + data).put("WAVEfmt ".toByteArray()).putInt(16).putShort(1).putShort(1)
            .putInt(rate).putInt(rate * 2).putShort(2).putShort(16).put("data".toByteArray()).putInt(data)
        return File(app.filesDir, name).apply { writeBytes(b.array()) }
    }

    private fun startService() {
        app.applicationInfo.uid = android.os.Process.myUid()
        org.robolectric.shadows.ShadowBinder.setCallingUid(app.applicationInfo.uid)
        val controller = Robolectric.buildService(CloudyPlaybackService::class.java).create()
        val name = ComponentName(app, CloudyPlaybackService::class.java)
        val intent = Intent("androidx.media3.session.MediaSessionService").setComponent(name)
        shadowOf(app).setComponentNameAndServiceForBindService(name, controller.get().onBind(intent))
        service = controller
    }

    private fun queue() = app.playback.state.value.queue.map { it.title }

    @Test
    fun listsReplaceTheQueueWhileSearchAndRecentKeepIt() {
        app.consent.accept()
        val songs = (1..3).map {
            TrackItem("local:saf:$it", "歌$it", "手", "专", 120_000, Uri.fromFile(wav("$it.wav")).toString(), sourceId = "local", sourceKey = "$it")
        }
        app.repository.db.importSafTracks(songs)
        startService()
        app.playback.connect(); pump()
        ActivityScenario.launch(MainActivity::class.java).use { scenario ->
            lateinit var vm: MainViewModel
            scenario.onActivity { vm = ViewModelProvider(it)[MainViewModel::class.java] }
            pump(80)
            val byName = { list: List<TrackItem> -> list.sortedBy { it.title } }
            val library = byName(vm.ui.value.localTracks)
            assertEquals(3, library.size)

            // A song list: the list becomes the queue.
            vm.tapSong(library, 1); pump()
            assertEquals(listOf("歌1", "歌2", "歌3"), queue())
            // Search results and 最近播放: only the song is played, the queue stays.
            vm.tapSong(listOf(library[2], library[0]), 0, keepsQueue = true); pump()
            assertEquals(3, queue().size)
            assertEquals("歌3", app.playback.state.value.currentTrack?.title)

            // 插播 everywhere: a list tap keeps the queue too.
            vm.setTapSongMode(TapSongMode.INSERT); pump()
            vm.tapSong(listOf(library[0]), 0); pump()
            assertEquals(3, queue().size)
            // 替换列表 everywhere: a search tap replaces it.
            vm.setTapSongMode(TapSongMode.REPLACE); pump()
            vm.tapSong(listOf(library[1], library[2]), 0, keepsQueue = true); pump()
            assertEquals(listOf("歌2", "歌3"), queue())

        }
    }
}
