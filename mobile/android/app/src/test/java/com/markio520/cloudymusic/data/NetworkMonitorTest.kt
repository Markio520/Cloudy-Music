package com.markio520.cloudymusic.data

import org.junit.Assert.assertEquals
import org.junit.Test

class NetworkMonitorTest {
    @Test
    fun followsTheNetworkAndRegistersOnce() {
        var state = NetworkState(online = true)
        val listeners = mutableListOf<() -> Unit>()
        val monitor = NetworkMonitor({ state }, { listeners += it })
        assertEquals(true, monitor.state.value.online)
        state = NetworkState()
        monitor.state
        listeners.single()()
        assertEquals(false, monitor.state.value.online)
    }

    @Test
    fun aPhoneThatRefusesTheListenerStillGetsAnswers() {
        var state = NetworkState()
        val monitor = NetworkMonitor({ state }, { throw SecurityException("Android 11") })
        assertEquals(false, monitor.state.value.online)
        state = NetworkState(online = true, wifi = true)
        assertEquals(true, monitor.now().wifi)
        assertEquals(true, monitor.state.value.online)
        assertEquals(NetworkState(), NetworkMonitor({ throw SecurityException() }, {}).now())
    }
}
