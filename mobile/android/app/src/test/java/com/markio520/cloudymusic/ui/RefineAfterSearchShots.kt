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
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.ui.components.CapsuleBottomBar
import com.markio520.cloudymusic.ui.screens.SearchScreen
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
 * 精修 batch 2 (confirmed, real code -- not mockups): rendered AFTER states for the 搜索 page only.
 * Range selector is confirmed design C: 全部/本地/在线 tabs live on the title row next to "搜索".
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineAfterSearchShots {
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
    private val base by lazy {
        MainUiState(libraryReady = true, sourcesReady = true, localTracks = songs, favoriteTracks = songs.take(18),
            favoriteKeys = songs.take(18).mapTo(HashSet()) { it.identityKey }, recentTracks = songs.take(30))
    }

    private fun page(content: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    content()
                    CapsuleBottomBar(MainTab.SEARCH, {}, Modifier.align(Alignment.BottomCenter), track = songs[1], hasLocalTracks = true, isPlaying = true, progress = { .3f })
                }
            }
        }
        load()
    }
    // 本地结果要过 150ms 防抖（走 Compose 测试时钟，空闲时不会自己前进）再在后台线程计算。
    private fun load() { repeat(8) { ui.mainClock.advanceTimeBy(200); screen.settle(); Thread.sleep(150) } }

    private fun search(st: MainUiState, name: String) {
        page {
            SearchScreen(st, "s1", true, 100.dp, null, {}, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, onOpenTrackActions = {}, discoveryContext = DiscoveryContext(songs))
        }
        load(); screen.shot(name)
    }

    @Test fun searchHome() = search(
        base.copy(searchHistory = listOf("林小满", "旧城雨", "Northern Lights", "海岸线", "适合夜里听的")),
        "search-home",
    )

    @Test fun searchHomeEdit() {
        page {
            SearchScreen(
                base.copy(searchHistory = listOf("林小满", "旧城雨", "Northern Lights", "海岸线", "适合夜里听的")),
                "s1", true, 100.dp, null, {}, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, onOpenTrackActions = {},
                discoveryContext = DiscoveryContext(songs),
            )
        }
        ui.onNodeWithText("编辑").performClick(); load()
        screen.shot("search-home-edit")
    }

    @Test fun searchAll() = search(
        base.copy(
            searchQuery = "林小满", submitted = true, searchScope = SearchScope.ALL,
            sourcePacks = listOf(InstalledSourcePack("demo", "示例音源", "1", "", "", "", enabled = true)),
            remoteSearchResults = List(6) { i ->
                songs[i].copy(identityKey = "r$i", title = names[(i + 3) % 12].first, artist = "林小满", uri = "", rawSourceJson = "{}", sourceId = "demo", format = "MP3", sampleRateHz = 44_100)
            },
        ),
        "search-all",
    )

    @Test fun searchAllBeforeOnline() = search(
        base.copy(
            searchQuery = "林小满", submitted = false, searchScope = SearchScope.ALL,
            sourcePacks = listOf(InstalledSourcePack("demo", "示例音源", "1", "", "", "", enabled = true)),
        ),
        "search-all-before-online",
    )

    @Test fun searchLocal() = search(
        base.copy(searchQuery = "林小满", submitted = false, searchScope = SearchScope.LOCAL),
        "search-local",
    )

    @Test fun searchFilter() {
        val st = base.copy(searchQuery = "林小满", submitted = true, searchScope = SearchScope.LOCAL)
        page {
            SearchScreen(st, "s1", true, 100.dp, null, {}, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, {}, {}, {}, {}, onOpenTrackActions = {}, discoveryContext = DiscoveryContext(songs))
        }
        load()
        ui.onNodeWithContentDescription("筛选", substring = true).performClick(); load()
        screen.shot("search-filter", ShadowDialog.getLatestDialog().window!!.decorView)
    }
}
