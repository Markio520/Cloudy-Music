package com.markio520.cloudymusic.ui.player

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.withFrameNanos
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.LyricFrame
import com.markio520.cloudymusic.model.LyricMotionConfig
import com.markio520.cloudymusic.model.LyricMotionTrack
import kotlin.math.abs
import kotlin.math.ceil
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.transformLatest

/**
 * What the lyric styles of docs/architecture/lyric-motion.md play from. [position] is the media time, the player's
 * position with the song's offset added, which may be below 0. It is read off the composition.
 */
internal class LyricMotionSource(
    val config: LyricMotionConfig,
    val playing: Boolean,
    val speed: Float,
    val position: () -> Long,
)

/** The media time a song's lyrics show, and where the reading is at it. Only drawing reads [pos]. */
@Stable
internal class LyricMotionState(lines: List<LyricLine>, config: LyricMotionConfig, posMs: Long) {
    val track = LyricMotionTrack(lines, plain = false)
    private val time = mutableLongStateOf(posMs)
    val pos: Long get() = time.longValue
    var config by mutableStateOf(config)
        private set
    var frame by mutableStateOf(track.at(config, posMs))
        private set

    /** Told of a new reading place, or of a jump, before it shows: the list scrolls in the same frame. */
    var onMove: ((next: LyricFrame, jump: Boolean) -> Unit)? = null

    /** Frames asked for since the start, for the tests. */
    var frames = 0
        internal set

    /** Texts laid out: once a line, whatever moves. For the tests too. */
    var layouts = 0
        internal set

    fun show(posMs: Long, jump: Boolean) {
        val next = track.at(config, posMs)
        if (jump || next.anchor != frame.anchor) onMove?.invoke(next, jump)
        time.longValue = posMs
        frame = next
    }

    fun restyle(next: LyricMotionConfig) {
        if (next == config) return
        config = next
        frame = track.at(next, pos)
    }
}

@Composable
internal fun rememberLyricMotion(lines: List<LyricLine>, source: LyricMotionSource): LyricMotionState {
    val state = remember(lines) { LyricMotionState(lines, source.config, source.position()) }
    state.restyle(source.config)
    val report by rememberUpdatedState(source.position)
    LaunchedEffect(state, source.config, source.playing, source.speed) {
        if (source.playing) state.play(source.speed) { report() } else state.follow { report() }
    }
    return state
}

/** Paused: stays on the frame it is on, and goes where the listener seeks to. */
private suspend fun LyricMotionState.follow(report: () -> Long) = snapshotFlow(report).collect {
    val off = abs(it - pos)
    if (off >= STAY_MS) show(it, jump = off >= LEAD_MS)
}

/**
 * Playing: runs between the player's reports, about 16 a second, and corrects itself by them without going back.
 * A frame is asked for only while [LyricMotionTrack.next] has something to draw; till then it sleeps.
 */
@OptIn(ExperimentalCoroutinesApi::class)
internal suspend fun LyricMotionState.play(speed: Float, report: () -> Long) {
    val rate = if (speed.isFinite()) speed.toDouble().coerceIn(0.25, 4.0) else 1.0
    val lead = (LEAD_MS * rate).coerceIn(LEAD_MS.toDouble(), 400.0)
    var at = pos.toDouble()
    var seen = Long.MIN_VALUE
    var last = Long.MIN_VALUE
    while (true) {
        var held = false
        frames++
        withFrameNanos { t ->
            val said = report()
            val step = if (last == Long.MIN_VALUE) 0.0 else (t - last) / 1e6 * rate
            last = t
            var to = at + step
            var jump = false
            if (said != seen) {
                seen = said
                val off = said - to
                if (off > lead || off < -lead) {
                    to = said.toDouble()
                    jump = true
                } else {
                    // Half as fast again at most, and never backwards.
                    to += (off * 0.2).coerceIn(-step / 2, step / 2)
                }
            } else if (to > said + lead) {
                // No news of the player: it has stopped for data, or is about to say so.
                to = maxOf(at, said + lead)
                held = to == at
            }
            at = to
            if (jump || to.toLong() != pos) show(to.toLong(), jump)
        }
        if (held) {
            snapshotFlow(report).first { it != seen }
            continue
        }
        val next = track.next(config, pos)
        if (next.moving) continue
        // Each report sets the time to wake again, so that a seek within the rest is no surprise.
        val from = pos - lead
        snapshotFlow(report).transformLatest { said ->
            if (said >= from && (!next.wakes || said < next.wakeMs)) {
                if (!next.wakes) return@transformLatest
                delay(ceil((next.wakeMs - maxOf(said, pos)) / rate).toLong().coerceAtLeast(1L))
            }
            emit(Unit)
        }.first()
    }
}

/** The most the lyrics go on past the player's last report; farther off than this is a jump. */
private const val LEAD_MS = 250L

/** Closer than this to where the player says it paused, the picture stays as it is. */
private const val STAY_MS = 80L
