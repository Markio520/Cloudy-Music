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
import com.markio520.cloudymusic.ui.components.FloatingMiniPlayer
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

/**
 * 歌单详情, one shot per draft (detail-top, -scrolled, -menu, -sort, -batch, -reorder) with the draft's data:
 * 48 songs, 8 covers, first 18 liked, 第 2 首 playing. Not part of the app.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineAfterDetailShots {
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
            TrackItem("s$i", if (i < names.size) t else "$t ${i / names.size + 1}", a,
                listOf("海岸线", "冬日来信", "Harbour Tapes", "北方以北")[i % 4],
                (180 + i * 7 % 120) * 1000L, uri = "file:///storage/emulated/0/Music/收藏/$i.flac",
                coverUri = covers[i % covers.size], format = if (i % 3 == 0) "MP3" else "FLAC",
                sampleRateHz = if (i % 5 == 0) 96_000 else 44_100, addedAt = 1_000L)
        }
    }
    private val playlist by lazy { PlaylistItem("p0", "通勤路上", trackCount = songs.size) }
    private val otherLists by lazy { listOf(
        PlaylistItem("p1", "写代码专用", trackCount = 126, coverUri = covers[1]),
        PlaylistItem("p2", "睡前", trackCount = 32, coverUri = covers[2]),
    ) }
    private val favorites by lazy { songs.take(18).mapTo(HashSet()) { it.identityKey } }

    private fun page(content: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    content()
                    FloatingMiniPlayer(songs[1], true, { .3f }, {}, {}, {}, {}, Modifier.align(Alignment.BottomCenter))
                }
            }
        }
        load()
    }
    private fun load() { repeat(8) { screen.settle(); Thread.sleep(150) } }

    private fun detail(meta: PlaylistExtraMeta? = null, imported: Boolean = false) = page {
        PlaylistDetailScreen(
            playlist, null, songs, favorites, true, "s1", true, 96.dp, {}, songs, { _, _ -> }, { _, _ -> },
            { _, _ -> }, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
            playlistMeta = meta,
            hasImportRecord = imported,
            onTogglePinPlaylist = { _, _ -> },
            onEditDescription = { _, _ -> },
            onPickCustomCover = {},
            onResetCover = {},
            onSaveOrder = {},
            onDuplicatePlaylist = { _, _ -> },
            onDeduplicatePlaylist = {},
            onOpenImportManage = {},
            onAppendAllToQueue = {},
            onRequestExportSheet = { _, _, _, _ -> },
            onBatchFavorite = {},
            onBatchAddToPlaylist = { _, _ -> },
            onBatchDownload = {},
            onBatchRemoveFromPlaylist = { _, _ -> },
            onOpenTrackActions = {},
            playlists = listOf(playlist) + otherLists,
            onMergePlaylist = { _, _ -> },
            onMoveToPlaylist = { _, _, _ -> },
        )
    }

    private fun menu(item: String? = null) {
        ui.onNodeWithContentDescription("更多").performClick(); load()
        if (item != null) { ui.onNodeWithText(item).performClick(); load() }
    }
    private fun sheet(name: String) = screen.shot(name, ShadowDialog.getLatestDialog().window!!.decorView)
    private fun list() = ui.onAllNodes(hasScrollToIndexAction()).onFirst()
    /** Puts the item at [index] [below] dp under the top of the list. */
    private fun scrollTo(index: Int, below: Int = 0) {
        list().performScrollToIndex(index); load()
        if (below != 0) list().performSemanticsAction(androidx.compose.ui.semantics.SemanticsActions.ScrollBy) { it(0f, -below * 2f) }
        load()
    }

    @Test fun detailTop() {
        detail()
        screen.shot("detail-top")
    }

    /** 第 13 首 right under the pinned play bar (items: header, gap, bar, gap, songs). */
    @Test fun detailScrolled() {
        detail()
        scrollTo(16, below = 48)
        screen.shot("detail-scrolled")
    }

    @Test fun detailMenu() {
        detail()
        menu()
        sheet("detail-menu")
    }

    /** The two conditional rows: 恢复默认封面 and 管理导入记录. */
    @Test fun detailMenuConditionalRows() {
        detail(PlaylistExtraMeta(playlistId = "p0", customCoverUri = covers[3], pinned = true), imported = true)
        menu()
        sheet("detail-menu-extra")
    }

    @Test fun detailSort() {
        detail()
        menu("排序")
        sheet("detail-sort-default")
        // Draft state 2: 歌手 (picking closes the panel), reopened and turned around with the button.
        ui.onNodeWithText("歌手").performClick(); load()
        menu("排序")
        ui.onNodeWithText("正序").performClick(); load()
        sheet("detail-sort")
    }

    /** Scrolled to 第 13 首, with 第 17 首 held and dragged a little by its handle. */
    @Test fun detailReorder() {
        detail()
        menu("调整顺序")
        screen.shot("detail-reorder-top")
        scrollTo(12)
        val handle = ui.onAllNodesWithContentDescription("拖动调整顺序")[4]
        // A held row keeps asking for frames (edge scrolling), so the clock is stepped by hand until it is let go.
        ui.mainClock.autoAdvance = false
        handle.performTouchInput { down(center); moveBy(androidx.compose.ui.geometry.Offset(0f, -14f)) }
        ui.mainClock.advanceTimeBy(300)
        screen.shot("detail-reorder")
        handle.performTouchInput { up() }
        ui.mainClock.autoAdvance = true
    }

    @Test fun detailBatch() {
        detail()
        menu("多选")
        scrollTo(13)
        listOf("慢车 2", "Paper Planes 2", "Slow Motion 2").forEach { ui.onNodeWithText(it).performClick() }
        load()
        screen.shot("detail-batch")
    }
}
