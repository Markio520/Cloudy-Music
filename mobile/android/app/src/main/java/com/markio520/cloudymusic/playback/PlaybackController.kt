package com.markio520.cloudymusic.playback

import android.content.ComponentName
import android.content.Context
import android.net.Uri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.guava.await
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

data class PlaybackUiState(
    val currentTrack: TrackItem? = null,
    val queue: List<TrackItem> = emptyList(),
    val currentIndex: Int = -1,
    val isPlaying: Boolean = false,
    val isBuffering: Boolean = false,
    val positionMs: Long = 0L,
    val durationMs: Long = 0L,
    val playMode: PlayMode = PlayMode.SEQUENTIAL,
    val lyrics: List<LyricLine> = emptyList(),
    val errorMessage: String? = null,
)

/**
 * Coordinates Media3 [MediaController], playback queue, lyrics parsing via Go shared core,
 * declarative stream resolution, and progress persistence.
 */
class PlaybackController(
    private val context: Context,
    private val repository: CloudyRepository,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var controller: MediaController? = null
    private var tickerJob: Job? = null
    private var lastSavedAt = 0L

    private val _state = MutableStateFlow(PlaybackUiState())
    val state: StateFlow<PlaybackUiState> = _state.asStateFlow()

    private val playerListener = object : Player.Listener {
        override fun onIsPlayingChanged(isPlaying: Boolean) {
            _state.update { it.copy(isPlaying = isPlaying, isBuffering = false) }
            if (isPlaying) startTicker() else {
                stopTicker()
                persistSnapshot()
            }
        }

        override fun onPlaybackStateChanged(playbackState: Int) {
            val buffering = playbackState == Player.STATE_BUFFERING
            val dur = controller?.duration?.takeIf { it > 0 } ?: _state.value.currentTrack?.durationMs ?: 0L
            _state.update { it.copy(isBuffering = buffering, durationMs = dur) }
            if (playbackState == Player.STATE_ENDED) {
                handleTrackEnded()
            }
        }

        override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
            val ctrl = controller ?: return
            val idx = ctrl.currentMediaItemIndex
            val queue = _state.value.queue
            if (idx in queue.indices) {
                val track = queue[idx]
                _state.update {
                    it.copy(
                        currentTrack = track,
                        currentIndex = idx,
                        positionMs = 0L,
                        durationMs = track.durationMs,
                        errorMessage = null,
                    )
                }
                scope.launch {
                    repository.recordRecentPlay(track.identityKey)
                    loadLyricsFor(track)
                }
                persistSnapshot()
            }
        }

        override fun onPlayerError(error: PlaybackException) {
            _state.update {
                it.copy(
                    isPlaying = false,
                    isBuffering = false,
                    errorMessage = "播放遇到问题: ${error.localizedMessage ?: "无法解码或读取音频"}",
                )
            }
        }
    }

    fun connect() {
        if (controller != null) return
        scope.launch {
            try {
                val token = SessionToken(context, ComponentName(context, CloudyPlaybackService::class.java))
                val ctrl = MediaController.Builder(context, token).buildAsync().await()
                controller = ctrl
                ctrl.addListener(playerListener)
                restoreSnapshotIfIdle()
            } catch (t: Throwable) {
                _state.update { it.copy(errorMessage = "媒体服务连接失败: ${t.message}") }
            }
        }
    }

    private suspend fun restoreSnapshotIfIdle() {
        if (_state.value.currentTrack != null) return
        val snap = repository.loadPlaybackSnapshot() ?: return
        if (snap.queue.isEmpty() || snap.index !in snap.queue.indices) return
        val track = snap.queue[snap.index]
        _state.update {
            it.copy(
                queue = snap.queue,
                currentIndex = snap.index,
                currentTrack = track,
                positionMs = snap.positionMs,
                durationMs = track.durationMs,
                playMode = snap.playMode,
            )
        }
        applyPlayModeToController(snap.playMode)
        loadLyricsFor(track)
    }

    fun playQueue(tracks: List<TrackItem>, startIndex: Int = 0) {
        if (tracks.isEmpty()) return
        val safeIndex = startIndex.coerceIn(0, tracks.lastIndex)
        val target = tracks[safeIndex]
        _state.update {
            it.copy(
                queue = tracks,
                currentIndex = safeIndex,
                currentTrack = target,
                positionMs = 0L,
                durationMs = target.durationMs,
                isBuffering = true,
                errorMessage = null,
            )
        }
        scope.launch {
            playResolvedAt(tracks, safeIndex)
        }
    }

    private suspend fun playResolvedAt(queue: List<TrackItem>, index: Int) {
        val target = queue[index]
        var playableTrack = target
        if (playableTrack.uri.isBlank() && playableTrack.rawSourceJson.isNotBlank()) {
            val resolved = repository.resolveDeclarativeTrack(playableTrack)
            if (resolved == null) {
                _state.update {
                    it.copy(
                        isBuffering = false,
                        isPlaying = false,
                        errorMessage = "音源未能解析《${target.title}》的可播放地址",
                    )
                }
                return
            }
            playableTrack = target.copy(
                uri = resolved.url,
                format = resolved.format.ifBlank { target.format },
                durationMs = if (resolved.durationMs > 0) resolved.durationMs else target.durationMs,
            )
            val updatedQueue = queue.toMutableList().apply { this[index] = playableTrack }
            _state.update { it.copy(queue = updatedQueue, currentTrack = playableTrack) }
        }
        if (playableTrack.uri.isBlank()) {
            _state.update {
                it.copy(
                    isBuffering = false,
                    isPlaying = false,
                    errorMessage = "《${target.title}》暂无本地文件或可用音源链接",
                )
            }
            return
        }

        val ctrl = controller
        if (ctrl == null) {
            connect()
            delay(250)
        }
        val activeCtrl = controller ?: return

        val mediaItems = _state.value.queue.map { track ->
            val effectiveUri = if (track.identityKey == playableTrack.identityKey) playableTrack.uri else track.uri
            buildMediaItem(track, effectiveUri)
        }
        activeCtrl.setMediaItems(mediaItems, index, 0L)
        applyPlayModeToController(_state.value.playMode)
        activeCtrl.prepare()
        activeCtrl.play()

        repository.recordRecentPlay(playableTrack.identityKey)
        loadLyricsFor(playableTrack)
        persistSnapshot()
    }

    private fun buildMediaItem(track: TrackItem, effectiveUri: String): MediaItem {
        val meta = MediaMetadata.Builder()
            .setTitle(track.title)
            .setArtist(track.artist)
            .setAlbumTitle(track.album)
            .apply {
                if (track.coverUri.isNotBlank()) {
                    setArtworkUri(Uri.parse(track.coverUri))
                }
            }
            .build()
        return MediaItem.Builder()
            .setMediaId(track.identityKey)
            .setUri(effectiveUri.ifBlank { "about:blank" })
            .setMediaMetadata(meta)
            .build()
    }

    fun togglePlayPause() {
        val ctrl = controller ?: return
        if (ctrl.mediaItemCount == 0 && _state.value.currentTrack != null) {
            val st = _state.value
            scope.launch {
                playResolvedAt(st.queue, st.currentIndex.coerceAtLeast(0))
                if (st.positionMs > 0L) {
                    delay(150)
                    controller?.seekTo(st.positionMs)
                }
            }
            return
        }
        if (ctrl.isPlaying) ctrl.pause() else ctrl.play()
    }

    fun seekTo(positionMs: Long) {
        val clamped = positionMs.coerceAtLeast(0L)
        controller?.seekTo(clamped)
        _state.update { it.copy(positionMs = clamped) }
        persistSnapshot()
    }

    fun skipToNext() {
        val st = _state.value
        if (st.queue.isEmpty()) return
        val nextIndex = when (st.playMode) {
            PlayMode.SHUFFLE -> if (st.queue.size > 1) {
                (st.queue.indices - st.currentIndex).random()
            } else 0
            else -> (st.currentIndex + 1) % st.queue.size
        }
        playQueue(st.queue, nextIndex)
    }

    fun skipToPrevious() {
        val st = _state.value
        if (st.queue.isEmpty()) return
        if (st.positionMs > 4000L) {
            seekTo(0L)
            return
        }
        val prevIndex = if (st.currentIndex <= 0) st.queue.lastIndex else st.currentIndex - 1
        playQueue(st.queue, prevIndex)
    }

    fun cyclePlayMode() {
        val next = when (_state.value.playMode) {
            PlayMode.SEQUENTIAL -> PlayMode.REPEAT_ONE
            PlayMode.REPEAT_ONE -> PlayMode.SHUFFLE
            PlayMode.SHUFFLE -> PlayMode.SEQUENTIAL
        }
        _state.update { it.copy(playMode = next) }
        applyPlayModeToController(next)
        persistSnapshot()
    }

    fun addToQueueNext(track: TrackItem) {
        val st = _state.value
        if (st.queue.isEmpty()) {
            playQueue(listOf(track), 0)
            return
        }
        val list = st.queue.toMutableList()
        val insertIdx = (st.currentIndex + 1).coerceIn(0, list.size)
        list.add(insertIdx, track)
        _state.update { it.copy(queue = list) }
        controller?.addMediaItem(insertIdx, buildMediaItem(track, track.uri))
        persistSnapshot()
    }

    fun removeFromQueue(index: Int) {
        val st = _state.value
        if (index !in st.queue.indices) return
        val list = st.queue.toMutableList().apply { removeAt(index) }
        controller?.removeMediaItem(index)
        val newIndex = when {
            list.isEmpty() -> -1
            index < st.currentIndex -> st.currentIndex - 1
            index == st.currentIndex -> st.currentIndex.coerceAtMost(list.lastIndex)
            else -> st.currentIndex
        }
        _state.update {
            it.copy(
                queue = list,
                currentIndex = newIndex,
                currentTrack = list.getOrNull(newIndex),
            )
        }
        persistSnapshot()
    }

    fun clearError() {
        _state.update { it.copy(errorMessage = null) }
    }

    private fun applyPlayModeToController(mode: PlayMode) {
        val ctrl = controller ?: return
        when (mode) {
            PlayMode.SEQUENTIAL -> {
                ctrl.shuffleModeEnabled = false
                ctrl.repeatMode = Player.REPEAT_MODE_ALL
            }
            PlayMode.REPEAT_ONE -> {
                ctrl.shuffleModeEnabled = false
                ctrl.repeatMode = Player.REPEAT_MODE_ONE
            }
            PlayMode.SHUFFLE -> {
                ctrl.shuffleModeEnabled = true
                ctrl.repeatMode = Player.REPEAT_MODE_ALL
            }
        }
    }

    private fun handleTrackEnded() {
        if (_state.value.playMode == PlayMode.REPEAT_ONE) {
            seekTo(0L)
            controller?.play()
        } else {
            skipToNext()
        }
    }

    private suspend fun loadLyricsFor(track: TrackItem) {
        var raw = track.lyricsText
        if (raw.isBlank() && track.rawSourceJson.isNotBlank()) {
            raw = repository.fetchDeclarativeLyrics(track).orEmpty()
        }
        if (raw.isBlank()) {
            _state.update { it.copy(lyrics = emptyList()) }
            return
        }
        val isYrc = raw.trimStart().startsWith("[") && raw.contains("(") && raw.contains(",0)")
        val res = if (isYrc) {
            CloudyCore.parseLyrics(yrc = raw)
        } else {
            CloudyCore.parseLyrics(lrc = raw)
        }
        _state.update { it.copy(lyrics = res.data.orEmpty()) }
    }

    private fun startTicker() {
        if (tickerJob?.isActive == true) return
        tickerJob = scope.launch {
            while (isActive) {
                val ctrl = controller
                if (ctrl != null) {
                    val pos = ctrl.currentPosition.coerceAtLeast(0L)
                    val dur = ctrl.duration.takeIf { it > 0 } ?: _state.value.durationMs
                    _state.update { it.copy(positionMs = pos, durationMs = dur) }
                    val now = System.currentTimeMillis()
                    if (now - lastSavedAt > 5000L) {
                        lastSavedAt = now
                        persistSnapshot()
                    }
                }
                delay(60L)
            }
        }
    }

    private fun stopTicker() {
        tickerJob?.cancel()
        tickerJob = null
    }

    private fun persistSnapshot() {
        val st = _state.value
        if (st.queue.isEmpty()) return
        scope.launch(Dispatchers.IO) {
            repository.savePlaybackSnapshot(
                queueKeys = st.queue.map { it.identityKey },
                index = st.currentIndex.coerceAtLeast(0),
                positionMs = st.positionMs,
                mode = st.playMode,
            )
        }
    }

    fun release() {
        stopTicker()
        persistSnapshot()
        controller?.removeListener(playerListener)
        controller?.release()
        controller = null
    }
}
