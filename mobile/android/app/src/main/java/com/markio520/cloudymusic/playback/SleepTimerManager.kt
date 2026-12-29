package com.markio520.cloudymusic.playback

import android.os.SystemClock
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

enum class SleepTimerMode(val label: String) {
    OFF("关闭"),
    DURATION("倒计时"),
    AFTER_CURRENT_TRACK("播完当前歌曲"),
    AFTER_N_TRACKS("播完指定首数"),
}

data class SleepTimerState(
    val active: Boolean = false,
    val mode: SleepTimerMode = SleepTimerMode.OFF,
    val remainingMs: Long = 0L,
    val remainingTracks: Int = 0,
    val fadeOutEnabled: Boolean = true,
    val summaryText: String = "",
)

/**
 * Manages background sleep timer countdowns (duration-based, after current track,
 * or after N tracks) with optional 10-second linear volume fade-out.
 */
class SleepTimerManager(
    private val scope: CoroutineScope,
    private val onPausePlayback: () -> Unit,
    private val onSetVolume: (Float) -> Unit,
    private val onGetVolume: () -> Float = { 1.0f },
    private val nowMs: () -> Long = { monotonicNowMs() },
    private val tickMs: (remainingMs: Long, fadeOut: Boolean) -> Long = ::sleepTimerTickMs,
) {
    private val _state = MutableStateFlow(SleepTimerState())
    val state: StateFlow<SleepTimerState> = _state.asStateFlow()

    private var timerJob: Job? = null
    private var endTimeMs: Long = 0L
    private var fadingOut: Boolean = false
    private var savedVolume: Float = 1.0f

    fun startDuration(minutes: Int, fadeOut: Boolean = _state.value.fadeOutEnabled) {
        val clampedMinutes = clampSleepTimerMinutes(minutes)
        restoreVolumeIfFading()
        timerJob?.cancel()
        val durationMs = clampedMinutes * 60_000L
        endTimeMs = nowMs() + durationMs
        _state.value = SleepTimerState(
            active = true,
            mode = SleepTimerMode.DURATION,
            remainingMs = durationMs,
            remainingTracks = 0,
            fadeOutEnabled = fadeOut,
            summaryText = formatSleepTimerSummary(SleepTimerMode.DURATION, durationMs, 0),
        )
        startCountdownLoop()
    }

    /** More time for the running countdown, or a new one. */
    fun extend(minutes: Int = EXTEND_MINUTES) {
        val current = _state.value
        if (!current.active || current.mode != SleepTimerMode.DURATION) return startDuration(minutes)
        restoreVolumeIfFading()
        timerJob?.cancel()
        endTimeMs = minOf(endTimeMs + minutes * 60_000L, nowMs() + MAX_MINUTES * 60_000L)
        startCountdownLoop()
    }

    fun startAfterCurrentTrack(fadeOut: Boolean = _state.value.fadeOutEnabled) {
        restoreVolumeIfFading()
        timerJob?.cancel()
        endTimeMs = 0L
        _state.value = SleepTimerState(
            active = true,
            mode = SleepTimerMode.AFTER_CURRENT_TRACK,
            remainingMs = 0L,
            remainingTracks = 1,
            fadeOutEnabled = fadeOut,
            summaryText = formatSleepTimerSummary(SleepTimerMode.AFTER_CURRENT_TRACK, 0L, 1),
        )
    }

    fun startAfterTracks(count: Int, fadeOut: Boolean = _state.value.fadeOutEnabled) {
        val clamped = clampSleepTimerTracks(count)
        restoreVolumeIfFading()
        timerJob?.cancel()
        endTimeMs = 0L
        _state.value = SleepTimerState(
            active = true,
            mode = SleepTimerMode.AFTER_N_TRACKS,
            remainingMs = 0L,
            remainingTracks = clamped,
            fadeOutEnabled = fadeOut,
            summaryText = formatSleepTimerSummary(SleepTimerMode.AFTER_N_TRACKS, 0L, clamped),
        )
    }

    fun setFadeOutEnabled(enabled: Boolean) {
        if (!enabled) restoreVolumeIfFading()
        val current = _state.value
        _state.value = current.copy(fadeOutEnabled = enabled)
    }

    fun cancel() {
        timerJob?.cancel()
        timerJob = null
        endTimeMs = 0L
        restoreVolumeIfFading()
        _state.value = SleepTimerState(fadeOutEnabled = _state.value.fadeOutEnabled)
    }

    /**
     * Called when a track finishes playing naturally (auto-transition or end of queue).
     * Returns true if the sleep timer triggered and paused playback.
     */
    fun onTrackCompleted(): Boolean {
        val current = _state.value
        if (!current.active) return false
        if (current.mode != SleepTimerMode.AFTER_CURRENT_TRACK &&
            current.mode != SleepTimerMode.AFTER_N_TRACKS
        ) {
            return false
        }
        val nextRemaining = (current.remainingTracks - 1).coerceAtLeast(0)
        if (nextRemaining <= 0) {
            triggerStop()
            return true
        }
        _state.value = current.copy(
            remainingTracks = nextRemaining,
            summaryText = formatSleepTimerSummary(current.mode, 0L, nextRemaining),
        )
        return false
    }

    /**
     * Evaluates the duration countdown at [currentTimeMs]. Exposed internally for deterministic testing.
     * Returns true if the timer expired and paused playback.
     */
    internal fun tick(currentTimeMs: Long = nowMs()): Boolean {
        val current = _state.value
        if (!current.active || current.mode != SleepTimerMode.DURATION) return false
        val remaining = (endTimeMs - currentTimeMs).coerceAtLeast(0L)
        if (remaining <= 0L) {
            triggerStop()
            return true
        }
        if (current.fadeOutEnabled) updateFade(remaining)
        _state.value = current.copy(
            remainingMs = remaining,
            summaryText = formatSleepTimerSummary(SleepTimerMode.DURATION, remaining, 0),
        )
        return false
    }

    /** Follow media position, including seeks. Only a natural completion consumes a track. */
    internal fun onTrackProgress(positionMs: Long, durationMs: Long) {
        if (!stopsAfterThisTrack || !_state.value.fadeOutEnabled) return
        if (durationMs <= 0L) return restoreVolumeIfFading()
        updateFade((durationMs - positionMs).coerceAtLeast(0L))
    }

    private fun updateFade(remainingMs: Long) {
        if (remainingMs > FADE_OUT_WINDOW_MS) return restoreVolumeIfFading()
        if (!fadingOut) {
            fadingOut = true
            savedVolume = onGetVolume().coerceIn(0f, 1f)
        }
        onSetVolume(savedVolume * computeFadeOutVolumeFactor(remainingMs))
    }

    /** True while the song now playing is the last one before the timer stops playback. */
    val stopsAfterThisTrack: Boolean
        get() = _state.value.let {
            it.active && it.remainingTracks == 1 &&
                (it.mode == SleepTimerMode.AFTER_CURRENT_TRACK || it.mode == SleepTimerMode.AFTER_N_TRACKS)
        }

    fun isFadingOut(): Boolean = fadingOut

    fun release() {
        cancel()
    }

    private fun startCountdownLoop() {
        timerJob = scope.launch {
            while (isActive) {
                if (tick(nowMs())) break
                delay(tickMs(endTimeMs - nowMs(), _state.value.fadeOutEnabled))
            }
        }
    }

    private fun triggerStop() {
        timerJob?.cancel()
        timerJob = null
        endTimeMs = 0L
        val keepFadeOutPref = _state.value.fadeOutEnabled
        onPausePlayback()
        restoreVolumeIfFading()
        _state.value = SleepTimerState(fadeOutEnabled = keepFadeOutPref)
    }

    private fun restoreVolumeIfFading() {
        if (fadingOut) {
            fadingOut = false
            onSetVolume(savedVolume)
        }
    }

    companion object {
        val PRESET_MINUTES = listOf(10, 15, 30, 45, 60, 90)
        const val EXTEND_MINUTES = 10
        const val FADE_OUT_WINDOW_MS = 10_000L
        const val MIN_MINUTES = 1
        const val MAX_MINUTES = 720
        const val MIN_TRACKS = 1
        const val MAX_TRACKS = 99
    }
}

/** Until the shown time changes by a second. The fade at the end needs finer steps. */
internal fun sleepTimerTickMs(remainingMs: Long, fadeOut: Boolean): Long = when {
    remainingMs <= 0L -> 1L
    fadeOut && remainingMs <= SleepTimerManager.FADE_OUT_WINDOW_MS -> minOf(250L, remainingMs)
    else -> (remainingMs - 1) % 1_000L + 1
}

private fun monotonicNowMs(): Long =
    runCatching { SystemClock.elapsedRealtime() }.getOrElse { System.nanoTime() / 1_000_000L }

internal fun clampSleepTimerMinutes(minutes: Int): Int =
    minutes.coerceIn(SleepTimerManager.MIN_MINUTES, SleepTimerManager.MAX_MINUTES)

internal fun clampSleepTimerTracks(count: Int): Int =
    count.coerceIn(SleepTimerManager.MIN_TRACKS, SleepTimerManager.MAX_TRACKS)

internal fun computeFadeOutVolumeFactor(remainingMs: Long, windowMs: Long = SleepTimerManager.FADE_OUT_WINDOW_MS): Float {
    if (windowMs <= 0L) return 0f
    return (remainingMs.toFloat() / windowMs.toFloat()).coerceIn(0f, 1f)
}

internal fun formatSleepTimerSummary(mode: SleepTimerMode, remainingMs: Long, remainingTracks: Int): String = when (mode) {
    SleepTimerMode.OFF -> ""
    SleepTimerMode.AFTER_CURRENT_TRACK -> "播完当前歌曲后停止"
    SleepTimerMode.AFTER_N_TRACKS -> "播完 $remainingTracks 首后停止"
    SleepTimerMode.DURATION -> "${formatSleepClock(remainingMs)} 后停止"
}

internal fun SleepTimerState.badgeText(): String = when {
    !active -> ""
    mode == SleepTimerMode.DURATION -> formatSleepClock(remainingMs)
    else -> "剩 $remainingTracks 首"
}

private fun formatSleepClock(remainingMs: Long): String {
    val totalSeconds = ((remainingMs + 999L) / 1000L).coerceAtLeast(0L)
    val hours = totalSeconds / 3600L
    val minutes = (totalSeconds % 3600L) / 60L
    val seconds = totalSeconds % 60L
    return if (hours > 0L) {
        "%d:%02d:%02d".format(hours, minutes, seconds)
    } else {
        "%02d:%02d".format(minutes, seconds)
    }
}
