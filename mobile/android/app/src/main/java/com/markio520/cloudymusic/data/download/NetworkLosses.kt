package com.markio520.cloudymusic.data.download

/** Counts how often the default network went away, also when another one took over without a gap. */
internal class NetworkLosses {
    private var losses = 0L
    private var current: Any? = null

    @Synchronized
    fun get(): Long = losses

    @Synchronized
    fun onAvailable(network: Any) {
        if (current != null && current != network) losses++
        current = network
    }

    @Synchronized
    fun onLost() {
        losses++
        current = null
    }
}
