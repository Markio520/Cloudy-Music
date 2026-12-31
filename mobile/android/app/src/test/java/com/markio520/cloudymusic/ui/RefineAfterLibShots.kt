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
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.screens.LibraryScreen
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
 * Batch 2 精修: AFTER state of every 音乐库 sub-page touched (歌曲/专辑/歌手/文件夹/多选/歌单菜单/歌单排序),
 * synthetic songs and covers. Structure mirrors [RefineNowShots]; not part of the app.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineAfterLibShots {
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
            val f = File(ui.activity.cacheDir, "acv$i.png"); f.outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
            System.getProperty("cloudy.shots").orEmpty().takeIf { it.isNotEmpty() }?.let { f.copyTo(File(it, "acover$i.png"), true) }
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
                coverUri = covers[i % covers.size], format = if (i % 3 == 0) "MP3" else "FLAC", sampleRateHz = if (i % 5 == 0) 96_000 else 44_100,
                // 默认是「现在」，会让按添加时间的顺序随机器快慢变。
                addedAt = 1_000L)
        }
    }
    private val lists by lazy {
        listOf("通勤路上" to 48, "写代码专用" to 126, "睡前" to 32, "跑步 170" to 40, "周末大扫除" to 27).mapIndexed { i, (n, k) ->
            PlaylistItem("p$i", n, trackCount = k, coverUri = covers[(i + 2) % 8], pinnedAt = if (i == 0) 1L else 0L)
        }
    }
    private val base by lazy {
        MainUiState(libraryReady = true, sourcesReady = true, localTracks = songs, playlists = lists, favoriteTracks = songs.take(18),
            favoriteKeys = songs.take(18).mapTo(HashSet()) { it.identityKey }, recentTracks = songs.take(30),
            // 稿里后两个歌单是导入的（只为看清分组）。
            playlistImportRecords = listOf("p3", "p4").associateWith { PlaylistImportRecord(it, "示例", "m3u", 0L, 0, 0, 0, 0, 0, emptyList()) })
    }

    private fun page(tab: MainTab?, content: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    content()
                    if (tab != null) CapsuleBottomBar(tab, {}, Modifier.align(Alignment.BottomCenter), track = songs[1], hasLocalTracks = true, isPlaying = true, progress = { .3f })
                }
            }
        }
        load()
    }
    private fun load() { repeat(8) { ui.mainClock.advanceTimeBy(200); screen.settle(); Thread.sleep(150) } }

    @Composable private fun Library() = LibraryScreen(
        base, "s1", true, 100.dp, {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
        onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {}, onPinPlaylist = {},
    )

    @Test fun afterPlaylists() {
        page(MainTab.LIBRARY) { Library() }
        screen.shot("lib-playlists")
    }

    @Test fun afterPlaylistMenu() {
        page(MainTab.LIBRARY) { Library() }
        ui.onAllNodesWithContentDescription("歌单操作").onFirst().performClick(); load()
        screen.shot("lib-playlist-menu", ShadowDialog.getLatestDialog().window!!.decorView)
    }

    @Test fun afterPlaylistSort() {
        page(MainTab.LIBRARY) { Library() }
        ui.onNodeWithContentDescription("歌单排序，当前最近更新", substring = true).performClick(); load()
        screen.shot("lib-playlist-sort", ShadowDialog.getLatestDialog().window!!.decorView)
    }

    @Test fun afterSongs() {
        page(MainTab.LIBRARY) { Library() }
        ui.onNodeWithText("歌曲").performClick(); load()
        screen.shot("lib-songs")
    }

    @Test fun afterSongsScrolled() {
        page(MainTab.LIBRARY) { Library() }
        ui.onNodeWithText("歌曲").performClick(); load()
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(2); load() // 稿停在「候鸟」开头
        screen.shot("lib-songs-scrolled")
    }

    @Test fun afterAlbums() {
        page(MainTab.LIBRARY) { Library() }
        ui.onNodeWithText("专辑").performClick(); load()
        screen.shot("lib-albums")
    }

    @Test fun afterArtists() {
        page(MainTab.LIBRARY) { Library() }
        ui.onNodeWithText("歌手").performClick(); load()
        screen.shot("lib-artists")
    }

    @Test fun afterFolders() {
        page(MainTab.LIBRARY) { Library() }
        ui.onNodeWithText("文件夹").performClick(); load()
        screen.shot("lib-folders")
    }

    @Test fun afterBatch() {
        page(MainTab.LIBRARY) { Library() }
        ui.onNodeWithText("歌曲").performClick(); load()
        ui.onNodeWithContentDescription("多选").performClick(); load()
        // 稿里勾了 3 首。
        listOf("Afterglow 2", "候鸟", "旧城雨").forEach { ui.onNodeWithText(it).performClick(); load() }
        screen.shot("lib-batch")
    }

    @Test fun afterSortFilter() {
        page(MainTab.LIBRARY) { Library() }
        ui.onNodeWithText("歌曲").performClick(); load()
        ui.onNodeWithText("添加时间", substring = true).performClick(); load()
        screen.shot("lib-sort", ShadowDialog.getLatestDialog().window!!.decorView)
    }
}
