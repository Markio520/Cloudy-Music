package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.AccountProfile
import com.markio520.cloudymusic.core.ApprovalRequestInfo
import com.markio520.cloudymusic.core.AuthorizedDevice
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.data.cloud.ConflictCopyRecord
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.screens.ConnectedCloudAccount
import com.markio520.cloudymusic.ui.screens.ConnectedCloudApprovals
import com.markio520.cloudymusic.ui.screens.ConnectedCloudCopies
import com.markio520.cloudymusic.ui.screens.ConnectedCloudDevices
import com.markio520.cloudymusic.ui.screens.ConnectedCloudIdentity
import com.markio520.cloudymusic.ui.screens.CloudCopyPreview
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

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishDailyConnectedCloudTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val requests = listOf(
        ApprovalRequestInfo("approval", "login", "", "", "", "", "", "客厅的新设备", "Android", 1, 3, 0, "", 1, 2),
    )
    private val member = AccountProfile(
        "member", "云层之上的合成音乐收藏者", "listener", true, true, 0L, 3, 2, 1, "", true, true, "here", "本机", requests,
    )
    private val remote = AuthorizedDevice("away", "家庭影音室的平板电脑", false, "Android", 1L, 2L, true)
    private val copy = ConflictCopyRecord("copy", "通勤歌单副本", "两端都修改了歌单", "", "p", "", "", 0L)
    private val events = mutableListOf<String>()
    private var state by mutableStateOf(
        MainUiState(
            cloudDevice = CloudDevice("https://example.invalid", "synthetic", "offline"),
            accountProfile = member, myDevices = listOf(remote),
        ),
    )

    private fun show(theme: ThemePreference, card: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(theme) {
                Column(Modifier.fillMaxSize().background(CloudyTheme.colors.background)
                    .verticalScroll(rememberScrollState()).padding(20.dp)) { card() }
            }
        }
        screen.settle()
    }

    private fun readable(label: String, single: Boolean = true) {
        val node = ui.onNodeWithText(label, useUnmergedTree = true).assertIsDisplayed()
        val bounds = node.fetchSemanticsNode().boundsInRoot
        val out = mutableListOf<TextLayoutResult>()
        node.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(out) }
        val layout = out.single()
        val info = "$label at $bounds"
        if (single) assertEquals(info, 1, layout.lineCount)
        assertEquals(info, label.length, layout.getLineEnd(layout.lineCount - 1, visibleEnd = true))
        for (i in 0 until layout.lineCount) {
            assertFalse(info, layout.isLineEllipsized(i))
            assertTrue(info, layout.getLineLeft(i) >= -1 && layout.getLineRight(i) <= bounds.width + 1)
            assertTrue(info, layout.getLineTop(i) >= -1 && layout.getLineBottom(i) <= bounds.height + 1)
        }
    }

    private fun button(label: String): SemanticsNodeInteraction {
        val target = ui.onNodeWithText(label).performScrollTo().assertIsDisplayed()
            .assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp)
        readable(label)
        return target
    }

    private fun identity(size: String) {
        show(ThemePreference.LIGHT) {
            ConnectedCloudIdentity(state, true, false, 0L, { events.add("sync") }, { events.add("refresh") }) {
                events.add("switch")
                null
            }
        }
        screen.shot("A-connected-identity-$size")
        readable(member.nickname, single = false)
        readable("管理员")
        readable("https://example.invalid", single = false)
        button("立即双向同步").performClick()
        button("刷新状态").performClick()
        button("切换服务器").performClick()
        ui.onNodeWithText("切换服务器？").assertIsDisplayed()
        ui.onNodeWithText("取消").performClick()
        assertEquals(listOf("sync", "refresh"), events)
        button("切换服务器").performClick()
        ui.onNodeWithText("退出并切换").performClick()
        screen.settle()
        state = state.copy(isSyncing = true)
        button("处理中…").assertIsNotEnabled()
        button("切换服务器").assertIsNotEnabled()
        assertEquals(listOf("sync", "refresh", "switch"), events)
    }

    private fun actions(size: String) {
        show(ThemePreference.DARK) {
            ConnectedCloudAccount(state, { events.add("name") }, { events.add("password") },
                { events.add("invite") }, { events.add("quota") })
            ConnectedCloudCopies(listOf(copy), { events.add("restore:" + it.id) }, { events.add("discard:" + it.id) }) {
                events.add("preview:" + it.id)
            }
        }
        screen.shot("A-connected-account-$size")
        listOf("修改昵称", "修改密码", "添加新设备", "申请提额", "预览", "恢复为新歌单", "不再保留").forEach { button(it).performClick() }
        assertEquals(listOf("name", "password", "invite", "quota", "preview:copy", "restore:copy", "discard:copy"), events)
        state = state.copy(accountProfile = member.copy(hasPassword = false))
        button("补设密码").performClick()
        assertEquals("password", events.last())
    }

    @Test
    fun conflictPreviewRetainsOrderAcrossMissingAndRepeatedSongs() {
        ui.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                CloudCopyPreview(copy, { listOf("甲 · 歌手", null, "甲 · 歌手") }, 20.dp) { events.add("back") }
            }
        }
        screen.settle()
        ui.onNodeWithText("共 3 首").assertIsDisplayed()
        ui.onNodeWithText("1   甲 · 歌手").assertIsDisplayed()
        ui.onNodeWithText("2   歌曲已不在本机曲库").assertIsDisplayed()
        ui.onNodeWithText("3   甲 · 歌手").assertIsDisplayed()
        ui.onNodeWithContentDescription("返回").assertHeightIsAtLeast(48.dp).performClick()
        assertEquals(listOf("back"), events)
    }

    private fun deviceCard() {
        show(ThemePreference.LIGHT) {
            ConnectedCloudDevices(state, { hash, _ -> events.add("rename:$hash") },
                { events.add("remove:$it") }, { events.add("logout") })
        }
    }

    private fun devices(size: String) {
        deviceCard()
        ui.onNodeWithText("移除授权").performClick()
        screen.settle()
        screen.shot("A-connected-devices-$size")
        readable(remote.name)
        listOf("改名", "取消", "确认移除", "退出私人云").forEach { button(it) }
        button("取消").performClick()
        assertTrue(events.isEmpty())
        button("改名").performClick()
        button("移除授权").performClick()
        button("确认移除").performClick()
        ui.onNodeWithText("确认移除").assertDoesNotExist()
        button("退出私人云").performClick()
        assertEquals(listOf("rename:away", "remove:away", "logout"), events)
    }

    private fun approvals(size: String) {
        show(ThemePreference.DARK) { ConnectedCloudApprovals(state) { id, allowed -> events.add("$id:$allowed") } }
        screen.shot("A-connected-approval-$size")
        ui.onNodeWithText("允许").performClick()
        state = state.copy(resolvingApprovals = setOf("approval"))
        screen.shot("A-connected-approval-busy-$size")
        button("允许").assertIsNotEnabled()
        button("拒绝").assertIsNotEnabled()
        readable("处理中…")
        state = state.copy(resolvingApprovals = emptySet())
        button("允许").assertIsEnabled()
        button("拒绝").performClick()
        assertEquals(listOf("approval:true", "approval:false"), events)
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun identityAtLargeFont() = identity("320-light-140")

    @Test @Config(qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi")
    fun identityAtRegularWidth() = identity("412-light-100")

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun accountAndConflictsAtLargeFont() = actions("320-dark-140")

    @Test @Config(qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi")
    fun accountAndConflictsAtRegularWidth() = actions("412-dark-100")

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun devicesAtLargeFont() = devices("320-light-140")

    @Test @Config(qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi")
    fun devicesAtRegularWidth() = devices("412-light-100")

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun approvalsAtLargeFont() = approvals("320-dark-140")

    @Test @Config(qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi")
    fun approvalsAtRegularWidth() = approvals("412-dark-100")

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun duplicateTapAtTheRemovalLocationNeverConfirms() {
        deviceCard()
        val point = ui.onNodeWithText("移除授权").fetchSemanticsNode().boundsInRoot.center
        val root = ui.onNode(hasScrollAction())
        repeat(2) {
            root.performTouchInput { advanceEventTime(50); click(point) }
            screen.settle()
        }
        assertTrue(events.toString(), events.isEmpty())
        ui.onNodeWithText("确认移除").assertDoesNotExist()
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun removingLocksOnlyTheTargetAndForgetsOldConfirmation() {
        deviceCard()
        ui.onNodeWithText("移除授权").performClick()
        state = state.copy(removingDevices = setOf(remote.hash))
        screen.shot("A-connected-device-busy-320-light-140")
        ui.onNodeWithText("确认移除").assertDoesNotExist()
        button("改名").assertIsNotEnabled()
        button("移除授权").assertIsNotEnabled()
        readable("处理中…")
        state = state.copy(removingDevices = emptySet())
        button("移除授权").assertIsEnabled()
        ui.onNodeWithText("确认移除").assertDoesNotExist()
        assertTrue(events.isEmpty())
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun newMemberOrReissuedDeviceMustStartFreshEvenWithTheSameHash() {
        deviceCard()
        ui.onNodeWithText("移除授权").performClick()
        ui.onNodeWithText("确认移除").assertExists()
        state = state.copy(accountProfile = member.copy(userId = "another"))
        ui.onNodeWithText("确认移除").assertDoesNotExist()
        button("移除授权").performClick()
        state = state.copy(myDevices = listOf(remote.copy(createdAt = 3L)))
        ui.onNodeWithText("确认移除").assertDoesNotExist()
        button("移除授权").performClick()
        state = state.copy(cloudVersion = state.cloudVersion + 1)
        ui.onNodeWithText("确认移除").assertDoesNotExist()
        state = state.copy(myDevices = listOf(remote.copy(current = true)))
        ui.onNodeWithText("移除授权").assertDoesNotExist()
        readable("本机")
        assertTrue(events.isEmpty())
    }
}
