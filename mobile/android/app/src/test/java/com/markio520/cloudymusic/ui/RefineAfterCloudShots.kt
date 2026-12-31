package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.MutableState
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.unit.dp
import androidx.test.core.app.ApplicationProvider
import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.cloud.*
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.MainScope
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog
import java.io.File
import java.util.Calendar

/** The reworked private cloud pages, synthetic data, with what each moved control does. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineAfterCloudShots {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    private val at = Calendar.getInstance().apply { set(2026, Calendar.DECEMBER, 30, 9, 26, 0) }.timeInMillis
    private val device = CloudDevice("https://cloud.example.org", "synthetic", "family")
    private val approval = ApprovalRequestInfo("a1", "login", "", "", "", "", "", "客厅平板", "Android", 3, 5, 0, "", 1, 2)
    private val profile = AccountProfile("member", "林小满", "xiaoman", true, false, 0L, 5, 3, 2, "", true, true, "here", "本机", emptyList())
    private val devices = listOf(
        AuthorizedDevice("here", "小满的手机", true, "Android", 1, 1, true),
        AuthorizedDevice("pc", "书房电脑", false, "Windows", 1, 1, true),
        AuthorizedDevice("pad", "旧平板", false, "Android", 1, 1, false),
    )
    private val connected get() = MainUiState(cloudDevice = device, accountProfile = profile, myDevices = devices, lastSyncAt = at)
    private val copy = ConflictCopyRecord("c1", "通勤路上（副本）", "两端都改了这个歌单", "", "p", "", "", at)
    private val song = CloudSong("local", "k1", "凌晨四点的海", "南岸乐队", "海岸线", 200_000L)
    private val songs = listOf(song, song.copy(key = "k2", title = "慢车", artist = "林小满"), song.copy(key = "k3", title = "旧城雨", artist = "陈默"))

    private fun actions(data: Map<String, Any?> = emptyMap()): CloudActions {
        val unsafe = Class.forName("sun.misc.Unsafe").getDeclaredField("theUnsafe").apply { isAccessible = true }.get(null)
        val vm = unsafe.javaClass.getMethod("allocateInstance", Class::class.java).invoke(unsafe, MainViewModel::class.java) as MainViewModel
        val repo = CloudyRepository(ApplicationProvider.getApplicationContext<Application>())
        val cloud = CloudActions(vm, repo, MainScope(), device)
        (mapOf<String, Any?>("confirmed" to true, "status" to AutoSyncStatus(lastSyncAtMs = at)) + data).forEach { (name, value) ->
            val f = CloudActions::class.java.getDeclaredField("$name\$delegate").apply { isAccessible = true }
            @Suppress("UNCHECKED_CAST")
            (f.get(cloud) as MutableState<Any?>).value = value
        }
        return cloud
    }

    private fun content(block: @androidx.compose.runtime.Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) { block() }
            }
        }
        load()
    }

    private val events = mutableListOf<String>()

    private fun page(state: MainUiState, data: Map<String, Any?> = emptyMap()) {
        val cloud = actions(data)
        content {
            PrivateCloudScreen(state, 36.dp, {}, {}, {}, { _, _, _ -> }, { _, _, _, _ -> null }, { events += "sync" }, { events += "refresh" },
                { null }, { _, _, _ -> null }, {}, { _, _ -> null }, { _, _ -> null }, {}, {}, {}, { _, _ -> }, { _, _ -> null }, {},
                { events += "logout"; null }, {}, cloud)
        }
    }

    private fun load() { repeat(6) { screen.settle(); Thread.sleep(120) } }
    private fun window() = ShadowDialog.getLatestDialog().window!!.decorView
    private fun tap(text: String) { ui.onAllNodesWithText(text).onFirst().performClick(); load() }
    private fun scrollTo(text: String) { ui.onNode(hasScrollToIndexAction()).performScrollToNode(hasText(text)); load() }

    @Test fun connectedTop() { page(connected, mapOf("status" to AutoSyncStatus(lastSyncAtMs = at, pendingCount = 2))); screen.shot("cloud-top") }
    @Test fun connectedDevices() { page(connected); scrollTo("申请提额"); screen.shot("cloud-devices") }
    @Test @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-mdpi", fontScale = 1.4f)
    fun narrowLargeFont() {
        page(connected); screen.shot("cloud-narrow-top"); scrollTo("申请提额"); screen.shot("cloud-narrow-devices")
    }
    @Test fun dark() {
        val cloud = actions()
        ui.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
                    PrivateCloudScreen(connected, 36.dp, {}, {}, {}, { _, _, _ -> }, { _, _, _, _ -> null }, {}, {},
                        { null }, { _, _, _ -> null }, {}, { _, _ -> null }, { _, _ -> null }, {}, {}, {}, { _, _ -> },
                        { _, _ -> null }, {}, { null }, {}, cloud)
                }
            }
        }
        load(); screen.shot("cloud-dark")
    }
    @Test fun connectedBottom() { page(connected); scrollTo("退出私人云"); screen.shot("cloud-bottom") }
    private fun unconfirmed() = page(connected.copy(lastSyncAt = 0), mapOf("confirmed" to false, "status" to AutoSyncStatus()))
    @Test fun firstTime() { unconfirmed(); screen.shot("cloud-unconfirmed") }
    private fun busyData() = mapOf<String, Any?>(
        "status" to AutoSyncStatus(lastSyncAtMs = at, pendingCount = 4, consecutiveFailures = 2, lastError = "连接超时", nextRetryAtMs = at + 600_000),
        "conflicts" to listOf(copy),
        "continuation" to RemoteContinuationInfo(song, 83_000L, at, "书房电脑", songs, 0, null),
    )
    private val pendingState get() = connected.copy(accountProfile = profile.copy(pendingApprovals = listOf(approval)))
    @Test fun pending() { page(pendingState, busyData()); screen.shot("cloud-pending") }
    @Test fun pendingScrolled() { page(pendingState, busyData()); scrollTo("备份与恢复"); screen.shot("cloud-pending-sync") }
    @Test fun history() {
        page(connected, mapOf("prefs" to CloudSyncScopePrefs(syncHistory = true), "history" to songs))
        scrollTo("云端最近播放"); tap("云端最近播放"); screen.shot("cloud-history")
    }
    @Test fun notice() {
        page(connected.copy(syncConflicts = listOf(SyncConflictNotice(1, "歌单「睡前」两端都改过", "已保留两份，名称后加了「副本」。", at))))
        screen.shot("cloud-notice")
    }
    @Test fun copySheet() { page(connected, mapOf("conflicts" to listOf(copy))); tap("冲突副本 1 份"); screen.shot("cloud-copy-sheet", window()) }
    @Test fun copyPreview() {
        content { CloudCopyPreview(copy, { listOf("凌晨四点的海 · 南岸乐队", "慢车 · 林小满", null, "旧城雨 · 陈默") }, 36.dp) {} }
        screen.shot("cloud-copy-preview")
    }
    @Test fun scopePage() { page(connected); tap("同步内容"); screen.shot("cloud-scope") }
    @Test fun deviceSheet() {
        page(connected); scrollTo("申请提额")
        ui.onNodeWithContentDescription("书房电脑的操作").performClick(); load(); screen.shot("cloud-device-sheet", window())
    }
    @Test fun invite() {
        page(connected.copy(deviceInvite = DevicePairingInvite("https://cloud.example.org#AB12-CD34", "482913", 0L)))
        screen.shot("cloud-invite", window())
    }
    @Test fun logout() {
        page(connected); scrollTo("退出私人云")
        ui.onNodeWithText("切换服务器").assertDoesNotExist()
        tap("退出私人云")
        // 离屏时弹窗窗口停在左上角、也没有系统压暗：拼图时按真机位置居中并压暗。
        val dialog = window()
        ui.runOnUiThread {
            val root = ui.activity.window.decorView
            dialog.offsetTopAndBottom((root.height - dialog.height) / 2 - dialog.top)
            dialog.offsetLeftAndRight((root.width - dialog.width) / 2 - dialog.left)
        }
        val dim = android.view.View(ui.activity).apply {
            setBackgroundColor(0x52000000)
            layout(0, 0, ui.activity.window.decorView.width, ui.activity.window.decorView.height)
        }
        screen.shot("cloud-logout", dim, dialog)
        ui.onNodeWithText("退出").performClick(); load()
        assertEquals(listOf("logout"), events)
    }

    private val topSync get() = ui.onNode(hasText("同步") and hasClickAction())

    @Test fun syncStaysOnTopWhileScrolled() {
        page(connected)
        topSync.assertIsDisplayed().assertHeightIsAtLeast(48.dp).performClick()
        scrollTo("退出私人云")
        topSync.assertIsDisplayed().performClick()
        assertEquals(listOf("sync", "sync"), events)
    }

    @Test fun refreshSitsWithTheDevices() {
        page(connected); scrollTo("申请提额")
        ui.onAllNodesWithContentDescription("刷新状态").assertCountEquals(1)
        ui.onNodeWithContentDescription("刷新状态").performClick()
        assertEquals(listOf("refresh"), events)
    }

    @Test fun pullingDownStillSyncs() {
        page(connected)
        ui.onNode(hasScrollToIndexAction()).performTouchInput { swipeDown(startY = top, endY = bottom) }
        load()
        assertEquals(listOf("sync"), events)
    }

    @Test fun syncingCannotBeStartedTwice() {
        page(connected.copy(isSyncing = true))
        ui.onNode(hasText("处理中…") and hasClickAction()).assertIsNotEnabled()
        screen.shot("cloud-syncing")
    }

    @Test fun merge() {
        content { FirstConnectMergePreviewDialog(FirstConnectPreview(86, 5, 40, 3, 512, 0), {}, {}, {}) }
        screen.shot("cloud-merge", window())
    }

    private val files = listOf(
        LocalBackupEntry("a.json", "/a.json", at, 48_000, "手动备份", 1),
        LocalBackupEntry("b.json", "/b.json", at - 86_400_000, 46_500, "恢复前自动备份", 1),
    )
    private fun backup() = content {
        CloudBackupRestoreScreen(
            cloudConnected = true, localBackups = files, preMergeCopies = emptyList(), onRestorePreMerge = {}, onBack = {},
            onCreateLocalBackup = {}, onSyncCloudProfileNow = {}, onPreviewCloudRestore = {}, onSelectLocalBackup = {},
            onConfirmRestoreLocal = { _, _ -> }, onConfirmRestoreCloud = {},
        )
    }
    @Test fun backupPage() { backup(); screen.shot("cloud-backup") }
    @Test fun backupMenu() {
        backup(); ui.onNodeWithContentDescription("手动备份的更多操作").performClick(); load(); screen.shot("cloud-backup-sheet", window())
        ui.onNodeWithText("预览恢复").assertDoesNotExist()
    }

    @Test fun backupFull() {
        content {
            CloudBackupRestoreScreen(
                cloudConnected = true, localBackups = List(10) { files[it % 2].copy(fileName = "$it.json", createdAtMs = at - it * 86_400_000L) },
                preMergeCopies = emptyList(), onRestorePreMerge = {}, onBack = {},
                onCreateLocalBackup = {}, onSyncCloudProfileNow = {}, onPreviewCloudRestore = {}, onSelectLocalBackup = {},
                onConfirmRestoreLocal = { _, _ -> }, onConfirmRestoreCloud = {},
            )
        }
        ui.onNode(hasText("立即备份") and hasClickAction()).assertIsDisplayed().assertHeightIsAtLeast(48.dp)
        screen.shot("cloud-backup-full")
    }
}
