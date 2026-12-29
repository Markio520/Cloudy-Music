package com.markio520.cloudymusic.ui

import android.app.Application
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.ui.screens.SearchScreen
import com.markio520.cloudymusic.ui.components.SheetTrackHeader
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.performClick
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.audio.DuplicateCategory
import com.markio520.cloudymusic.data.audio.SmartDuplicateGroup
import com.markio520.cloudymusic.data.download.CacheStats
import com.markio520.cloudymusic.data.download.DownloadSettings
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.MobileDataPromptState
import com.markio520.cloudymusic.data.local.TrackAudioDetails
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.screens.DownloadsScreen
import com.markio520.cloudymusic.ui.screens.PlaylistImportManageScreen
import com.markio520.cloudymusic.ui.screens.RecentPlaysScreen
import com.markio520.cloudymusic.ui.screens.SmartDuplicateManagerScreen
import com.markio520.cloudymusic.ui.screens.TrackDetailSheet
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

private const val NARROW = "zh-rCN-w320dp-h700dp-port-xhdpi"
private const val PHONE = "zh-rCN-w393dp-h852dp-port-xhdpi"
/** Robolectric reads a method's fontScale of exactly 1 as unset and keeps the class's 2. */
private const val NORMAL_TEXT = 1.001f
private const val LONG = "晴天（二〇〇三年叶惠美专辑重制纪念版超长歌名现场录音）"

/**
 * A song title is at most 12 characters wide and the quality tag follows it. When large text or a narrow
 * screen would squeeze a longer title under 6 characters, the tag ends the artist line instead.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = NARROW, fontScale = 2f)
class TitleBadgeTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    private fun song(title: String = LONG) = TrackItem(
        "1", title, "周杰伦", "叶惠美", 269_000L, uri = "file:///Music/1.flac", format = "FLAC", sampleRateHz = 96_000,
    )

    private fun show(content: @Composable () -> Unit) {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background).statusBarsPadding()) { content() }
            }
        }
        screen.settle()
    }

    private fun node(text: String) = compose.onAllNodesWithText(text, useUnmergedTree = true).onFirst()

    private fun layout(text: String): TextLayoutResult {
        val results = mutableListOf<TextLayoutResult>()
        node(text).fetchSemanticsNode().config[SemanticsActions.GetTextLayoutResult].action!!(results)
        return results.single()
    }

    private fun bounds(text: String) = node(text).fetchSemanticsNode().boundsInRoot

    private fun assertWholeBadge(badge: String) {
        node(badge).assertIsDisplayed()
        val b = bounds(badge)
        // didOverflowWidth also reports unused paragraph width, so check the drawn line instead.
        val drawn = layout(badge)
        assertFalse("$badge is cut", drawn.isLineEllipsized(0) || drawn.getLineRight(0) > b.width + 1f || drawn.getLineEnd(0) < badge.length)
    }

    private fun assertTitleLine(title: String, badge: String) {
        assertWholeBadge(badge)
        node(title).assertIsDisplayed()
        val t = bounds(title)
        val b = bounds(badge)
        assertTrue("$badge $b does not follow the title $t", b.left >= t.right && b.center.y in t.top..t.bottom)
        assertEquals("the title is one line", 1, layout(title).lineCount)
    }

    /** The badge ends the artist line, leaving the whole row to the title. */
    private fun assertArtistLine(title: String, badge: String, artist: String = "周杰伦") {
        assertWholeBadge(badge)
        node(title).assertIsDisplayed()
        val t = bounds(title)
        val a = bounds(artist)
        val b = bounds(badge)
        assertTrue("$badge $b is not under the title $t", b.top >= t.bottom - 1f)
        assertTrue("$badge $b does not end the artist line $a", b.left >= a.right && b.center.y in a.top..a.bottom)
        assertTrue("the artist is gone", a.width > 0f)
        assertEquals("the title is one line", 1, layout(title).lineCount)
    }

    private fun task(title: String, status: DownloadStatus) = DownloadTask(
        "a", "k", title, "周杰伦", status = status, totalBytes = 31_000_000L,
        errorMessage = if (status == DownloadStatus.FAILED) "无法连接到服务器" else "",
    )

    private fun downloads(task: DownloadTask) = show {
        DownloadsScreen(
            listOf(task), DownloadSettings(), CacheStats(), MobileDataPromptState(),
            {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {},
        )
    }

    private fun download(title: String, status: DownloadStatus, shot: String, moved: Boolean = false) {
        val task = task(title, status)
        downloads(task)
        if (status == DownloadStatus.COMPLETED) {
            compose.onAllNodesWithText("已完成", substring = true, useUnmergedTree = true).onFirst().performClick()
            screen.settle()
        }
        screen.shot(shot)
        when {
            !moved -> assertTitleLine(title, task.qualityBadge)
            status == DownloadStatus.COMPLETED -> {
                assertArtistLine(title, task.qualityBadge)
                // The size gives its place to the badge.
                compose.onAllNodesWithText("周杰伦 · ", substring = true, useUnmergedTree = true).assertCountEquals(0)
            }
            // A transfer card has no artist line: the badge follows the transfer text.
            else -> {
                assertWholeBadge(task.qualityBadge)
                assertTrue(bounds(task.qualityBadge).top >= bounds(title).bottom)
            }
        }
    }

    @Test fun downloadedNarrow() = download(LONG, DownloadStatus.COMPLETED, "download-done-big", moved = true)
    @Test fun downloadingNarrow() = download(LONG, DownloadStatus.DOWNLOADING, "download-active-big", moved = true)
    @Test fun failedNarrow() = download(LONG, DownloadStatus.FAILED, "download-failed-big", moved = true)
    @Test fun downloadedNarrowShort() = download("晴天", DownloadStatus.COMPLETED, "download-done-big-short")

    @Test @Config(qualifiers = PHONE, fontScale = NORMAL_TEXT)
    fun downloadedPhone() = download(LONG, DownloadStatus.COMPLETED, "download-done-phone")

    @Test @Config(qualifiers = PHONE, fontScale = NORMAL_TEXT)
    fun downloadingPhone() = download(LONG, DownloadStatus.DOWNLOADING, "download-active-phone")

    private fun row(title: String, reason: String = "") = show {
        TrackRow(song(title), false, isFavorite = false, onClick = {}, onToggleFavorite = {}, onMoreClick = {}, recommendationReason = reason)
    }

    @Test fun songRowLong() {
        row(LONG)
        screen.shot("song-row-big")
        assertArtistLine(LONG, "Hi-Res")
        compose.onAllNodesWithText("叶惠美", useUnmergedTree = true).assertCountEquals(0)
        compose.onAllNodesWithText("周杰伦 · 叶惠美", useUnmergedTree = true).assertCountEquals(0)
    }

    @Test fun songRowShort() {
        row("晴天")
        assertTitleLine("晴天", "Hi-Res")
        node("周杰伦 · 叶惠美").assertIsDisplayed()
    }

    @Test @Config(qualifiers = PHONE, fontScale = NORMAL_TEXT)
    fun songRowPhone() {
        row(LONG)
        screen.shot("song-row-phone")
        assertTitleLine(LONG, "Hi-Res")
        node("周杰伦 · 叶惠美").assertIsDisplayed()
    }

    @Test fun songRowWithReason() {
        row(LONG, "近期新加入曲库")
        screen.shot("song-row-reason-big")
        assertArtistLine(LONG, "Hi-Res")
        // The reason keeps its own tag, under the artist line.
        node("新入库").assertIsDisplayed()
        assertTrue(bounds("新入库").top >= bounds("Hi-Res").bottom - 1f)
    }

    /** 12 characters wide at most, and the badge right after, even with room to spare. */
    @Test @Config(qualifiers = "zh-rCN-w800dp-h700dp-land-xhdpi", fontScale = NORMAL_TEXT)
    fun titleIsCappedAtTwelveCharacters() {
        row(LONG)
        assertTitleLine(LONG, "Hi-Res")
        assertTrue(layout(LONG).isLineEllipsized(0))
        val drawn = layout(LONG)
        val shown = drawn.getLineEnd(0, visibleEnd = true)
        assertTrue("$shown characters shown, ${bounds(LONG).width} px", shown in 10..12)
        // The 6dp gap and the tag's 4dp padding, at 2px a dp.
        assertEquals(20f, bounds("Hi-Res").left - bounds(LONG).right, 2f)
    }

    @Test fun recentSelection() {
        show { RecentPlaysScreen(listOf(song() to System.currentTimeMillis()), emptySet(), null, false, 0.dp, {}, { _, _ -> }, {}, {}, {}, {}, {}) }
        compose.onAllNodesWithContentDescription("批量管理").onFirst().performClick()
        screen.settle()
        screen.shot("recent-select-big")
        assertArtistLine(LONG, "Hi-Res")
    }

    @Test fun duplicates() {
        val group = SmartDuplicateGroup("g", DuplicateCategory.DIFF_QUALITY_VERSION, "不同音质", listOf(song(), song().copy(identityKey = "2", sampleRateHz = 44_100)))
        show { SmartDuplicateManagerScreen(listOf(group), {}, { _, _, _ -> }, {}, {}) }
        screen.shot("duplicates-big")
        assertArtistLine(LONG, "Hi-Res")
        node("推荐保留").assertExists()
    }

    @Test fun importCandidate() {
        val item = ImportTrackRecord("r", "晴天", "周杰伦")
        val record = PlaylistImportRecord("p", "导入", "m3u", 0L, 1, 0, 1, 0, 0, listOf(item))
        show { PlaylistImportManageScreen("通勤路上", record, listOf(song()), 0.dp, {}, { _, _ -> }, {}, {}, false, {}, {}, { listOf(song()) }) }
        compose.onAllNodesWithContentDescription("手动替换匹配").onFirst().performClick()
        screen.settle()
        screen.shot("import-candidate-big", ShadowDialog.getLatestDialog().window!!.decorView)
        // The dialog behind also names the artist: take the line inside the candidate.
        assertWholeBadge("Hi-Res")
        assertTrue(bounds("Hi-Res").top >= bounds(LONG).bottom - 1f)
    }

    @Test fun detailSheet() {
        // Preloaded details: the sheet would otherwise read the file through the application.
        val details = TrackAudioDetails(
            LONG, "周杰伦", "叶惠美", durationMs = 269_000L, sourceName = "本地", sourceType = "LOCAL",
            isDownloaded = false, hasCover = false, hasLyrics = false,
        )
        show { TrackDetailSheet(song(), preloadedDetails = details, onDismiss = {}, onPlayTrack = {}) }
        screen.shot("track-detail-big", ShadowDialog.getLatestDialog().window!!.decorView)
        assertArtistLine(LONG, "Hi-Res")
    }

    @Test fun menuHeader() {
        show { SheetTrackHeader(song(), isFavorite = false, onToggleFavorite = {}) }
        screen.shot("menu-header-big")
        assertArtistLine(LONG, "Hi-Res")
    }

    @Test fun searchResult() {
        show {
            SearchScreen(
                MainUiState(libraryReady = true, localTracks = listOf(song()), searchQuery = "晴天", searchScope = SearchScope.LOCAL, submitted = true),
                null, false, 0.dp, {}, {}, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, {}, {}, {}, {},
                discoveryContext = DiscoveryContext(listOf(song())),
            )
        }
        compose.waitUntil(5_000) { compose.onAllNodesWithText(LONG, useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty() }
        screen.shot("search-big")
        assertArtistLine(LONG, "Hi-Res")
    }
}
