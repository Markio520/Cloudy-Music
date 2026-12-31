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
import com.markio520.cloudymusic.data.download.*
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

/** The downloads page after the confirmed redesign, synthetic data. Not part of the app. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineAfterDownloadShots {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    @org.junit.Before fun storage() {
        // Synthetic phone storage so the strip has its usual three figures.
        org.robolectric.shadows.ShadowStatFs.registerStats("/data", 31_250_000, 12_000_000, 12_000_000)
    }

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
        "山那边" to "白桦树", "一首名字特别长的歌曲用来看它怎样截断显示" to "The Harbour")
    private val mb = 1024L * 1024L
    private fun task(i: Int, status: DownloadStatus, done: Float, total: Long = 31 * mb, error: String = "") = names[i % names.size].let { (t, a) ->
        DownloadTask("t$i", "k$i", t, a, coverUri = covers[i % 8], status = status, totalBytes = total, downloadedBytes = (total * done).toLong(),
            progress = done, speedBytesPerSec = if (status == DownloadStatus.DOWNLOADING) 2 * mb + 300_000 else 0L, errorMessage = error,
            format = if (i % 3 == 0) "MP3" else "FLAC")
    }
    private val active by lazy {
        listOf(task(0, DownloadStatus.DOWNLOADING, .62f), task(1, DownloadStatus.DOWNLOADING, .18f, 42 * mb), task(2, DownloadStatus.QUEUED, 0f, 28 * mb),
            task(3, DownloadStatus.PAUSED, .4f, 35 * mb), task(4, DownloadStatus.FAILED, 0f, 30 * mb, "网络连接超时"))
    }
    private val done by lazy { List(14) { task(it + 2, DownloadStatus.COMPLETED, 1f, (9 + it * 7 % 30) * mb).copy(id = "d$it", title = names[(it + 2) % names.size].first + if (it >= 10) " 2" else "") } }
    private val stats = CacheStats(coverCacheBytes = 86 * 1024L * 1024L, playbackTempCacheBytes = 342 * 1024L * 1024L, totalCacheBytes = 428 * 1024L * 1024L,
        offlineCoverBytes = 12 * 1024L * 1024L, backgroundBytes = 4 * 1024L * 1024L, streamCacheBytes = 300 * 1024L * 1024L, backupBytes = 6 * 1024L * 1024L, externalAudioBytes = 30 * 1024L * 1024L)

    private fun page(tasks: List<DownloadTask>, prompt: Boolean = false, cache: Boolean = false) {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    DownloadsScreen(tasks, DownloadSettings(), stats, MobileDataPromptState(prompt, if (prompt) 3 else 0), {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {},
                        bottomContentPadding = 96.dp, startWithCache = cache)
                    FloatingMiniPlayer(TrackItem("s1", "慢车", "林小满", "冬日来信", 200_000L, uri = "file:///x.flac", coverUri = covers[1]), true, { .3f }, {}, {}, {}, {}, Modifier.align(Alignment.BottomCenter))
                }
            }
        }
        load()
    }
    private fun load() { repeat(8) { screen.settle(); Thread.sleep(150) } }
    private fun sheet() = ShadowDialog.getLatestDialog().window!!.decorView

    private fun settingsGone() = ui.onNodeWithContentDescription("下载设置").assertDoesNotExist()
    private fun toEnd() { ui.onNode(hasScrollToNodeAction()).performScrollToNode(hasText("手机存储")); load() }
    private fun press(description: String) { ui.onNodeWithContentDescription(description).performClick(); load() }
    private fun tap(text: String) { ui.onAllNodesWithText(text, substring = true).onFirst().performClick(); load() }

    @Test fun activeList() { page(active + done); screen.shot("dl-active") }
    /** Nothing running: the page opens on what has finished. */
    @Test fun openWithNothingRunning() { page(done); screen.shot("dl-open-no-active") }
    @Test fun activeEmpty() { page(done); tap("下载中 · 0"); screen.shot("dl-active-empty") }
    @Test fun nothingAtAll() { page(emptyList()); screen.shot("dl-empty") }
    @Test fun completedList() { completed(); screen.shot("dl-done") }
    @Test fun completedScrolled() { completed(); toEnd(); screen.shot("dl-done-scrolled") }
    @Test fun completedSearch() { completed(); press("搜索下载"); screen.shot("dl-done-search") }
    @Test fun completedBatch() { completed(); press("多选"); tap("旧城雨"); screen.shot("dl-done-batch") }
    @Test fun batchDelete() { completed(); press("多选"); tap("旧城雨"); tap("十二月的信"); press("删除所选"); screen.shot("dl-batch-delete", sheet()) }
    @Test fun batchDeleteFiles() {
        completed(); press("多选"); tap("旧城雨"); tap("十二月的信"); press("删除所选"); tap("连本地文件一起删"); screen.shot("dl-batch-delete-files", sheet())
    }
    @Test fun cachePage() { page(active + done, cache = true); settingsGone(); screen.shot("dl-cache") }
    private fun completed() { page(active + done); tap("已完成 · 14") }
}
