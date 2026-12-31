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
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog
import java.io.File

/** Current look of the five pages, synthetic songs and covers. Not part of the app. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineNowShots {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    @get:Rule val outputDir = BeforeShotsDir()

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
            System.getProperty("cloudy.shots").orEmpty().takeIf { it.isNotEmpty() }?.let { f.copyTo(File(it, "cover$i.png"), true) }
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
                    else FloatingMiniPlayer(songs[1], true, { .3f }, {}, {}, {}, {}, Modifier.align(Alignment.BottomCenter))
                }
            }
        }
        load()
    }
    private fun load() { repeat(8) { screen.settle(); Thread.sleep(150) } }

    @Composable private fun Library() = LibraryScreen(
        base, "s1", true, 100.dp, {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
        onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {}, onPinPlaylist = {},
    )
    @Test fun library() {
        page(MainTab.LIBRARY) { Library() }
        screen.shot("lib-playlists")
        for ((label, file) in listOf("歌曲" to "lib-songs", "专辑" to "lib-albums", "歌手" to "lib-artists", "文件夹" to "lib-folders")) {
            ui.onNodeWithText(label).performClick(); load(); screen.shot(file)
        }
        ui.onNodeWithText("歌曲").performClick(); load()
        ui.onNodeWithContentDescription("多选").performClick(); load()
        ui.onNodeWithText("Afterglow").performClick(); load(); screen.shot("lib-batch")
        ui.onNodeWithContentDescription("退出多选").performClick(); load()
        ui.onNodeWithText("添加时间", substring = true).performClick(); load()
        screen.shot("lib-sort", ShadowDialog.getLatestDialog().window!!.decorView)
    }
    @Test fun librarySwipedAndPlaylistMenu() {
        page(MainTab.LIBRARY) { Library() }
        ui.onAllNodesWithContentDescription("歌单操作").onFirst().performClick(); load()
        screen.shot("lib-playlist-menu", ShadowDialog.getLatestDialog().window!!.decorView)
    }

    private fun search(st: MainUiState, name: String, sub: Boolean = false) {
        page(if (sub) null else MainTab.SEARCH) {
            SearchScreen(st, "s1", true, 100.dp, null, {}, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, onOpenTrackActions = {}, discoveryContext = DiscoveryContext(songs))
        }
        if (st.searchQuery.isNotEmpty()) {
            // The projection only lands after an interaction here: open the filter sheet and close it again.
            ui.onNodeWithContentDescription("筛选", substring = true).performClick(); load()
            ui.onNodeWithText("完成").performClick(); load(); load()
        }
        load(); screen.shot(name)
    }
    @Test fun searchHome() = search(base.copy(searchHistory = listOf("林小满", "旧城雨", "Northern Lights", "海岸线", "适合夜里听的")), "search-home")
    @Test fun searchResult() {
        search(base.copy(searchQuery = "林小满", submitted = true, sourcePacks = listOf(InstalledSourcePack("demo", "示例音源", "1", "", "", "", enabled = true)), remoteSearchResults = List(6) { i ->
            songs[i].copy(identityKey = "r$i", title = names[(i + 3) % 12].first, artist = "林小满", uri = "", rawSourceJson = "{}", sourceId = "demo")
        }), "search-result")
    }
    @Test fun searchFilter() {
        search(base.copy(searchQuery = "林小满", submitted = true, searchScope = SearchScope.LOCAL), "search-local")
        ui.onNodeWithContentDescription("筛选", substring = true).performClick(); load()
        screen.shot("search-filter", ShadowDialog.getLatestDialog().window!!.decorView)
    }

    private fun detail() = page(null) {
        PlaylistDetailScreen(lists[0], null, songs, base.favoriteKeys, true, "s1", true, 96.dp, {}, songs, { _, _ -> }, { _, _ -> },
            { _, _ -> }, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
            playlistMeta = null, onTogglePinPlaylist = { _, _ -> }, onEditDescription = { _, _ -> }, onPickCustomCover = {}, onSaveOrder = {},
            onDuplicatePlaylist = { _, _ -> }, onDeduplicatePlaylist = {}, onAppendAllToQueue = {}, onRequestExportSheet = { _, _, _, _ -> },
            onBatchFavorite = {}, onBatchAddToPlaylist = { _, _ -> }, onBatchDownload = {}, onBatchRemoveFromPlaylist = { _, _ -> }, onOpenTrackActions = {},
            playlists = lists, onMergePlaylist = { _, _ -> })
    }
    @Test fun detailPage() {
        detail(); screen.shot("detail")
        ui.onNodeWithContentDescription("更多").performClick(); load()
        screen.shot("detail-menu", ShadowDialog.getLatestDialog().window!!.decorView)
    }
    @Test fun detailReorder() {
        detail()
        ui.onNodeWithContentDescription("更多").performClick(); load()
        ui.onNodeWithText("调整顺序").performClick(); load(); screen.shot("detail-reorder")
    }
    @Test fun detailBatch() {
        detail()
        ui.onNodeWithContentDescription("更多").performClick(); load()
        ui.onNodeWithText("多选").performClick(); load(); screen.shot("detail-batch")
    }
    @Test fun detailScrolled() {
        detail()
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(14); load(); screen.shot("detail-scrolled")
    }

    private fun queue(mode: PlayMode, name: String, menu: Boolean = false) {
        val q = songs.take(24)
        page(MainTab.LIBRARY) {
            Library()
            EnhancedQueueSheet(PlaybackUiState(currentTrack = q[1], queue = q, currentIndex = 1, isPlaying = true, playMode = mode, durationMs = 200_000L,
                queueTotalDurationMs = q.sumOf { it.durationMs }, shuffleOrder = q.indices.map { (it * 7 + 1) % 24 }), {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {})
        }
        val sheet = ShadowDialog.getLatestDialog().window!!.decorView
        if (menu) { ui.onNodeWithContentDescription("队列操作").performClick(); load(); screen.shot(name, sheet, ShadowDialog.getLatestDialog().window!!.decorView) }
        else screen.shot(name, sheet)
    }
    @Test fun queueBatch() {
        queue(PlayMode.SEQUENTIAL, "queue")
        val sheet = ShadowDialog.getLatestDialog().window!!.decorView
        ui.onNodeWithContentDescription("队列操作").performClick(); load()
        ui.onNodeWithText("批量管理").performClick(); load(); screen.shot("queue-batch", sheet)
    }
    @Test fun queueSeq() = queue(PlayMode.SEQUENTIAL, "queue")
    @Test fun queueShuffle() = queue(PlayMode.SHUFFLE, "queue-shuffle")
    @Test fun queueMenu() = queue(PlayMode.SEQUENTIAL, "queue-menu", true)

    private fun mine(st: MainUiState, name: String, dark: Boolean = false) {
        val now = System.currentTimeMillis()
        val ev = List(40) { i -> ListeningEvent("e$i", "s${i % 9}", "t", "a", startedAtMs = now - i * 7L * 3_600_000L, effectiveDurationMs = 540_000L + i * 9000L, trackDurationMs = 600_000L, completed = true) }
        page(MainTab.MINE, dark) { MineScreen(st, 100.dp, {}, {}, {}, {}, {}, {}, listeningEvents = ev, downloadedCount = 26, activeDownloadCount = 2) }
        screen.shot(name)
    }
    @Test fun mineOffline() = mine(base, "mine")
    @Test fun mineDark() = mine(base, "mine-dark", true)
}
