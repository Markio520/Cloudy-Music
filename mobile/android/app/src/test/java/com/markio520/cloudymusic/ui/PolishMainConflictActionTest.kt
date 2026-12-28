package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.DevicePairingInvite
import com.markio520.cloudymusic.data.CloudyRepository.Binding
import com.markio520.cloudymusic.data.SyncSummary
import com.markio520.cloudymusic.model.SyncConflictNotice
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test

class PolishMainConflictActionTest {
    private val device = CloudDevice("https://example.invalid", "test", "one")
    private val owner = Binding(device, 31)
    private val first = SyncConflictNotice(1L, "测试通知", "甲", 2L)
    private val second = first.copy(id = first.id + (1L shl 32), detail = "乙")
    private val initial = MainUiState(cloudDevice = device, cloudVersion = owner.version, syncConflicts = listOf(first, second))
    private val state = MutableStateFlow(initial)

    @Test fun simultaneousTapsClaimOnlyTheirOwnNotification() = runBlocking {
        val resume = CompletableDeferred<Unit>()
        var calls = 0
        val pending = launch(start = CoroutineStart.UNDISPATCHED) {
            state.acknowledgeConflict(owner, first.id, { fail() }) {
                calls++
                resume.await()
                listOf(second)
            }
        }
        assertEquals(setOf(first.id), state.value.dismissingConflicts)
        state.acknowledgeConflict(owner, first.id, { fail() }) { calls++; null }
        state.acknowledgeConflict(owner, second.id, { fail() }) {
            assertEquals(setOf(first.id, second.id), state.value.dismissingConflicts)
            null
        }
        assertEquals(setOf(first.id), state.value.dismissingConflicts)
        resume.complete(Unit)
        pending.join()
        assertEquals(1, calls)
        assertEquals(initial.copy(syncConflicts = listOf(second)), state.value)
        state.acknowledgeConflict(owner, first.id, { fail() }) { calls++; null }
        assertEquals(1, calls)
    }

    @Test fun failureAndCancellationAllowRetryWithoutDroppingANotice() = runBlocking {
        var failures = 0
        state.acknowledgeConflict(owner, first.id, { failures++ }) { throw IOException() }
        assertEquals(1, failures)
        assertEquals(initial, state.value)
        val cancelled = runCatching {
            state.acknowledgeConflict(owner, first.id, { failures++ }) { throw CancellationException() }
        }
        assertTrue(cancelled.exceptionOrNull() is CancellationException)
        assertEquals(1, failures)
        assertEquals(initial, state.value)
        state.acknowledgeConflict(owner, first.id, { fail() }) { listOf(second) }
        assertEquals(initial.copy(syncConflicts = listOf(second)), state.value)
    }

    @Test fun previousSessionCannotCloseOrUnlockAReusedId() = runBlocking {
        val replacement = initial.copy(cloudVersion = owner.version + 1, dismissingConflicts = setOf(first.id))
        state.acknowledgeConflict(owner, first.id, { fail() }) {
            state.value = replacement
            emptyList()
        }
        assertEquals(replacement, state.value)
        state.acknowledgeConflict(owner, second.id, { fail() }) { error("stale request") }
        assertEquals(replacement, state.value)
        val clean = replacement.disconnected()
        assertTrue(clean.syncConflicts.isEmpty() && clean.dismissingConflicts.isEmpty())
    }

    @Test fun resettingTheBindingReleasesBusyRowsOnlyOnAnActualGenerationChange() = runBlocking {
        val busy = initial.copy(isCloudBusy = true, removingDevices = setOf("a"),
            resolvingApprovals = setOf("b"), dismissingConflicts = setOf(first.id))
        state.value = busy
        var calls = 0
        state.acknowledgeConflict(owner, second.id, { fail() }) { calls++; null }
        assertEquals(0, calls)
        assertEquals(busy.copy(isCloudBusy = false), busy.finishCloudChange(owner.version))
        assertEquals(initial.copy(cloudVersion = owner.version + 1, syncConflicts = emptyList()),
            busy.finishCloudChange(owner.version + 1))
    }

    @Test fun partialLogoutKeepsARetryRouteWithoutShowingThePreviousInvitationOrSyncSummary() {
        val prior = initial.copy(
            isCloudBusy = true, deviceInvite = DevicePairingInvite("sample", "sample", 99),
            lastSyncAt = 88, lastSyncSummary = SyncSummary(1, 0, 0, 12),
        )
        assertEquals(prior.copy(isCloudBusy = false), prior.finishCloudChange(owner.version))
        val reset = prior.finishCloudChange(owner.version + 1)
        assertEquals(device, reset.cloudDevice)
        assertNull(reset.deviceInvite)
        assertNull(reset.lastSyncSummary)
        assertEquals(0L, reset.lastSyncAt)
        assertFalse(reset.isCloudBusy)
    }
}
