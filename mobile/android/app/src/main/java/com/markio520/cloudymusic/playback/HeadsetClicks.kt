package com.markio520.cloudymusic.playback

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Clicks of a headset with a single button: one plays or pauses, two skip, three go back. Runs once the clicks
 * have stopped for [windowMs]. A third click never counts as a new first one.
 */
internal class HeadsetClicks(
    private val scope: CoroutineScope,
    private val windowMs: Long,
    private val onClicks: (Int) -> Unit,
) {
    private var clicks = 0
    private var wait: Job? = null

    fun click() {
        wait?.cancel()
        if (++clicks == MAX_CLICKS) return finish()
        wait = scope.launch {
            delay(windowMs)
            finish()
        }
    }

    fun cancel() {
        wait?.cancel()
        wait = null
        clicks = 0
    }

    private fun finish() {
        val count = clicks
        clicks = 0
        onClicks(count)
    }

    private companion object {
        const val MAX_CLICKS = 3
    }
}
