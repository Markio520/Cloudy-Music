package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.*
import com.markio520.cloudymusic.data.download.*
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.screens.DownloadsScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class DownloadPageActionsTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val calls = mutableListOf<String>()
    private var tasks by mutableStateOf(emptyList<DownloadTask>())

    private fun task(id: String, status: DownloadStatus = DownloadStatus.COMPLETED) =
        DownloadTask(id, id, "歌$id", "歌手$id", status = status, targetUri = "content://fixture/$id")

    private fun page(initial: List<DownloadTask>) {
        tasks = initial
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                DownloadsScreen(
                    tasks, DownloadSettings(), CacheStats(), MobileDataPromptState(), {}, {},
                    onResumeTask = {}, onCancelTask = { calls += "cancel:$it" }, onRetryTask = {},
                    onPauseAllActive = {}, onResumeAllPaused = {},
                    onDeleteRecordOnly = { calls += "record:$it" }, onDeleteRecordAndFile = { calls += "file:$it" },
                    onPlayDownloadedTrack = {}, onToggleWifiOnly = {}, onSelectQuality = {}, onPickDownloadFolder = {},
                    onResetDownloadFolder = {}, onAllowMobileDataOnce = {}, onDismissMobileDataPrompt = {},
                    onRefreshCacheStats = {}, onSetMaxCacheMb = {}, onClearCoverCache = {}, onClearPlaybackTempCache = {},
                    onClearAllCache = {},
                    onDeleteFailedRecord = { calls += "failed:$it" },
                    onDeleteRecordsOnly = { calls += "records:${it.joinToString()}" },
                    onDeleteRecordsAndFiles = { calls += "files:${it.joinToString()}" },
                )
            }
        }
        screen.settle()
    }

    private fun tap(text: String) = ui.onNodeWithText(text).performClick().also { screen.settle() }
    private fun press(description: String) = ui.onNodeWithContentDescription(description).performClick().also { screen.settle() }

    @Test
    fun opensOnCompletedWhenNothingIsRunningAndStaysWhereItIsAfterwards() {
        page(listOf(task("a")))
        ui.onNodeWithText("播放全部").assertIsDisplayed()
        tap("下载中 · 0")
        ui.onNodeWithText("暂无进行中的下载").assertIsDisplayed()
        // A change of the list does not move the page.
        tasks = listOf(task("a"), task("b"))
        screen.settle()
        ui.onNodeWithText("暂无进行中的下载").assertIsDisplayed()
    }

    @Test
    fun opensOnActiveWhenSomethingFailedAndCrossesGoToTheRightAction() {
        page(listOf(task("a"), task("p", DownloadStatus.PAUSED), task("f", DownloadStatus.FAILED)))
        ui.onNodeWithText("下载失败 · 原因未知").assertIsDisplayed()
        press("取消")
        press("删除记录")
        assertEquals(listOf("cancel:p", "failed:f"), calls)
    }

    @Test
    fun storageIsReachableFromBothEmptyListsAndTheCachePageHasNoTopMenu() {
        page(emptyList())
        ui.onNodeWithText("还没有已完成的下载").assertIsDisplayed()
        ui.onNodeWithText("手机存储").assertIsDisplayed()
        tap("下载中 · 0")
        tap("手机存储")
        ui.onNodeWithText("在线播放缓存上限").assertExists()
        ui.onNodeWithContentDescription("下载设置").assertDoesNotExist()
        ui.onNode(hasScrollToNodeAction()).performScrollToNode(hasText("下载存储与网络策略"))
        tap("下载存储与网络策略")
        ui.onNodeWithText("下载设置").assertExists()
    }

    @Test
    fun actionsStayPutWhileTheListScrollsAndStorageComesLast() {
        page(List(30) { task("$it") })
        ui.onNodeWithText("手机存储").assertDoesNotExist()
        val top = ui.onNodeWithText("播放全部").getUnclippedBoundsInRoot().top
        ui.onNode(hasScrollToNodeAction()).performScrollToNode(hasText("手机存储"))
        screen.settle()
        ui.onNodeWithText("歌0").assertDoesNotExist()
        ui.onNodeWithText("播放全部").assertIsDisplayed()
        assertEquals(top, ui.onNodeWithText("播放全部").getUnclippedBoundsInRoot().top)
    }

    @Test
    fun batchDeleteAsksLikeASingleDelete() {
        page(listOf(task("a"), task("b"), task("c")))
        press("多选")
        press("删除所选") // nothing picked: no question
        ui.onNodeWithText("只删下载记录").assertDoesNotExist()
        tap("歌a")
        tap("歌c")
        press("删除所选")
        ui.onNodeWithText("删除所选 2 首？").assertIsDisplayed()
        tap("取消")
        assertEquals(emptyList<String>(), calls)
        ui.onNodeWithText("播放所选 · 2").assertIsDisplayed()

        press("删除所选")
        tap("只删下载记录")
        assertEquals(listOf("records:a, c"), calls)
        ui.onNodeWithText("播放全部").assertIsDisplayed()

        press("多选")
        press("全选")
        press("删除所选")
        tap("连本地文件一起删…")
        ui.onNodeWithText("删除后无法撤销。").assertIsDisplayed()
        assertEquals(1, calls.size)
        tap("删除文件")
        assertEquals(listOf("records:a, c", "files:a, b, c"), calls)
    }
}
