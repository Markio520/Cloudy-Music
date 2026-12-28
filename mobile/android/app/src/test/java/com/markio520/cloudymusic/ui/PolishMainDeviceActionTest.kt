package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.core.AccountProfile
import com.markio520.cloudymusic.core.ApprovalRequestInfo
import com.markio520.cloudymusic.core.AuthorizedDevice
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.data.CloudyRepository.Binding
import com.markio520.cloudymusic.ui.screens.afterRestore
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test

class PolishMainDeviceActionTest {
    private val cloud = CloudDevice("https://cloud.invalid", "fixture", "first")
    private val owner = Binding(cloud, 123)
    private val current = AuthorizedDevice("phone", "本机", true, "Android", 1, 1, true)
    private val other = current.copy(hash = "desktop", current = false)
    private val request = ApprovalRequestInfo(
        "desktop", "device", "first", "", "", "pending", "", "电脑", "Windows", 1, 2, 0, "", 1, 2,
    )
    private val profile = AccountProfile(
        "member", "小云", "", true, false, 1, 2, 2, 2, "", true, true,
        "phone", "本机", listOf(request, request.copy(id = "tablet")),
    )
    private val connected = MainUiState(
        cloudDevice = cloud, cloudVersion = owner.version, accountProfile = profile, myDevices = listOf(current, other),
    )
    private val state = MutableStateFlow(connected)

    @Test fun twoOpposingDecisionsCannotClaimTheSameApproval() {
        val first = DeviceAction(owner, "desktop", approval = true)
        val opposite = DeviceAction(owner, "desktop", approval = true)
        assertTrue(first.begin(state))
        assertFalse(opposite.begin(state))
        assertTrue(DeviceAction(owner, "tablet", approval = true).begin(state))
        assertTrue(DeviceAction(owner, "desktop", approval = false).begin(state))
        first.finish(state, success = false)
        assertEquals(setOf("tablet"), state.value.resolvingApprovals)
        assertEquals(profile, state.value.accountProfile)
        assertTrue(opposite.begin(state))
        opposite.finish(state, success = true)
        assertFalse(first.begin(state))
        assertEquals(listOf("tablet"), state.value.accountProfile!!.pendingApprovals.map { it.id })
        assertEquals(setOf("desktop"), state.value.removingDevices)
    }

    @Test fun removalNeedsACurrentOtherDeviceAndRetriesOnlyAfterFailure() {
        val edit = DeviceAction(owner, other.hash, approval = false)
        assertFalse(DeviceAction(owner, current.hash, approval = false).begin(state))
        assertFalse(DeviceAction(owner, "missing", approval = false).begin(state))
        state.value = connected.copy(accountProfile = profile.copy(allowSelfRemove = false))
        assertFalse(edit.begin(state))
        state.value = connected.copy(isCloudBusy = true)
        assertFalse(edit.begin(state))
        state.value = connected
        assertTrue(edit.begin(state))
        assertFalse(edit.begin(state))
        edit.finish(state, success = false)
        assertEquals(connected, state.value)
        assertTrue(edit.begin(state))
        edit.finish(state, success = true)
        assertEquals(listOf(current), state.value.myDevices)
        assertFalse(edit.begin(state))
    }

    @Test fun reconnectWithTheSameDeviceNeverConsumesTheNextDecision() {
        val edit = DeviceAction(owner, "desktop", approval = true)
        assertTrue(edit.begin(state))
        assertTrue(DeviceAction(owner, "desktop", approval = false).begin(state))
        state.value = state.value.disconnected()
        assertTrue(state.value.removingDevices.isEmpty())
        assertTrue(state.value.resolvingApprovals.isEmpty())
        assertFalse(edit.begin(state))
        state.value = connected.copy(cloudVersion = owner.version + 1)
        val replacement = DeviceAction(Binding(cloud, state.value.cloudVersion), "desktop", approval = true)
        assertTrue(replacement.begin(state))
        edit.finish(state, success = true)
        assertFalse(edit.begin(state))
        assertEquals(profile, state.value.accountProfile)
        assertEquals(setOf("desktop"), state.value.resolvingApprovals)
        state.value = connected.copy(cloudDevice = cloud.copy(library = "second"))
        assertFalse(edit.begin(state))
    }

    @Test fun failureAfterCommitCallsForRefreshInsteadOfRestoringAgain() = runBlocking {
        assertEquals("已恢复所选配置", afterRestore(0) {})
        val message = afterRestore(2) { throw IOException("测试读取中断") }
        assertTrue(message.contains("已恢复"))
        assertTrue(message.contains("跳过 2 个"))
        assertTrue(message.contains("刷新未完成"))
        assertFalse(message.contains("重试"))
        val failure = runCatching { afterRestore(0) { throw CancellationException() } }.exceptionOrNull()
        assertTrue(failure is CancellationException)
    }
}
