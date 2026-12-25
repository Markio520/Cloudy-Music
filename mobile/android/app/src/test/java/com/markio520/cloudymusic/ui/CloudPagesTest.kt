package com.markio520.cloudymusic.ui

import android.app.Application
import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.data.cloud.BackupList
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.LocalBackupEntry
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.screens.BlockedSyncCard
import com.markio520.cloudymusic.ui.screens.CloudBackupRestoreScreen
import com.markio520.cloudymusic.ui.screens.CloudPairingSection
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w400dp-h860dp-xhdpi")
class CloudPagesTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    @Test
    fun aCopiedInviteIsPasted() {
        var paired = ""
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background).padding(16.dp)) {
                    CloudPairingSection(isBusy = false, onOpenQrScanner = {}, onPair = { paired = it }, onLogin = { _, _, _ -> }, onOpenReset = { _, _ -> })
                }
            }
        }
        val clipboard = compose.activity.getSystemService(ClipboardManager::class.java)
        clipboard.setPrimaryClip(ClipData.newPlainText("", "今晚吃什么"))
        compose.onNodeWithText("粘贴").performClick()
        compose.onNodeWithText("剪贴板里没有配对码或链接").assertIsDisplayed()
        screen.shot("私有云-粘贴配对码")
        clipboard.setPrimaryClip(ClipData.newPlainText("", "加入我的私人云 https://cloud.invalid/#483920"))
        compose.onNodeWithText("粘贴").performClick()
        compose.onNodeWithText("确认配对").performClick()
        assertEquals("https://cloud.invalid/#483920", paired)
    }

    @Test
    fun whatCannotSyncSaysWhy() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background).padding(16.dp)) {
                    BlockedSyncCard(listOf("晴天" to "来源标识含有不支持的字符", "「跑步」的顺序" to "歌单太大，请减少歌曲后重试"))
                }
            }
        }
        compose.onNodeWithText("2 项无法同步").performClick()
        compose.onNodeWithText("来源标识含有不支持的字符").assertIsDisplayed()
        screen.shot("私有云-无法同步")
    }

    @Test
    fun favoritesAndPlaylistsOfABackupCanBeLeftOut() {
        val song = CloudSong("demo", "1", "晴天", "周杰伦", "叶惠美", 269_000)
        val entry = LocalBackupEntry("a.json", "/a.json", 1_700_000_000_000, 2048, "手动备份", 1)
        var scope: BackupRestoreScope? = null
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CloudBackupRestoreScreen(
                    cloudConnected = true, localBackups = listOf(entry), preMergeCopies = emptyList(), onRestorePreMerge = {},
                    selectedBackupEntry = entry,
                    selectedBackupPreview = PersonalBackupSnapshot(createdAtMs = 1_700_000_000_000,
                        library = listOf(BackupList("likes", "我喜欢的音乐", songs = listOf(song)), BackupList("a", "跑步"))),
                    onBack = {}, onCreateLocalBackup = {}, onSyncCloudProfileNow = {}, onPreviewCloudRestore = {},
                    onSelectLocalBackup = {}, onConfirmRestoreLocal = { _, chosen -> scope = chosen }, onConfirmRestoreCloud = {},
                )
            }
        }
        compose.onNodeWithText("收藏 1 首 · 歌单 1 个 · 可移植音源 0 个").assertIsDisplayed()
        ShadowDialog.getLatestDialog()?.window?.decorView?.let { screen.shot("私有云-恢复备份", it) }
        compose.onNodeWithText("收藏与歌单").performClick()
        compose.onNodeWithText("保存当前状态并恢复").performClick()
        assertEquals(BackupRestoreScope(restoreLibrary = false), scope)
    }
}
