package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.performTextReplacement
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.data.cloud.RemoteContinuationInfo
import com.markio520.cloudymusic.ui.screens.ContinuationPrompt
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import com.markio520.cloudymusic.ui.screens.FirstConnectMergePreviewDialog
import com.markio520.cloudymusic.data.cloud.FirstConnectPreview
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
    fun initialMergeKeepsExtraScopeAfterCollapsing() {
        val preview = FirstConnectPreview(86, 24, 5, 3)
        var confirmed = false
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                FirstConnectMergePreviewDialog(preview, {}, { confirmed = it.syncQueue }, {})
            }
        }
        screen.settle()
        compose.onNodeWithText("86 首").assertIsDisplayed()
        compose.onNodeWithText("24 首").assertIsDisplayed()
        // Every scope is a chip that is always there; nothing to expand.
        compose.onNodeWithText("播放队列").performScrollTo().assertIsOff().performClick()
        compose.onNodeWithText("播放队列").assertIsOn()
        compose.onNodeWithText("创建恢复点并合并").assertIsDisplayed().performClick()
        assertEquals(true, confirmed)
    }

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
        compose.onNodeWithText("粘贴").assertDoesNotExist()
        compose.onNodeWithText("使用完整邀请链接").performClick()
        val field = compose.onNodeWithContentDescription("完整邀请链接")
        field.performTextReplacement("今晚吃什么")
        compose.onNodeWithText("请输入有效的完整邀请链接").assertIsDisplayed()
        compose.onNodeWithText("确认配对").assertIsNotEnabled()
        screen.shot("私有云-粘贴配对码")
        field.performTextReplacement("加入我的私人云 https://cloud.invalid/#483920")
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
        compose.onNodeWithText("喜欢 1 首 · 歌单 1 个 · 可移植音源 0 个").assertIsDisplayed()
        ShadowDialog.getLatestDialog()?.window?.decorView?.let { screen.shot("私有云-恢复备份", it) }
        compose.onNodeWithText("喜欢与歌单").performClick()
        compose.onNodeWithText("保存当前状态并恢复").performClick()
        assertEquals(BackupRestoreScope(restoreLibrary = false), scope)
    }

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.3f)
    fun continuationAlwaysRequiresTheCurrentOfferAndConfirmation() {
        val song = CloudSong("sim", "1", "合成曲目", "合成演奏者", "", 100_000L)
        val local = TrackItem("sim", song.title, song.artist, uri = "file:///sim.wav")
        val first = RemoteContinuationInfo(song, 35_000L, 1L, "合成设备", listOf(song), 0, local)
        var offer by mutableStateOf(first)
        var busy by mutableStateOf(false)
        val actions = mutableListOf<String>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background).padding(20.dp)) {
                    ContinuationPrompt(offer, busy, { actions += "play ${it.positionMs}" }, { actions += "search" }, { actions += "ignore" })
                }
            }
        }
        compose.onNodeWithText("跨设备续播 · 停在 0:35").assertIsDisplayed()
        compose.onNodeWithText("在本机续播").performClick()
        screen.settle()
        screen.shot("D-continue-320-dark-130", ShadowDialog.getLatestDialog().window!!.decorView)
        compose.onNodeWithText("取消").performClick()
        compose.onNodeWithText("在本机续播").performClick()
        offer = first.copy(positionMs = 47_000L)
        screen.settle()
        compose.onNodeWithText("确认续播").assertDoesNotExist()
        assertEquals(emptyList<String>(), actions)
        compose.onNodeWithText("在本机续播").performClick()
        busy = true
        compose.onNodeWithText("确认续播").assertIsNotEnabled()
        busy = false
        compose.onNodeWithText("确认续播").performClick()
        assertEquals(listOf("play 47000"), actions)
        offer = first.copy(matchedLocalTrack = null)
        screen.settle()
        compose.onNodeWithText("在本机续播").assertDoesNotExist()
        compose.onNodeWithText("搜索歌曲").performClick()
        compose.onNodeWithText("忽略").performClick()
        assertEquals(listOf("play 47000", "search", "ignore"), actions)
    }

    @Test
    fun shortPasswordAndBusyStateCannotSubmit() {
        var calls = 0
        var busy by mutableStateOf(false)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CloudPairingSection(busy, {}, {}, { _, _, _ -> calls++ }, { _, _ -> })
            }
        }
        compose.onNodeWithText("账号登录").performClick()
        val fields = compose.onAllNodes(hasSetTextAction())
        fields[0].performTextReplacement("cloud.invalid")
        fields[1].performTextReplacement("sim")
        fields[2].performTextReplacement("short")
        compose.onNodeWithText("请输入至少 8 位密码").assertIsDisplayed()
        compose.onNodeWithText("登录并授权此设备").assertIsNotEnabled()
        fields[2].performTextReplacement("synthetic-only")
        busy = true
        compose.onNodeWithText("登录中…").assertIsNotEnabled()
        assertEquals(0, calls)
        busy = false
        compose.onNodeWithText("登录并授权此设备").performClick()
        assertEquals(1, calls)
    }

    @Test
    fun aFailedLoginStaysUnderTheButtonUntilTheInputChanges() {
        var error by mutableStateOf<String?>("配对失败。请检查地址和配对码，配对码 5 分钟内有效。")
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CloudPairingSection(false, {}, {}, { _, _, _ -> }, { _, _ -> }, error = error, onInputChange = { error = null })
            }
        }
        compose.onNodeWithText(error!!).assertIsDisplayed()
        screen.shot("私有云-配对失败")
        compose.onNodeWithContentDescription("6 位配对码").performTextInput("3")
        compose.onNodeWithText("配对失败。请检查地址和配对码，配对码 5 分钟内有效。").assertDoesNotExist()
    }

    @Test
    fun digitCellsKeepARealEditorAndRequireAnAddress() {
        val submissions = mutableListOf<String>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CloudPairingSection(false, {}, { submissions += it }, { _, _, _ -> }, { _, _ -> })
            }
        }
        compose.onNodeWithContentDescription("6 位配对码").performClick().assertIsFocused().performTextInput("342816")
        compose.onNodeWithText("确认配对").assertIsNotEnabled()
        val address = compose.onAllNodes(hasSetTextAction())[0]
        org.junit.Assert.assertTrue(address.fetchSemanticsNode().boundsInRoot.bottom <=
            compose.onNodeWithContentDescription("6 位配对码").fetchSemanticsNode().boundsInRoot.top)
        address.performTextReplacement("cloud.invalid")
        compose.onNodeWithText("确认配对").performClick()
        assertEquals(listOf("https://cloud.invalid#342816"), submissions)
    }
}
