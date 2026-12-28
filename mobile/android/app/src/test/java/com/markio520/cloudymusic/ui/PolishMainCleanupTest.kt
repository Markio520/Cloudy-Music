package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.ui.test.assertHasNoClickAction
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.markio520.cloudymusic.data.download.CacheStats
import com.markio520.cloudymusic.data.download.DownloadSettings
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.MobileDataPromptState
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
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
class PolishMainCleanupTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules

    @Test fun retryForAnAlreadyDeletedFileIsClearlyLimitedToRecords() {
        val calls = mutableListOf<String>()
        val task = DownloadTask(
            "gone", "local:gone", "远方的山谷", "合成歌手", status = DownloadStatus.COMPLETED,
            totalBytes = 8 * 1024 * 1024L, targetUri = "content://fixture/gone", fileRemoved = true,
            errorMessage = "文件已移除，曲库记录未能更新，请检查可用空间后重试",
        )
        val ui = screen.compose
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                DownloadsScreen(
                    listOf(task), DownloadSettings(), CacheStats(), MobileDataPromptState(),
                    {}, {}, {}, {}, {}, {}, {},
                    onDeleteRecordOnly = { calls.add("record:$it") },
                    onDeleteRecordAndFile = { calls.add("cleanup:$it") },
                    onPlayDownloadedTrack = { calls.add("play:${it.id}") },
                    onToggleWifiOnly = {}, onSelectQuality = {}, onPickDownloadFolder = {}, onResetDownloadFolder = {},
                    onAllowMobileDataOnce = {}, onDismissMobileDataPrompt = {}, onRefreshCacheStats = {},
                    onSetMaxCacheMb = {}, onClearCoverCache = {}, onClearPlaybackTempCache = {}, onClearAllCache = {},
                )
            }
        }
        ui.onNodeWithText("下载记录 · 1").performClick()
        screen.settle()
        ui.onNodeWithText(task.title).assertIsDisplayed().assertHasNoClickAction()
        ui.onNodeWithText("下载 0 B", substring = true).assertIsDisplayed()
        ui.onNodeWithText(task.errorMessage).assertIsDisplayed()
        screen.shot("M-cleanup-320-light-140")
        ui.onNodeWithContentDescription("重试清理记录").performClick()
        screen.settle()
        ui.onNodeWithText("更新曲库记录").assertIsDisplayed()
        ui.onNodeWithText("删除记录并删除本地文件").assertDoesNotExist()
        ui.onNodeWithText("重试清理曲库和下载记录").assertIsDisplayed()
        screen.shot("M-cleanup-confirm-320-light-140", org.robolectric.shadows.ShadowDialog.getLatestDialog().window!!.decorView)
        ui.onNodeWithText("取消").performClick()
        screen.settle()
        assertEquals(emptyList<String>(), calls)
        ui.onNodeWithContentDescription("重试清理记录").performClick()
        ui.onNodeWithText("重试清理曲库和下载记录").performClick()
        screen.settle()
        assertEquals(listOf("cleanup:gone"), calls)
    }
}
