package com.markio520.cloudymusic.playback

import androidx.media3.common.Player
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

internal fun TrackItem.confirmedStartPosition(requested: Long?): Long? =
    requested?.coerceIn(0L, durationMs.takeIf { it > 0L } ?: Long.MAX_VALUE)

/** An Auto client can insert anywhere, remove, or move an item. Only Media3 knows the final order. */
internal fun externalQueueOrder(
    previous: List<TrackItem>,
    additions: List<TrackItem>,
    ids: List<String>,
): List<TrackItem>? {
    val known = previous.associateByTo(HashMap<String, TrackItem>()) { it.identityKey }
    additions.associateByTo(known) { it.identityKey }
    return ids.map { known[it] ?: return null }
}

/** Queue edits and Media3 events can briefly disagree. Never attach one row's time to another. */
internal fun PlaybackUiState.atPlayerPosition(index: Int, mediaId: String?, position: Long): PlaybackUiState? {
    if (index != currentIndex || mediaId == null || mediaId != currentTrack?.identityKey ||
        mediaId != queue.getOrNull(index)?.identityKey
    ) return null
    return copy(positionMs = position.coerceAtLeast(0L))
}

/** Called only on the controller's serial writer. A failed transaction leaves the previous checkpoint intact. */
internal class PlaybackSnapshotWriter(
    private val write: (List<String>?, Int, Long, PlayMode) -> Unit,
) {
    private var queue: List<TrackItem>? = null
    private var index = 0
    private var position = 0L
    private var mode: PlayMode? = null

    fun save(state: PlaybackUiState) {
        if (state.queue.isNotEmpty() && (state.currentTrack == null ||
                state.queue.getOrNull(state.currentIndex)?.identityKey != state.currentTrack.identityKey)
        ) return
        val changed = queue?.sameQueue(state.queue) != true
        val row = state.currentIndex.coerceAtLeast(0)
        if (!changed && row == index && position == state.positionMs && mode == state.playMode) return
        write(if (changed) state.queue.map { it.identityKey } else null, row, state.positionMs, state.playMode)
        queue = state.queue
        index = row
        position = state.positionMs
        mode = state.playMode
    }
}

/** One resume lookup per selection, including a return to the exact same media ID. */
internal class PendingResume(private val scope: CoroutineScope) {
    private var job: Job? = null

    fun read(load: suspend () -> Long?, apply: (Long) -> Unit) {
        cancel()
        job = scope.launch {
            val position = load() ?: return@launch
            if (isActive && position > 0L) apply(position)
        }
    }

    fun cancel() {
        job?.cancel()
        job = null
    }
}

internal fun canRecoverPlayback(playWhenReady: Boolean, suppression: Int, inCall: Boolean): Boolean =
    playWhenReady && suppression == Player.PLAYBACK_SUPPRESSION_REASON_NONE && !inCall

internal fun keepPlaybackService(playWhenReady: Boolean, itemCount: Int, state: Int): Boolean =
    playWhenReady && itemCount > 0 && (state == Player.STATE_READY || state == Player.STATE_BUFFERING)

/** Service callbacks and Media3 session requests run on the main thread. */
internal class PlaybackServiceGate {
    private enum class State { NEW, STARTING, READY, CLOSED }
    private var state = State.NEW
    val ready: Boolean get() = state == State.READY

    fun ensureStarted(accepted: Boolean, initialize: () -> Unit): Boolean {
        if (!accepted) return false
        if (state == State.NEW) {
            state = State.STARTING
            initialize()
            if (state == State.STARTING) state = State.READY
        }
        return ready
    }

    fun close() {
        state = State.CLOSED
    }
}

/** A remote pause while waiting for connectivity changes no player flag, so no listener fires. */
internal fun externalPause(commands: Player.Commands, playWhenReady: Boolean): Boolean =
    commands.contains(Player.COMMAND_STOP) ||
        (!playWhenReady && commands.contains(Player.COMMAND_PLAY_PAUSE))
