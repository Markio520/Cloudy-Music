package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Shader
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.AccountProfile
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.QueueUndo
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.screens.MineScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog
import java.io.File

/**
 * AFTER states for the queue/mine 精修 batch 2: queue bottom-bar actions, the option-C
 * 随机顺序/原顺序 toggle, the trimmed ⋯ menu, and the collapsed 私人云 row on 我的. Not part of the app.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineAfterQueueMineShots {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    private val covers by lazy {
        val pairs = listOf(0xFF274C77 to 0xFFA3CEF1, 0xFFB23A48 to 0xFFFCB9B2, 0xFF2D6A4F to 0xFFB7E4C7, 0xFF5A189A to 0xFFE0AAFF,
            0xFFBC6C25 to 0xFFFEFAE0, 0xFF1D3557 to 0xFFE63946, 0xFF006D77 to 0xFFEDF6F9, 0xFF3D405B to 0xFFF2CC8F)
        pairs.mapIndexed { i, (a, b) ->
            val bmp = Bitmap.createBitmap(300, 300, Bitmap.Config.ARGB_8888); val cv = Canvas(bmp)
            val p = Paint(Paint.ANTI_ALIAS_FLAG)
            p.shader = LinearGradient(0f, 0f, 300f, 300f, a.toInt(), b.toInt(), Shader.TileMode.CLAMP); cv.drawRect(0f, 0f, 300f, 300f, p)
            p.shader = null; p.color = b.toInt(); p.alpha = 150; cv.drawCircle(90f + i * 18, 200f - i * 12, 70f, p)
            p.color = a.toInt(); p.alpha = 170; cv.drawCircle(210f - i * 9, 120f + i * 10, 46f, p)
            val f = File(ui.activity.cacheDir, "cv$i.png"); f.outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
            f.toURI().toString()
        }
    }
    private val names = listOf("凌晨四点的海" to "南岸乐队", "慢车" to "林小满", "Paper Planes" to "Northern Lights", "旧城雨" to "陈默",
        "十二月的信" to "林小满", "Slow Motion" to "The Harbour", "夏夜散步指南" to "南岸乐队", "没寄出的明信片" to "陈默",
        "山那边" to "白桦树", "Afterglow" to "Northern Lights", "候鸟" to "白桦树", "一首名字特别长的歌曲用来看它怎样截断显示" to "The Harbour")
    private val songs by lazy {
        List(48) { i ->
            val (t, a) = names[i % names.size]
            TrackItem("s$i", if (i < names.size) t else "$t ${i / names.size + 1}", a, listOf("海岸线", "冬日来信", "Harbour Tapes", "北方以北")[i % 4],
                (180 + i * 7 % 120) * 1000L, uri = "file:///storage/emulated/0/${if (i % 3 == 0) "Download" else "Music/收藏"}/$i.flac",
                coverUri = covers[i % covers.size], format = if (i % 3 == 0) "MP3" else "FLAC", sampleRateHz = if (i % 5 == 0) 96_000 else 44_100, addedAt = 1_000L)
        }
    }
    private val lists by lazy {
        listOf("通勤路上" to 48, "写代码专用" to 126, "睡前" to 32, "跑步 170" to 40, "周末大扫除" to 27).mapIndexed { i, (n, k) ->
            PlaylistItem("p$i", n, trackCount = k, coverUri = covers[(i + 2) % 8], pinnedAt = if (i == 0) 1L else 0L)
        }
    }
    private val base by lazy {
        MainUiState(libraryReady = true, sourcesReady = true, localTracks = songs, playlists = lists, favoriteTracks = songs.take(18),
            favoriteKeys = songs.take(18).mapTo(HashSet()) { it.identityKey }, recentTracks = songs.take(30))
    }

    private fun page(tab: MainTab?, dark: Boolean = false, content: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(if (dark) ThemePreference.DARK else ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    content()
                    if (tab != null) CapsuleBottomBar(tab, {}, Modifier.align(Alignment.BottomCenter), track = songs[1], hasLocalTracks = true, isPlaying = true, progress = { .3f })
                }
            }
        }
        load()
    }
    private fun load() { repeat(8) { screen.settle(); Thread.sleep(150) } }

    // A true shuffle permutation over the first 24 songs — not the identity order — so the
    // queue-shuffle shot actually proves the list reorders to it (notes/queue.md queue-2shuffle).
    private val shuffleOrder = List(24) { (it * 7 + 1) % 24 } // the order drawn in out/queue-2shuffle.png

    /** 稿里队列弹层后面是音乐库页。 */
    @androidx.compose.runtime.Composable private fun Behind() = com.markio520.cloudymusic.ui.screens.LibraryScreen(
        base, "s1", true, 100.dp, {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
        onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {}, onPinPlaylist = {},
    )

    private fun queue(mode: PlayMode, currentIndex: Int, name: String, interact: () -> Unit = {}) {
        val q = songs.take(24)
        page(MainTab.LIBRARY) {
            Behind()
            EnhancedQueueSheet(
                PlaybackUiState(
                    currentTrack = q[currentIndex], queue = q, currentIndex = currentIndex, isPlaying = true, playMode = mode,
                    durationMs = 200_000L, queueTotalDurationMs = q.sumOf { it.durationMs },
                    shuffleOrder = if (mode == PlayMode.SHUFFLE) shuffleOrder else emptyList(),
                ),
                {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {},
            )
        }
        val queueSheet = ShadowDialog.getLatestDialog().window!!.decorView
        interact()
        // ⋯ 菜单是叠在队列弹层上的另一个窗口，两个都画。
        val top = ShadowDialog.getLatestDialog().window!!.decorView
        screen.shot(name, *listOf(queueSheet, top).distinct().toTypedArray())
    }

    @Test fun queueNormal() = queue(PlayMode.SEQUENTIAL, 1, "queue-normal")

    @Test fun queueShuffle() {
        queue(PlayMode.SHUFFLE, 1, "queue-shuffle")
    }

    @Test fun queueShuffleOriginalToggle() {
        // Tapping "看原顺序" swaps the control to "按原顺序排列" / "看随机顺序" and the list falls back
        // to the plain queue order — proves the toggle is stateful, not a static one-way link.
        queue(PlayMode.SHUFFLE, 1, "queue-shuffle-original") {
            ui.onNodeWithContentDescription("看原顺序").performClick(); load()
        }
    }

    @Test fun queueBatch() {
        queue(PlayMode.SEQUENTIAL, 1, "queue-batch") {
            ui.onNodeWithContentDescription("批量管理").performClick(); load()
            listOf("Paper Planes", "十二月的信", "Slow Motion").forEach { ui.onNodeWithText(it).performClick() }; load()
        }
    }

    @Test fun queueReorder() {
        queue(PlayMode.SEQUENTIAL, 1, "queue-reorder") {
            ui.onNodeWithContentDescription("调整顺序").performClick(); load()
            // Hold 「Slow Motion」 two rows up, as drawn in out/queue-4reorder.png.
            ui.mainClock.autoAdvance = false // the drag keeps a frame loop running until release
            ui.onAllNodesWithContentDescription("拖动调整顺序", useUnmergedTree = true)[5].performTouchInput {
                down(center); repeat(8) { moveBy(Offset(0f, -16.dp.toPx())) }
            }
            ui.mainClock.advanceTimeBy(600)
        }
    }

    /** out/queue-5remove.png: one song just removed (撤销 strip) and the next row held half-way through a swipe. */
    @Test fun queueRemove() {
        val q = songs.take(24)
        var state by mutableStateOf(PlaybackUiState(currentTrack = q[1], queue = q, currentIndex = 1, isPlaying = true,
            durationMs = 200_000L, queueTotalDurationMs = q.sumOf { it.durationMs }))
        page(MainTab.LIBRARY) {
            Behind()
            EnhancedQueueSheet(state, {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {})
        }
        val rest = q.filterIndexed { i, _ -> i != 2 }
        ui.runOnIdle { state = state.copy(queue = rest, queueTotalDurationMs = rest.sumOf { it.durationMs }, queueUndo = QueueUndo("已移除《Paper Planes》", 1L)) }
        load()
        ui.onNodeWithText("十二月的信").performTouchInput {
            down(center); moveBy(Offset(-viewConfiguration.touchSlop, 0f)); moveBy(Offset(-96.dp.toPx(), 0f))
        }
        screen.settle()
        screen.shot("queue-5remove", ShadowDialog.getLatestDialog().window!!.decorView)
    }

    @Test fun queueMenu() {
        queue(PlayMode.SEQUENTIAL, 1, "queue-menu") {
            ui.onNodeWithContentDescription("队列操作").performClick(); load()
        }
        screen.shot("queue-menu-sheet", ShadowDialog.getLatestDialog().window!!.decorView)
    }

    private fun mine(st: MainUiState, name: String, dark: Boolean = false) {
        val now = System.currentTimeMillis()
        val ev = List(40) { i -> ListeningEvent("e$i", "s${i % 9}", "t", "a", startedAtMs = now - i * 7L * 3_600_000L, effectiveDurationMs = 540_000L + i * 9000L, trackDurationMs = 600_000L, completed = true) }
        page(MainTab.MINE, dark) { MineScreen(st, 100.dp, {}, {}, {}, {}, {}, {}, listeningEvents = ev, downloadedCount = 26, activeDownloadCount = 2) }
        screen.shot(name)
    }
    @Test fun mineOffline() = mine(base, "mine-offline")
    @Test fun mineConnected() = mine(
        base.copy(
            cloudDevice = CloudDevice(base = "https://example.invalid", token = "t", library = "fam"),
            accountProfile = AccountProfile(
                userId = "u1", nickname = "小满", username = "fam", hasPassword = true, admin = false,
                joinedAt = 0L, deviceLimit = 5, deviceCount = 2, onlineCount = 1, approvalMode = "auto",
                allowSelfRemove = true, allowPassword = true, currentDeviceHash = "h", currentDeviceName = "本机",
                pendingApprovals = emptyList(),
            ),
        ),
        "mine-connected",
    )
    @Test fun mineDark() = mine(base, "mine-dark", true)
}
