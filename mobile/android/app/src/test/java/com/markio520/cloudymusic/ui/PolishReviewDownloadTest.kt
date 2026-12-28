package com.markio520.cloudymusic.ui

import android.app.Application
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
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.3f)
class PolishReviewDownloadTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private val calls = mutableListOf<String>()

    private fun openFailedDeletion() {
        val task = DownloadTask(
            "kept", "track", "合成曲目", "歌手", status = DownloadStatus.COMPLETED,
            targetUri = "content://fixture/kept", errorMessage = "未能删除所选目录中的音频文件，请检查目录权限",
        )
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                DownloadsScreen(
                    listOf(task), DownloadSettings(), CacheStats(), MobileDataPromptState(),
                    {}, {}, {}, {}, {}, {}, {},
                    onDeleteRecordOnly = { calls.add("record:$it") },
                    onDeleteRecordAndFile = { calls.add("file:$it") },
                    onPlayDownloadedTrack = { calls.add("play:${it.id}") },
                    onToggleWifiOnly = {}, onSelectQuality = {}, onPickDownloadFolder = {}, onResetDownloadFolder = {},
                    onAllowMobileDataOnce = {}, onDismissMobileDataPrompt = {}, onRefreshCacheStats = {},
                    onSetMaxCacheMb = {}, onClearCoverCache = {}, onClearPlaybackTempCache = {}, onClearAllCache = {},
                )
            }
        }
        compose.onNodeWithText("已完成 · 1").performClick()
        screen.settle()
        compose.onNodeWithText(task.errorMessage, substring = true).assertIsDisplayed()
    }

    @Test
    fun failedFileDeletionCanBeCancelledAndRetriedWithoutPlayingTheRow() {
        openFailedDeletion()
        screen.shot("H-delete-error-320-light-130")
        for (choice in listOf("取消", "确认删除文件")) {
            compose.onNodeWithContentDescription("删除").performClick()
            compose.onNodeWithText("删除记录并删除本地文件").performClick()
            compose.onNodeWithText("删除后无法撤销。").assertIsDisplayed()
            assertEquals(emptyList<String>(), calls)
            compose.onNodeWithText(choice).performClick()
            screen.settle()
        }
        assertEquals(listOf("file:kept"), calls)
    }

    @Test
    fun recordOnlyDoesNotRequestFileRemoval() {
        openFailedDeletion()
        compose.onNodeWithContentDescription("删除").performClick()
        compose.onNodeWithText("仅删记录").performClick()
        assertEquals(listOf("record:kept"), calls)
    }
}
