package com.markio520.cloudymusic.playback

import android.app.ActivityManager
import android.content.ComponentName
import android.content.Context
import android.database.sqlite.SQLiteException
import android.media.AudioManager
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.Build
import android.os.SystemClock
import java.io.File
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackException
import androidx.media3.common.PlaybackParameters
import androidx.media3.common.Player
import androidx.media3.common.Timeline
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.audio.ProAudioManager
import com.markio520.cloudymusic.data.stats.EffectiveListenTracker
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.data.stats.ListeningPlaySources
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.guava.await
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout

data class PlaybackUiState(
    val currentTrack: TrackItem? = null,
    val queue: List<TrackItem> = emptyList(),
    val currentIndex: Int = -1,
    val isPlaying: Boolean = false,
    val isBuffering: Boolean = false,
    val positionMs: Long = 0L,
    val durationMs: Long = 0L,
    val playMode: PlayMode = PlayMode.SEQUENTIAL,
    val playbackSpeed: Float = 1.0f,
    val preservePitch: Boolean = true,
    val lyrics: List<LyricLine> = emptyList(),
    val errorMessage: String? = null,
    val recoveryHint: String? = null,
    val canUndoQueueClear: Boolean = false,
    val queueTotalDurationMs: Long = 0L,
    val fadeOnPlayPause: Boolean = true,
    val playSource: String = ListeningPlaySources.OTHER,
)

internal data class QueueUndoSnapshot(
    val queue: List<TrackItem>,
    val currentIndex: Int,
    val positionMs: Long,
)

internal data class QueueInsertResult(
    val queue: List<TrackItem>,
    val currentIndex: Int,
    val removedIndices: List<Int>,
    val inserted: List<TrackItem>,
)

internal data class QueueReorderResult(
    val queue: List<TrackItem>,
    val currentIndex: Int,
)

internal data class QueueRemovalResult(
    val queue: List<TrackItem>,
    val currentIndex: Int,
    val removedCount: Int,
    val removedIndices: List<Int>,
)

/** The Media3 timeline owns navigation, including shuffle and notification actions. */
class PlaybackController(
    private val context: Context,
    private val repository: CloudyRepository,
    private val listeningLedgerProvider: () -> ListeningLedgerStore? = {
        (context.applicationContext as? CloudyApp)?.listeningLedger
    },
    private val proAudioProvider: () -> ProAudioManager? = {
        (context.applicationContext as? CloudyApp)?.proAudio
    },
    private val downloadedFile: suspend (String) -> String? = { key ->
        (context.applicationContext as? CloudyApp)?.downloadManager?.downloadedFile(key)
    },
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val writes = Dispatchers.IO.limitedParallelism(1)
    private val streams = QueueStreams(
        CoroutineScope(scope.coroutineContext + Dispatchers.IO),
        downloaded = { downloadedFile(it.identityKey) },
        resolve = repository::resolveDeclarativeTrack,
    )
    private val storageErrors = CoroutineExceptionHandler { _, error ->
        if (error !is SQLiteException) throw error
        _state.update { it.copy(errorMessage = "本地记录读写失败，请检查设备存储空间", recoveryHint = "请清理设备存储空间后重试") }
    }
    private var controller: MediaController? = null
    private var connection: CompletableDeferred<MediaController>? = null
    private var connectJob: Job? = null
    private var selectionJob: Job? = null
    private var streamJob: Job? = null
    private var lyricJob: Job? = null
    private var tickerJob: Job? = null
    private var fadeJob: Job? = null
    private var lastSavedAt = 0L
    private var retried = false
    private var recorded = false
    private var consecutiveFailureCount = 0
    private var lastHandledFailureTrackKey: String? = null
    private var lastClearedSnapshot: QueueUndoSnapshot? = null
    private var pendingShuffle: Pair<List<String>, IntArray>? = null
    private var longAudioResumedKey: String? = null
    private var networkWait: ConnectivityManager.NetworkCallback? = null
    private var networkWaitExpiry: Job? = null
    private var networkWaitSince: Long? = null // Kept across retries until playback runs or the user acts.
    private var preparedOnly = false // Loaded after the network came back, but only the user may start it.
    private var savedQueue: List<TrackItem>? = null // Only touched on [writes].

    /** Set by the activity and the floating lyrics: how fine the position updates need to be. */
    var screenVisible = false
    var overlayVisible = false

    private val listenTracker = EffectiveListenTracker(
        clockMs = { android.os.SystemClock.elapsedRealtime() },
        wallClockMs = { System.currentTimeMillis() },
        losslessCheck = { it.isLossless },
        onEventFinalized = { event ->
            scope.launch(writes) {
                runCatching { listeningLedgerProvider()?.recordEvent(event) }
            }
        },
    )

    val audioEffects: AudioEffectManager = AudioEffectManager(
        getState = { key, default -> repository.db.getState(key, default) },
        putState = { key, value ->
            scope.launch(writes + storageErrors) {
                repository.db.putState(key, value)
            }
        },
        scope = scope,
    )
    val audioEffectState: StateFlow<AudioEffectState> = audioEffects.state

    val sleepTimer: SleepTimerManager = SleepTimerManager(
        scope = scope,
        onPausePlayback = {
            fadeJob?.cancel()
            stopWaitingForNetwork()
            controller?.pause()
        },
        onSetVolume = { vol ->
            controller?.volume = vol.coerceIn(0f, 1f)
        },
        onGetVolume = { controller?.volume ?: 1.0f },
    )
    val sleepTimerState: StateFlow<SleepTimerState> = sleepTimer.state

    private val _state = MutableStateFlow(PlaybackUiState())
    val state: StateFlow<PlaybackUiState> = _state.asStateFlow()
    internal val streamInfo = MutableStateFlow<Pair<String, com.markio520.cloudymusic.data.audio.VerifiedAudioInfo>?>(null)
    private val _recentUpdates = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val recentUpdates = _recentUpdates.asSharedFlow()
    private val _favoriteUpdates = MutableSharedFlow<Pair<String, Boolean>>(extraBufferCapacity = 4)
    val favoriteUpdates: SharedFlow<Pair<String, Boolean>> = _favoriteUpdates.asSharedFlow()

    internal var onFavoriteStateRefreshNeeded: (() -> Unit)? = null

    private val playerListener = object : Player.Listener {
        override fun onEvents(player: Player, events: Player.Events) {
            val ctrl = controller ?: return
            if (events.containsAny(
                    Player.EVENT_TIMELINE_CHANGED,
                    Player.EVENT_POSITION_DISCONTINUITY,
                    Player.EVENT_MEDIA_ITEM_TRANSITION,
                    Player.EVENT_IS_PLAYING_CHANGED,
                )
            ) {
                reconcileCurrent(ctrl)
            }
        }

        override fun onIsPlayingChanged(isPlaying: Boolean) {
            val isBuffering = controller?.playbackState == Player.STATE_BUFFERING || streamJob?.isActive == true
            listenTracker.onPlaybackStateChanged(isPlaying = isPlaying, isBuffering = isBuffering)
            if (isPlaying) {
                if (!listenTracker.hasActiveTrack) {
                    controller?.let(::current)?.let {
                        listenTracker.onTrackStarted(it, _state.value.playSource, true, isBuffering)
                    }
                }
                stopWaitingForNetwork()
                consecutiveFailureCount = 0
                lastHandledFailureTrackKey = null
                _state.update { it.copy(isPlaying = true, errorMessage = null, recoveryHint = null) }
                recordIfPlaying()
                startTicker()
            } else {
                _state.update { it.copy(isPlaying = false) }
                tickerJob?.cancel()
                saveLongAudioProgressForCurrent()
                persistSnapshot()
            }
        }

        override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
            val ctrl = controller ?: return
            if (playWhenReady) {
                preparedOnly = false
                if (networkWait != null) stopWaitingForNetwork() // Started by a headset or the notification.
            }
            val track = current(ctrl) ?: return
            if (reason == Player.PLAY_WHEN_READY_CHANGE_REASON_END_OF_MEDIA_ITEM) {
                // The service stopped the player on the last allowed song, before the next one started.
                listenTracker.onTrackCompleted()
                saveLongAudioProgressForCurrent()
                sleepTimer.onTrackCompleted()
            }
            if (playWhenReady && ctrl.playbackState == Player.STATE_BUFFERING &&
                track.usesRemoteStream() && streamJob?.isActive != true
            ) {
                resolveCurrent(ctrl, track)
            }
        }

        override fun onPlaybackStateChanged(playbackState: Int) {
            val ctrl = controller
            val duration = ctrl?.duration?.takeIf { it > 0 }
            val isBuffering = playbackState == Player.STATE_BUFFERING || streamJob?.isActive == true
            listenTracker.onPlaybackStateChanged(
                isPlaying = ctrl?.isPlaying == true,
                isBuffering = isBuffering,
            )
            _state.update {
                it.copy(
                    isBuffering = isBuffering,
                    durationMs = duration ?: it.durationMs,
                )
            }
            if (playbackState == Player.STATE_READY && ctrl != null) {
                current(ctrl)?.let { track -> maybeRestoreLongAudioResume(ctrl, track) }
            }
            if (playbackState == Player.STATE_ENDED) {
                listenTracker.onTrackCompleted()
                saveLongAudioProgressForCurrent()
                sleepTimer.onTrackCompleted()
            }
        }

        override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
            val ctrl = controller ?: return
            if (mediaItem == null || mediaItem.mediaId != ctrl.currentMediaItem?.mediaId) return
            if (reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO ||
                reason == Player.MEDIA_ITEM_TRANSITION_REASON_REPEAT
            ) {
                listenTracker.onTrackCompleted()
                if (sleepTimer.onTrackCompleted()) {
                    ctrl.pause()
                }
            }
            transition(ctrl)
        }

        override fun onPlayerError(error: PlaybackException) {
            val ctrl = controller ?: return
            val track = current(ctrl) ?: return
            // Refresh a signed/temporary URL once. Preparing again reopens the same
            // Media3 item through the resolver and retains the current position.
            // A downloaded file that does not play falls back to the online song, which keeps its own retry.
            if (track.usesRemoteStream() && streams.skipLocalFile(track.identityKey)) {
                resolveCurrent(ctrl, track, retry = true)
            } else if (track.usesRemoteStream() && !retried && error.errorCode in retryableErrors) {
                retried = true
                streams.invalidate(track.identityKey)
                resolveCurrent(ctrl, track, retry = true)
            } else {
                streamJob?.cancel()
                val (msg, hint) = classifyPlaybackError(track, error.errorCode, error.message)
                handleUnrecoverableTrackFailure(ctrl, track, msg, hint, error.errorCode in networkErrors)
            }
        }
    }

    private val sessionListener = object : MediaController.Listener {
        override fun onDisconnected(controller: MediaController) {
            if (this@PlaybackController.controller === controller) {
                release()
                fail("播放服务已断开，请重新播放", "点击播放按钮将重新连接播放服务")
            }
        }
    }

    /** False until first-run consent: no MediaController, so the playback service is never started. */
    var connectAllowed: () -> Boolean = { true }

    fun connect() {
        if (connection != null || !connectAllowed()) return
        val ready = CompletableDeferred<MediaController>()
        connection = ready
        connectJob = scope.launch {
            var client: MediaController? = null
            try {
                val token = SessionToken(context, ComponentName(context, CloudyPlaybackService::class.java))
                val ctrl = withTimeout(15_000L) {
                    MediaController.Builder(context, token).setListener(sessionListener).buildAsync().await()
                }
                client = ctrl
                restore(ctrl)
                check(ctrl.isConnected)
                controller = ctrl
                ctrl.addListener(playerListener)
                if (ctrl.mediaItemCount > 0) {
                    transition(ctrl, reconnecting = true)
                    if (ctrl.isPlaying) startTicker()
                }
                ready.complete(ctrl)
            } catch (e: Exception) {
                client?.release()
                if (connection === ready) {
                    connection = null
                    controller = null
                    fail("播放服务连接失败，请重试", "请稍后重试或重新打开应用")
                }
                ready.completeExceptionally(e)
                if (e is CancellationException && e !is TimeoutCancellationException) throw e
            }
        }
    }

    private suspend fun restore(ctrl: MediaController) {
        val (prefs, recordingEnabled) = withContext(Dispatchers.IO) {
            proAudioProvider() // Load persisted profiles before the first transition, off main.
            loadPersistedPrefs() to (listeningLedgerProvider()?.isRecordingEnabled ?: true)
        }
        setListeningRecording(recordingEnabled)
        if (ctrl.mediaItemCount == 0) {
            val snap = repository.loadPlaybackSnapshot()
            val shuffle = if (snap?.playMode == PlayMode.SHUFFLE) withContext(Dispatchers.IO) {
                val ids = snap.queue.filter { it.playable }.map { it.identityKey }
                SavedShuffle.decode(ids, repository.db.getState(SavedShuffle.KEY))?.let { ids to it }
            } else null
            if (ctrl.mediaItemCount == 0) {
                if (snap != null && snap.index in snap.queue.indices) {
                    val playable = snap.queue.filter { it.playable }
                    val restored = proAudioProvider()?.applyTagOverrides(playable) ?: playable
                    if (restored.isNotEmpty()) {
                        val index = snap.queue.take(snap.index).count { it.playable }.coerceAtMost(restored.lastIndex)
                        val position = if (snap.queue[snap.index].playable) snap.positionMs.coerceAtLeast(0L) else 0L
                        _state.value = PlaybackUiState(
                            queue = restored,
                            currentIndex = index,
                            currentTrack = restored[index],
                            positionMs = position,
                            durationMs = restored[index].durationMs,
                            playMode = snap.playMode,
                            playbackSpeed = prefs.speed,
                            preservePitch = prefs.preservePitch,
                            queueTotalDurationMs = restored.totalDurationMs(),
                            fadeOnPlayPause = prefs.fadeOnPlayPause,
                        )
                        // Strictly stay paused on restore (never auto-play on launch).
                        ctrl.playWhenReady = false
                        pendingShuffle = shuffle
                        ctrl.setMediaItems(restored.map(::buildMediaItem), index, position)
                        applyPlayMode(ctrl, snap.playMode)
                        applyPlaybackParameters(ctrl, prefs.speed, prefs.preservePitch)
                        return
                    }
                }
                _state.update {
                    it.copy(
                        playMode = prefs.playMode,
                        playbackSpeed = prefs.speed,
                        preservePitch = prefs.preservePitch,
                        fadeOnPlayPause = prefs.fadeOnPlayPause,
                    )
                }
                applyPlayMode(ctrl, prefs.playMode)
                applyPlaybackParameters(ctrl, prefs.speed, prefs.preservePitch)
                return
            }
        }

        // A surviving service owns the actual position, index and shuffle order.
        // Session IPC may omit localConfiguration. Recover missing details by mediaId.
        val items = List(ctrl.mediaItemCount, ctrl::getMediaItemAt)
        val known = _state.value.queue.associateBy { it.identityKey }
        val queue = withContext(Dispatchers.IO) {
            items.map { item ->
                known[item.mediaId] ?: repository.db.getTrack(item.mediaId) ?: TrackItem(
                    identityKey = item.mediaId,
                    title = item.mediaMetadata.title?.toString().orEmpty(),
                    artist = item.mediaMetadata.artist?.toString().orEmpty(),
                    album = item.mediaMetadata.albumTitle?.toString().orEmpty(),
                    coverUri = item.mediaMetadata.artworkUri?.toString().orEmpty(),
                    uri = item.localConfiguration?.uri?.takeUnless { it.scheme == STREAM_SCHEME }?.toString().orEmpty(),
                )
            }
        }
        val mode = playModeFromPlayer(ctrl.shuffleModeEnabled, ctrl.repeatMode)
        val activeSpeed = clampPlaybackSpeed(ctrl.playbackParameters.speed)
        _state.value = PlaybackUiState(
            queue = proAudioProvider()?.applyTagOverrides(queue) ?: queue,
            playMode = mode,
            playbackSpeed = activeSpeed,
            preservePitch = prefs.preservePitch,
            queueTotalDurationMs = queue.totalDurationMs(),
            fadeOnPlayPause = prefs.fadeOnPlayPause,
        )
    }

    private data class PersistedPrefs(
        val playMode: PlayMode,
        val speed: Float,
        val preservePitch: Boolean,
        val fadeOnPlayPause: Boolean,
    )

    private fun loadPersistedPrefs(): PersistedPrefs {
        val mode = PlayMode.fromStorage(repository.db.getState("last_play_mode", PlayMode.SEQUENTIAL.name))
        val speed = clampPlaybackSpeed(repository.db.getState(KEY_PLAYBACK_SPEED, "1.0").toFloatOrNull() ?: 1.0f)
        val preservePitch = repository.db.getState(KEY_PRESERVE_PITCH, "true") != "false"
        val fade = repository.db.getState(KEY_FADE_ON_PLAY_PAUSE, "true") != "false"
        return PersistedPrefs(mode, speed, preservePitch, fade)
    }

    internal fun isFading(): Boolean = fadeJob?.isActive == true

    internal suspend fun awaitConnected(): MediaController? = withContext(Dispatchers.Main.immediate) {
        val existing = controller
        if (existing != null && existing.isConnected) return@withContext existing
        connect()
        val ready = connection ?: return@withContext null
        runCatching { ready.await() }.getOrNull()
    }

    /** The saved queue is part of connecting, so [state] is final once this returns. */
    internal suspend fun awaitRestored() {
        awaitConnected()
    }

    private fun withConnectedController(action: (MediaController) -> Unit) {
        val ctrl = controller
        if (ctrl != null && ctrl.isConnected) {
            action(ctrl)
            return
        }
        connect()
        val ready = connection ?: return
        scope.launch {
            runCatching { ready.await() }.onSuccess { connected ->
                if (connected.isConnected) action(connected)
            }
        }
    }

    // All commands await the same connection. Only the last selection made during
    // startup can take effect, without a fixed delay or a second service binding.
    private fun select(command: (MediaController) -> Unit) {
        selectionJob?.cancel()
        if (controller == null) _state.update { it.copy(isBuffering = true, errorMessage = null, recoveryHint = null) }
        connect()
        val ready = connection ?: return
        selectionJob = scope.launch {
            try {
                command(ready.await())
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                fail("播放未能开始，请重试", "请检查音频文件或网络连接")
            }
        }
    }

    fun playQueue(tracks: List<TrackItem>, startIndex: Int = 0) {
        if (tracks.isEmpty()) return
        val index = startIndex.coerceIn(tracks.indices)
        consecutiveFailureCount = 0
        lastHandledFailureTrackKey = null
        select { ctrl ->
            val st = _state.value
            if (ctrl.mediaItemCount == tracks.size && st.queue.sameQueue(tracks)) {
                playIndex(ctrl, index)
            } else {
                val queue = tracks.toList()
                lastClearedSnapshot = null
                persistOnlineTracks(queue)
                _state.update {
                    it.copy(
                        queue = queue,
                        queueTotalDurationMs = queue.totalDurationMs(),
                        canUndoQueueClear = false,
                        errorMessage = null,
                        recoveryHint = null,
                    )
                }
                ctrl.setMediaItems(queue.map(::buildMediaItem), index, 0L)
                applyPlayMode(ctrl, st.playMode)
                applyPlaybackParameters(ctrl, st.playbackSpeed, st.preservePitch)
                start(ctrl)
            }
        }
    }

    fun selectQueueIndex(index: Int) = select { ctrl ->
        if (index in _state.value.queue.indices) {
            consecutiveFailureCount = 0
            lastHandledFailureTrackKey = null
            playIndex(ctrl, index)
        }
    }

    private fun playIndex(ctrl: MediaController, index: Int) {
        ctrl.seekTo(index, 0L)
        reconcileCurrent(ctrl)
        start(ctrl)
    }

    private fun start(ctrl: MediaController, withFade: Boolean = false) {
        if (ctrl.mediaItemCount == 0) {
            _state.update { it.copy(isBuffering = false) }
            return
        }
        fadeJob?.cancel()
        stopWaitingForNetwork()
        _state.update { it.copy(errorMessage = null, recoveryHint = null) }
        if (ctrl.playbackState == Player.STATE_IDLE) {
            if (ctrl.playerError != null || retried) {
                retried = false
                current(ctrl)?.let { streams.invalidate(it.identityKey) }
            }
            ctrl.prepare()
        } else if (ctrl.playbackState == Player.STATE_ENDED) {
            if (_state.value.playMode == PlayMode.SEQUENTIAL && ctrl.currentMediaItemIndex >= ctrl.mediaItemCount - 1) {
                ctrl.seekTo(0, 0L)
                reconcileCurrent(ctrl)
            } else {
                ctrl.seekTo(0L)
            }
        }
        if (withFade && _state.value.fadeOnPlayPause && !sleepTimer.isFadingOut()) {
            ctrl.volume = 0.05f
            ctrl.play()
            fadeJob = scope.launch {
                val steps = 10
                val stepMs = FADE_IN_DURATION_MS / steps
                for (i in 1..steps) {
                    if (!isActive || !ctrl.playWhenReady || sleepTimer.isFadingOut()) break
                    ctrl.volume = (0.05f + 0.95f * (i.toFloat() / steps)).coerceIn(0f, 1f)
                    delay(stepMs)
                }
                if (!sleepTimer.isFadingOut()) ctrl.volume = 1.0f
            }
        } else {
            if (!sleepTimer.isFadingOut()) ctrl.volume = 1.0f
            ctrl.play()
        }
    }

    private fun pauseWithOptionalFade(ctrl: MediaController) {
        fadeJob?.cancel()
        stopWaitingForNetwork()
        if (_state.value.fadeOnPlayPause && ctrl.isPlaying && !sleepTimer.isFadingOut()) {
            val startVol = ctrl.volume.coerceIn(0.05f, 1.0f)
            fadeJob = scope.launch {
                val steps = 8
                val stepMs = FADE_OUT_DURATION_MS / steps
                for (i in 1..steps) {
                    if (!isActive) break
                    ctrl.volume = (startVol * (1f - i.toFloat() / steps)).coerceIn(0f, 1f)
                    delay(stepMs)
                }
                ctrl.pause()
            }
        } else {
            ctrl.pause()
        }
    }

    private fun buildMediaItem(track: TrackItem): MediaItem {
        val metadata = MediaMetadata.Builder()
            .setTitle(track.title)
            .setArtist(track.artist)
            .setAlbumTitle(track.album)
            .apply { if (track.coverUri.isNotBlank()) setArtworkUri(Uri.parse(track.coverUri)) }
            .build()
        val uri = when {
            track.hasUsableLocalUri() -> Uri.parse(track.uri.trim())
            track.rawSourceJson.isNotBlank() || track.uri.isBlank() ->
                Uri.fromParts(STREAM_SCHEME, track.identityKey, null)
            else -> Uri.parse(track.uri.trim())
        }
        return MediaItem.Builder().setMediaId(track.identityKey).setUri(uri).setMediaMetadata(metadata).build()
    }

    private fun TrackItem.hasUsableLocalUri(): Boolean {
        val raw = uri.trim()
        if (raw.isBlank()) return false
        val parsed = Uri.parse(raw)
        return when (parsed.scheme?.lowercase()) {
            "content" -> true
            "file" -> parsed.path?.let { File(it).exists() } == true
            else -> false
        }
    }

    private fun TrackItem.usesRemoteStream(): Boolean =
        !hasUsableLocalUri() && rawSourceJson.isNotBlank()

    // Invoked by the service's loader, independently of the activity lifecycle.
    internal suspend fun streamUrl(key: String): String? {
        val state = _state.value
        val track = state.currentTrack?.takeIf { it.identityKey == key }
            ?: state.queue.firstOrNull { it.identityKey == key }
            ?: withContext(Dispatchers.IO) { repository.db.getTrack(key) }
            ?: return null
        return streams.get(track)?.url
    }

    // A quality or source setting change applies to future loads, leaving ongoing reads intact.
    fun invalidateResolvedStreams() = streams.clear()

    internal fun prepareExternalQueue(tracks: List<TrackItem>) {
        _state.update { it.copy(queue = tracks, queueTotalDurationMs = tracks.totalDurationMs()) }
    }

    private fun current(ctrl: MediaController): TrackItem? =
        _state.value.queue.getOrNull(ctrl.currentMediaItemIndex)?.takeIf {
            it.identityKey == ctrl.currentMediaItem?.mediaId
        }

    // A move followed by a seek can finish on the same numeric index.
    // Media3 may coalesce the callbacks. Compare mediaId as well as position.
    private fun reconcileCurrent(ctrl: MediaController) {
        val actual = current(ctrl) ?: return
        val shown = _state.value
        if (shown.currentTrack?.identityKey != actual.identityKey) {
            transition(ctrl)
        } else if (shown.currentIndex != ctrl.currentMediaItemIndex) {
            _state.update { it.copy(currentIndex = ctrl.currentMediaItemIndex) }
        }
    }

    private fun transition(ctrl: MediaController, reconnecting: Boolean = false) {
        val track = current(ctrl) ?: return
        val previousState = _state.value
        val previousTrack = previousState.currentTrack
        if (!reconnecting && previousTrack != null && previousTrack.identityKey != track.identityKey) {
            saveLongAudioProgress(previousTrack, previousState.positionMs, previousState.durationMs)
        }
        streamJob?.cancel()
        lyricJob?.cancel()
        retried = false
        lastHandledFailureTrackKey = null
        if (!reconnecting && previousTrack?.identityKey != track.identityKey) stopWaitingForNetwork()
        recorded = reconnecting && ctrl.isPlaying
        if (!reconnecting) {
            longAudioResumedKey = null
        }
        val isBuffering = ctrl.playbackState == Player.STATE_BUFFERING
        listenTracker.onTrackStarted(
            track = track,
            playSource = previousState.playSource,
            isPlaying = ctrl.isPlaying,
            isBuffering = isBuffering,
        )
        _state.update {
            it.copy(
                currentTrack = track,
                currentIndex = ctrl.currentMediaItemIndex,
                isPlaying = ctrl.isPlaying,
                isBuffering = isBuffering,
                positionMs = ctrl.currentPosition.coerceAtLeast(0L),
                durationMs = ctrl.duration.takeIf { d -> d > 0 } ?: track.durationMs,
                lyrics = emptyList(),
                errorMessage = null,
                recoveryHint = null,
            )
        }
        if (track.usesRemoteStream() && (ctrl.playWhenReady || ctrl.playbackState != Player.STATE_IDLE)) {
            resolveCurrent(ctrl, track)
        }
        loadLyricsFor(track)
        if (!reconnecting) {
            maybeRestoreLongAudioResume(ctrl, track)
        }
        recordIfPlaying()
        persistSnapshot()
        onFavoriteStateRefreshNeeded?.invoke()
    }

    private fun resolveCurrent(ctrl: MediaController, track: TrackItem, retry: Boolean = false) {
        streamJob?.cancel()
        _state.update { it.copy(isBuffering = true) }
        streamJob = scope.launch {
            val stream = streams.get(track)
            if (!isActive || current(ctrl)?.identityKey != track.identityKey) return@launch
            if (stream == null) {
                // On the initial load while ExoPlayer is actively loading via ResolvingDataSource,
                // let ResolvingDataSource -> onPlayerError own the single retry and failure path
                // so a single track failure is never double-counted.
                if (retry || ctrl.playbackState == Player.STATE_IDLE || !ctrl.playWhenReady) {
                    retried = true
                    handleUnrecoverableTrackFailure(
                        ctrl = ctrl,
                        track = track,
                        message = "未能获取《${track.title}》的播放地址",
                        recoveryHint = "请检查音源配置或网络连接后重试",
                        networkError = true,
                    )
                } else {
                    _state.update { it.copy(isBuffering = ctrl.playbackState == Player.STATE_BUFFERING) }
                }
                return@launch
            }
            if (retry) ctrl.prepare()
            _state.update {
                it.copy(
                    durationMs = ctrl.duration.takeIf { d -> d > 0 } ?: stream.durationMs.takeIf { d -> d > 0 } ?: it.durationMs,
                    isBuffering = ctrl.playbackState == Player.STATE_BUFFERING,
                )
            }
        }
    }

    private fun handleUnrecoverableTrackFailure(
        ctrl: MediaController,
        track: TrackItem,
        message: String,
        recoveryHint: String,
        networkError: Boolean,
    ) {
        if (lastHandledFailureTrackKey == track.identityKey) return
        lastHandledFailureTrackKey = track.identityKey
        if (track.usesRemoteStream() && isOffline(networkError)) {
            // Every online song would fail the same way. Stay on this one, keep the position and
            // continue when the network is back.
            ctrl.pause()
            ctrl.stop()
            fail("网络已断开，停在《${track.title}》", "网络恢复后自动继续，在后台时需点一下播放")
            waitForNetwork()
            return
        }
        if (preparedOnly) {
            // Nothing was playing: do not move on to another song by itself.
            preparedOnly = false
            ctrl.stop()
            fail(message, recoveryHint)
            return
        }
        consecutiveFailureCount++
        val queueSize = _state.value.queue.size
        if (shouldAutoSkipAfterFailure(consecutiveFailureCount, queueSize, ctrl.hasNextMediaItem(), ctrl.repeatMode)) {
            _state.update {
                it.copy(
                    isBuffering = false,
                    errorMessage = "$message，已自动跳过",
                    recoveryHint = recoveryHint,
                )
            }
            ctrl.seekToNextMediaItem()
            start(ctrl)
        } else {
            listenTracker.finalizeCurrent(completed = false, explicitSkip = false)
            ctrl.pause()
            ctrl.stop()
            if (consecutiveFailureCount >= queueSize && queueSize > 1) {
                fail("队列中所有歌曲均无法播放，已自动停止", "请检查网络连接、音源配置或重新扫描本地文件")
            } else {
                fail(message, recoveryHint)
            }
        }
    }

    /** A network that is up but does not reach the internet only counts when loading failed on it. */
    private fun isOffline(networkError: Boolean): Boolean {
        val cm = context.getSystemService(ConnectivityManager::class.java) ?: return false
        val caps = cm.getNetworkCapabilities(cm.activeNetwork)
        return countsAsOffline(
            connected = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true,
            validated = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) == true,
            networkError = networkError,
        )
    }

    private fun waitForNetwork() {
        unregisterNetworkWait()
        val now = SystemClock.elapsedRealtime()
        val since = networkWaitSince ?: now.also { networkWaitSince = it }
        val cm = context.getSystemService(ConnectivityManager::class.java) ?: return
        val failedOn = cm.activeNetwork
        val callback = object : ConnectivityManager.NetworkCallback() {
            private val self = this

            override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) {
                val usable = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
                    (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) || network != failedOn)
                if (usable) scope.launch { if (networkWait === self) onNetworkBack(since) }
            }
        }
        networkWait = callback
        runCatching { cm.registerDefaultNetworkCallback(callback) }.onFailure { networkWait = null }
        networkWaitExpiry = scope.launch {
            delay((since + NETWORK_WAIT_LIMIT_MS - now).coerceAtLeast(0L))
            if (networkWait === callback) cancelNetworkWait()
        }
    }

    private fun unregisterNetworkWait() {
        networkWaitExpiry?.cancel()
        networkWaitExpiry = null
        val callback = networkWait ?: return
        networkWait = null
        runCatching { context.getSystemService(ConnectivityManager::class.java)?.unregisterNetworkCallback(callback) }
    }

    private fun stopWaitingForNetwork() {
        unregisterNetworkWait()
        networkWaitSince = null
        preparedOnly = false
    }

    internal val isWaitingForNetwork: Boolean get() = networkWait != null

    /** Ends the wait and says so. The song stays where it is until the user starts it. */
    internal fun cancelNetworkWait() {
        if (networkWait == null) return
        stopWaitingForNetwork()
        _state.update { if (it.errorMessage == null) it else it.copy(recoveryHint = "已停止等待网络，点播放继续") }
    }

    private fun onNetworkBack(since: Long) {
        val process = ActivityManager.RunningAppProcessInfo().also(ActivityManager::getMyMemoryState)
        when (networkBackAction(SystemClock.elapsedRealtime() - since, Build.VERSION.SDK_INT, process.importance, wasPlaying = !preparedOnly)) {
            NetworkBack.EXPIRED -> cancelNetworkWait()
            NetworkBack.RESUME -> {
                unregisterNetworkWait()
                retry()
            }
            NetworkBack.ASK -> select { ctrl ->
                // Loading brings the paused media notification back, and a tap there may start playback.
                stopWaitingForNetwork()
                val track = current(ctrl) ?: return@select
                consecutiveFailureCount = 0
                lastHandledFailureTrackKey = null
                retried = false
                streams.invalidate(track.identityKey)
                preparedOnly = true
                fail("网络已恢复", "点播放继续《${track.title}》")
                ctrl.prepare()
            }
        }
    }

    fun retryCurrent() {
        stopWaitingForNetwork()
        retry()
    }

    private fun retry() = select { ctrl ->
        val track = current(ctrl) ?: return@select
        consecutiveFailureCount = 0
        lastHandledFailureTrackKey = null
        retried = false
        streams.invalidate(track.identityKey)
        _state.update { it.copy(errorMessage = null, recoveryHint = null, isBuffering = true) }
        if (track.usesRemoteStream()) {
            resolveCurrent(ctrl, track, retry = true)
            ctrl.play()
        } else {
            ctrl.prepare()
            ctrl.play()
        }
    }

    private fun recordIfPlaying() {
        val ctrl = controller ?: return
        val track = current(ctrl) ?: return
        if (!ctrl.isPlaying || recorded) return
        recorded = true
        scope.launch(writes + storageErrors) {
            repository.recordRecentPlay(track.identityKey)
            _recentUpdates.emit(Unit)
        }
    }

    fun togglePlayPause() = select { ctrl ->
        when (playTap(ctrl)) {
            PlayTap.PAUSE -> pauseWithOptionalFade(ctrl)
            PlayTap.WAIT -> Unit
            PlayTap.START -> {
                consecutiveFailureCount = 0
                lastHandledFailureTrackKey = null
                start(ctrl, withFade = true)
            }
        }
    }

    /** Starts playback when it is not running. Never pauses. */
    fun resumePlayback() = select { ctrl ->
        if (playTap(ctrl) == PlayTap.START) {
            consecutiveFailureCount = 0
            lastHandledFailureTrackKey = null
            start(ctrl, withFade = true)
        }
    }

    private fun playTap(ctrl: MediaController): PlayTap = playTapAction(
        playWhenReady = ctrl.playWhenReady,
        failed = ctrl.playerError != null,
        playbackState = ctrl.playbackState,
        suppressed = ctrl.playbackSuppressionReason != Player.PLAYBACK_SUPPRESSION_REASON_NONE,
        inCall = context.getSystemService(AudioManager::class.java)?.mode.let { it != null && it != AudioManager.MODE_NORMAL },
    )

    fun seekTo(positionMs: Long) {
        val duration = controller?.duration?.takeIf { it > 0L }
            ?: _state.value.durationMs.takeIf { it > 0L }
        val clamped = if (duration != null) {
            positionMs.coerceIn(0L, duration)
        } else {
            positionMs.coerceAtLeast(0L)
        }
        listenTracker.onSeek(clamped)
        _state.update { it.copy(positionMs = clamped) }
        withConnectedController { ctrl ->
            val targetDuration = ctrl.duration.takeIf { it > 0L } ?: duration
            val targetPos = if (targetDuration != null) clamped.coerceIn(0L, targetDuration) else clamped
            ctrl.seekTo(targetPos)
        }
        persistSnapshot()
    }

    fun skipToNext() = select { ctrl ->
        consecutiveFailureCount = 0
        lastHandledFailureTrackKey = null
        if (ctrl.hasNextMediaItem()) {
            ctrl.seekToNextMediaItem()
            start(ctrl)
        } else if (ctrl.mediaItemCount > 0) {
            if (_state.value.playMode == PlayMode.SEQUENTIAL) {
                // In sequential mode, do not wrap around past the last track.
                ctrl.pause()
                _state.update { it.copy(errorMessage = null, recoveryHint = null) }
            } else {
                ctrl.seekTo(0, 0L)
                start(ctrl)
            }
        }
    }

    fun skipToPrevious() = select { ctrl ->
        consecutiveFailureCount = 0
        lastHandledFailureTrackKey = null
        if (ctrl.mediaItemCount == 0) return@select
        if (ctrl.currentPosition.coerceAtLeast(0L) > PREVIOUS_RESTART_THRESHOLD_MS) {
            ctrl.seekTo(0L)
            _state.update { it.copy(positionMs = 0L) }
            start(ctrl)
            return@select
        }
        if (ctrl.hasPreviousMediaItem()) {
            ctrl.seekToPreviousMediaItem()
        } else if (_state.value.playMode == PlayMode.REPEAT_ALL) {
            ctrl.seekTo(ctrl.mediaItemCount - 1, 0L)
        } else {
            ctrl.seekTo(0, 0L)
        }
        start(ctrl)
    }

    // --- P01: Play Mode ---

    fun setPlayMode(mode: PlayMode) {
        _state.update { it.copy(playMode = mode) }
        withConnectedController { applyPlayMode(it, mode) }
        persistSnapshot()
    }

    fun cyclePlayMode() {
        setPlayMode(_state.value.playMode.next())
    }

    private fun applyPlayMode(ctrl: MediaController, mode: PlayMode) {
        val (shuffle, repeat) = playerFlagsForPlayMode(mode)
        ctrl.shuffleModeEnabled = shuffle
        ctrl.repeatMode = repeat
    }

    // --- P02: Sleep Timer ---

    fun startSleepTimerMinutes(minutes: Int, fadeOut: Boolean = sleepTimer.state.value.fadeOutEnabled) {
        sleepTimer.startDuration(minutes, fadeOut)
    }

    fun startSleepTimerAfterCurrentTrack(fadeOut: Boolean = sleepTimer.state.value.fadeOutEnabled) {
        sleepTimer.startAfterCurrentTrack(fadeOut)
    }

    fun startSleepTimerAfterTracks(count: Int, fadeOut: Boolean = sleepTimer.state.value.fadeOutEnabled) {
        sleepTimer.startAfterTracks(count, fadeOut)
    }

    fun setSleepTimerFadeOut(enabled: Boolean) {
        sleepTimer.setFadeOutEnabled(enabled)
    }

    fun cancelSleepTimer() {
        sleepTimer.cancel()
    }

    // --- P03: Playback Speed ---

    fun setPlaybackSpeed(speed: Float, preservePitch: Boolean = _state.value.preservePitch) {
        val clamped = clampPlaybackSpeed(speed)
        _state.update { it.copy(playbackSpeed = clamped, preservePitch = preservePitch) }
        withConnectedController { applyPlaybackParameters(it, clamped, preservePitch) }
        scope.launch(writes + storageErrors) {
            repository.db.putState(KEY_PLAYBACK_SPEED, clamped.toString())
            repository.db.putState(KEY_PRESERVE_PITCH, preservePitch.toString())
        }
    }

    fun resetPlaybackSpeed() {
        setPlaybackSpeed(1.0f, preservePitch = true)
    }

    private fun applyPlaybackParameters(ctrl: MediaController, speed: Float, preservePitch: Boolean) {
        val clamped = clampPlaybackSpeed(speed)
        val pitch = pitchForSpeed(clamped, preservePitch)
        ctrl.setPlaybackParameters(PlaybackParameters(clamped, pitch))
    }

    // --- E03 & S04 Preferences ---

    fun setFadeOnPlayPause(enabled: Boolean) {
        _state.update { it.copy(fadeOnPlayPause = enabled) }
        scope.launch(writes + storageErrors) {
            repository.db.putState(KEY_FADE_ON_PLAY_PAUSE, enabled.toString())
        }
    }

    // --- T01: Listening Ledger Play Source ---

    fun setListeningRecording(enabled: Boolean) {
        if (listenTracker.isRecordingEnabled == enabled) return
        listenTracker.setRecordingEnabled(enabled)
        val st = state.value
        if (enabled) st.currentTrack?.let {
            listenTracker.onTrackStarted(it, st.playSource, st.isPlaying, st.isBuffering)
        }
    }

    fun setPlaySource(source: String) {
        val normalized = ListeningPlaySources.normalize(source)
        _state.update { it.copy(playSource = normalized) }
    }

    // --- H03: Long Audio Resume ---

    private fun saveLongAudioProgressForCurrent() {
        val st = _state.value
        val track = st.currentTrack ?: return
        val pos = (controller?.currentPosition ?: st.positionMs).coerceAtLeast(0L)
        val dur = controller?.duration?.takeIf { it > 0L } ?: st.durationMs
        saveLongAudioProgress(track, pos, dur)
    }

    private fun saveLongAudioProgress(track: TrackItem, positionMs: Long, durationMs: Long) {
        val effectiveDuration = durationMs.takeIf { it > 0L } ?: track.durationMs
        if (effectiveDuration <= 0L) return
        scope.launch(writes) {
            val manager = proAudioProvider() ?: return@launch
            val config = manager.playbackConfig.value
            if (manager.longAudioProgressStore.shouldTrack(effectiveDuration, config)) {
                manager.longAudioProgressStore.saveProgress(
                    trackKey = track.identityKey,
                    positionMs = positionMs,
                    durationMs = effectiveDuration,
                    config = config,
                )
            }
        }
    }

    private fun maybeRestoreLongAudioResume(ctrl: MediaController, track: TrackItem) {
        if (longAudioResumedKey == track.identityKey) return
        val effectiveDuration = ctrl.duration.takeIf { it > 0L } ?: track.durationMs
        if (effectiveDuration <= 0L) return
        longAudioResumedKey = track.identityKey
        if (ctrl.currentPosition >= LONG_AUDIO_INITIAL_POS_THRESHOLD_MS) return
        scope.launch {
            val resumePos = withContext(Dispatchers.IO) {
                val manager = proAudioProvider() ?: return@withContext null
                val config = manager.playbackConfig.value
                if (!manager.longAudioProgressStore.shouldTrack(effectiveDuration, config)) {
                    return@withContext null
                }
                manager.longAudioProgressStore.getResumePosition(track.identityKey, config)
            }
            if (resumePos != null &&
                resumePos > 0L &&
                current(ctrl)?.identityKey == track.identityKey &&
                ctrl.currentPosition < LONG_AUDIO_INITIAL_POS_THRESHOLD_MS
            ) {
                listenTracker.onSeek(resumePos)
                ctrl.seekTo(resumePos)
                _state.update { it.copy(positionMs = resumePos) }
            }
        }
    }

    // --- S03 Favorite sync with MediaSession / Widget ---

    fun notifyFavoriteChanged(identityKey: String, isFavorite: Boolean) {
        _favoriteUpdates.tryEmit(identityKey to isFavorite)
        onFavoriteStateRefreshNeeded?.invoke()
    }

    internal suspend fun isTrackFavorite(identityKey: String): Boolean =
        withContext(Dispatchers.IO) { identityKey in repository.db.getFavoriteKeys() }

    internal suspend fun toggleCurrentFavoriteFromService(fallbackMediaItem: MediaItem? = null): Pair<TrackItem, Boolean>? {
        val track = _state.value.currentTrack?.takeIf { fallbackMediaItem == null || it.identityKey == fallbackMediaItem.mediaId }
            ?: fallbackMediaItem?.let { item ->
            val mediaId = item.mediaId.takeIf { it.isNotBlank() } ?: return null
            withContext(Dispatchers.IO) {
                repository.db.getTrack(mediaId) ?: TrackItem(
                    identityKey = mediaId,
                    title = item.mediaMetadata.title?.toString().orEmpty(),
                    artist = item.mediaMetadata.artist?.toString().orEmpty(),
                    album = item.mediaMetadata.albumTitle?.toString().orEmpty(),
                    coverUri = item.mediaMetadata.artworkUri?.toString().orEmpty(),
                    uri = item.localConfiguration?.uri?.takeUnless { it.scheme == STREAM_SCHEME }?.toString().orEmpty(),
                )
            }
        } ?: return null
        val liked = repository.toggleFavorite(track)
        _favoriteUpdates.emit(track.identityKey to liked)
        return track to liked
    }

    // --- Q01～Q04: Queue Operations ---

    fun insert(track: TrackItem, now: Boolean, notice: (String) -> Unit) {
        if (!track.playable) return notice("待匹配，请先添加对应音频并重新导入歌单")
        consecutiveFailureCount = 0
        lastHandledFailureTrackKey = null
        select { ctrl ->
            val old = _state.value.queue
            val current = if (old.isEmpty()) -1 else ctrl.currentMediaItemIndex
            val from = old.matchForInsert(current, track)
            val queue = old.insertNext(current, track)
            val target = if (from >= 0 && (from == current || from == current + 1)) from
            else if (from in 0 until current) current else current + 1
            if (ctrl.shuffleModeEnabled && from >= 0 && from != current && !now) {
                if (ctrl.nextMediaItemIndex == from) return@select notice("已是下一首")
                // QueueShuffleOrder places a single insertion after the preceding item.
                // A move alone can keep the previous random successor.
                val item = ctrl.getMediaItemAt(from)
                ctrl.removeMediaItem(from)
                ctrl.addMediaItem(target, item)
                _state.update {
                    it.copy(
                        queue = queue,
                        currentIndex = ctrl.currentMediaItemIndex,
                        queueTotalDurationMs = queue.totalDurationMs(),
                    )
                }
                persistSnapshot()
                return@select notice("已安排下一首播放")
            }
            if (queue === old && !now) {
                notice(if (target == current) "当前正在播放此曲" else "已是下一首")
                return@select
            }
            if (queue !== old) {
                lastClearedSnapshot = null
                persistOnlineTracks(listOf(track))
                _state.update {
                    it.copy(
                        queue = queue,
                        currentIndex = (target - 1).coerceAtLeast(0),
                        queueTotalDurationMs = queue.totalDurationMs(),
                        canUndoQueueClear = false,
                    )
                }
                if (from < 0) ctrl.addMediaItem(target, buildMediaItem(track))
                else ctrl.moveMediaItem(from, target)
            }
            if (now || old.isEmpty()) playIndex(ctrl, target)
            else notice("已安排下一首播放")
            persistSnapshot()
        }
    }

    /** Schedules all [tracks] right after the current song, in the given order, as one queue change. */
    fun insertAllNext(tracks: List<TrackItem>, notice: (String) -> Unit) {
        val playable = tracks.filter { it.playable }
        if (playable.isEmpty()) return notice("所选歌曲均无法播放")
        select { ctrl ->
            val old = _state.value.queue
            val result = old.insertAllNext(if (old.isEmpty()) -1 else ctrl.currentMediaItemIndex, playable)
            if (result.inserted.isEmpty()) return@select notice("当前正在播放此曲")
            lastClearedSnapshot = null
            persistOnlineTracks(result.inserted)
            _state.update {
                it.copy(
                    queue = result.queue,
                    currentIndex = result.currentIndex.coerceAtLeast(0),
                    queueTotalDurationMs = result.queue.totalDurationMs(),
                    canUndoQueueClear = false,
                )
            }
            result.removedIndices.asReversed().forEach(ctrl::removeMediaItem)
            ctrl.addMediaItems(result.currentIndex + 1, result.inserted.map(::buildMediaItem))
            if (old.isEmpty()) playIndex(ctrl, 0)
            persistSnapshot()
            notice("已将 ${result.inserted.size} 首歌曲加入下一首播放")
        }
    }

    fun appendToQueue(tracks: List<TrackItem>, notice: (String) -> Unit) {
        val playable = tracks.filter { it.playable }
        if (playable.isEmpty()) {
            notice("暂无可播放的曲目")
            return
        }
        select { ctrl ->
            val old = _state.value.queue
            val appended = old.appendUnique(playable)
            val addedCount = appended.size - old.size
            if (addedCount <= 0) {
                notice("所选歌曲已在播放队列中")
                return@select
            }
            val newTracks = appended.subList(old.size, appended.size)
            lastClearedSnapshot = null
            persistOnlineTracks(newTracks)
            if (old.isEmpty()) {
                val st = _state.value
                _state.update {
                    it.copy(
                        queue = appended,
                        currentIndex = 0,
                        currentTrack = appended.first(),
                        durationMs = appended.first().durationMs,
                        queueTotalDurationMs = appended.totalDurationMs(),
                        canUndoQueueClear = false,
                        errorMessage = null,
                        recoveryHint = null,
                    )
                }
                ctrl.setMediaItems(appended.map(::buildMediaItem), 0, 0L)
                applyPlayMode(ctrl, st.playMode)
                applyPlaybackParameters(ctrl, st.playbackSpeed, st.preservePitch)
                persistSnapshot()
                notice("已添加 ${addedCount} 首到播放队列")
            } else {
                _state.update {
                    it.copy(
                        queue = appended,
                        queueTotalDurationMs = appended.totalDurationMs(),
                        canUndoQueueClear = false,
                    )
                }
                ctrl.addMediaItems(newTracks.map(::buildMediaItem))
                persistSnapshot()
                notice("已追加 ${addedCount} 首到队尾")
            }
        }
    }

    fun moveQueueItem(fromIndex: Int, toIndex: Int) {
        val st = _state.value
        val reordered = reorderQueue(st.queue, st.currentIndex, fromIndex, toIndex) ?: return
        _state.update {
            it.copy(
                queue = reordered.queue,
                currentIndex = reordered.currentIndex,
                currentTrack = reordered.queue.getOrNull(reordered.currentIndex),
            )
        }
        controller?.let { ctrl ->
            if (fromIndex in 0 until ctrl.mediaItemCount && toIndex in 0 until ctrl.mediaItemCount) {
                ctrl.moveMediaItem(fromIndex, toIndex)
                val actualIndex = ctrl.currentMediaItemIndex
                if (actualIndex in reordered.queue.indices && actualIndex != reordered.currentIndex) {
                    _state.update {
                        it.copy(
                            currentIndex = actualIndex,
                            currentTrack = reordered.queue[actualIndex],
                        )
                    }
                }
            }
        }
        persistSnapshot()
    }

    fun removeFromQueue(index: Int) {
        val st = _state.value
        if (index !in st.queue.indices) return
        val queue = st.queue.toMutableList().apply { removeAt(index) }
        val removedCurrent = index == st.currentIndex
        val ctrl = controller
        if (queue.isEmpty()) {
            stopWaitingForNetwork()
            saveLongAudioProgressForCurrent()
            listenTracker.finalizeCurrent(completed = false, explicitSkip = false)
            streamJob?.cancel()
            lyricJob?.cancel()
            tickerJob?.cancel()
            fadeJob?.cancel()
            _state.update {
                it.copy(
                    currentTrack = null,
                    queue = emptyList(),
                    currentIndex = -1,
                    isPlaying = false,
                    isBuffering = false,
                    positionMs = 0L,
                    durationMs = 0L,
                    lyrics = emptyList(),
                    errorMessage = null,
                    recoveryHint = null,
                    queueTotalDurationMs = 0L,
                )
            }
            ctrl?.removeMediaItem(index)
        } else {
            val position = if (index < st.currentIndex) st.currentIndex - 1 else st.currentIndex.coerceAtMost(queue.lastIndex)
            if (ctrl != null && ctrl.isConnected) {
                // Keep previous currentTrack when removing current item so reconcileCurrent()
                // detects the identity change and invokes transition(ctrl) to reload lyrics & duration.
                _state.update {
                    it.copy(
                        queue = queue,
                        currentIndex = position,
                        currentTrack = if (removedCurrent) it.currentTrack else queue[position],
                        queueTotalDurationMs = queue.totalDurationMs(),
                    )
                }
                if (index in 0 until ctrl.mediaItemCount) {
                    ctrl.removeMediaItem(index)
                }
                reconcileCurrent(ctrl)
            } else {
                val nextTrack = queue[position]
                _state.update {
                    it.copy(
                        queue = queue,
                        currentIndex = position,
                        currentTrack = nextTrack,
                        positionMs = if (removedCurrent) 0L else it.positionMs,
                        durationMs = if (removedCurrent) nextTrack.durationMs else it.durationMs,
                        lyrics = if (removedCurrent) emptyList() else it.lyrics,
                        queueTotalDurationMs = queue.totalDurationMs(),
                    )
                }
                if (removedCurrent) loadLyricsFor(nextTrack)
                connect()
            }
        }
        persistSnapshot()
    }

    fun clearQueueWithUndo(notice: (String) -> Unit) {
        val st = _state.value
        if (st.queue.isEmpty()) return
        stopWaitingForNetwork()
        lastClearedSnapshot = QueueUndoSnapshot(
            queue = st.queue,
            currentIndex = st.currentIndex.coerceIn(0, st.queue.lastIndex),
            positionMs = st.positionMs.coerceAtLeast(0L),
        )
        saveLongAudioProgressForCurrent()
        listenTracker.finalizeCurrent(completed = false, explicitSkip = false)
        streamJob?.cancel()
        lyricJob?.cancel()
        tickerJob?.cancel()
        fadeJob?.cancel()
        controller?.let { ctrl ->
            ctrl.pause()
            ctrl.stop()
            ctrl.clearMediaItems()
        }
        _state.update {
            it.copy(
                currentTrack = null,
                queue = emptyList(),
                currentIndex = -1,
                isPlaying = false,
                isBuffering = false,
                positionMs = 0L,
                durationMs = 0L,
                lyrics = emptyList(),
                errorMessage = null,
                recoveryHint = null,
                canUndoQueueClear = true,
                queueTotalDurationMs = 0L,
            )
        }
        persistSnapshot()
        onFavoriteStateRefreshNeeded?.invoke()
        notice("已清空播放队列")
    }

    fun undoLastQueueClear(notice: (String) -> Unit) {
        val snap = lastClearedSnapshot
        if (snap == null || snap.queue.isEmpty()) {
            notice("没有可撤销的清空记录")
            return
        }
        lastClearedSnapshot = null
        select { ctrl ->
            val st = _state.value
            val index = snap.currentIndex.coerceIn(snap.queue.indices)
            val track = snap.queue[index]
            _state.update {
                it.copy(
                    queue = snap.queue,
                    currentIndex = index,
                    currentTrack = track,
                    isPlaying = false,
                    isBuffering = false,
                    positionMs = snap.positionMs,
                    durationMs = track.durationMs,
                    canUndoQueueClear = false,
                    queueTotalDurationMs = snap.queue.totalDurationMs(),
                    errorMessage = null,
                    recoveryHint = null,
                )
            }
            // Restore strictly paused so audio does not start unexpectedly.
            ctrl.playWhenReady = false
            ctrl.setMediaItems(snap.queue.map(::buildMediaItem), index, snap.positionMs)
            applyPlayMode(ctrl, st.playMode)
            applyPlaybackParameters(ctrl, st.playbackSpeed, st.preservePitch)
            persistSnapshot()
            onFavoriteStateRefreshNeeded?.invoke()
            notice("已恢复播放队列（${snap.queue.size} 首）")
        }
    }

    fun clearOtherTracks(notice: (String) -> Unit) {
        val st = _state.value
        val curIdx = st.currentIndex
        if (st.queue.size <= 1 || curIdx !in st.queue.indices) {
            notice("当前队列中没有其他歌曲")
            return
        }
        val keep = st.queue[curIdx]
        val removedCount = st.queue.size - 1
        controller?.let { ctrl ->
            val count = ctrl.mediaItemCount
            if (curIdx + 1 < count) {
                ctrl.removeMediaItems(curIdx + 1, count)
            }
            if (curIdx > 0) {
                ctrl.removeMediaItems(0, curIdx)
            }
        }
        _state.update {
            it.copy(
                queue = listOf(keep),
                currentIndex = 0,
                currentTrack = keep,
                queueTotalDurationMs = keep.durationMs.coerceAtLeast(0L),
            )
        }
        persistSnapshot()
        notice("已清空其他 $removedCount 首歌曲")
    }

    fun clearPlayedTracks(notice: (String) -> Unit) {
        val st = _state.value
        val curIdx = st.currentIndex
        if (curIdx <= 0 || curIdx !in st.queue.indices) {
            notice("当前没有已播放的歌曲")
            return
        }
        val remaining = st.queue.drop(curIdx)
        controller?.let { ctrl ->
            if (curIdx <= ctrl.mediaItemCount) {
                ctrl.removeMediaItems(0, curIdx)
            }
        }
        _state.update {
            it.copy(
                queue = remaining,
                currentIndex = 0,
                currentTrack = remaining.firstOrNull(),
                queueTotalDurationMs = remaining.totalDurationMs(),
            )
        }
        persistSnapshot()
        notice("已清除 $curIdx 首已播放歌曲")
    }

    fun removeQueueItems(identityKeys: Set<String>, notice: (String) -> Unit) {
        if (identityKeys.isEmpty()) return
        val st = _state.value
        val result = removeTracksByIdentity(st.queue, st.currentIndex, identityKeys)
        if (result.removedCount == 0) return
        if (result.queue.isEmpty()) {
            clearQueueWithUndo(notice)
            return
        }
        val removedCurrent = st.currentTrack?.identityKey in identityKeys
        val ctrl = controller
        if (ctrl != null && ctrl.isConnected) {
            // Update queue first while retaining old currentTrack if current was removed,
            // so reconcileCurrent() invokes transition(ctrl) cleanly.
            _state.update {
                it.copy(
                    queue = result.queue,
                    currentIndex = result.currentIndex,
                    currentTrack = if (removedCurrent) it.currentTrack else result.queue.getOrNull(result.currentIndex),
                    queueTotalDurationMs = result.queue.totalDurationMs(),
                )
            }
            for (idx in result.removedIndices.asReversed()) {
                if (idx in 0 until ctrl.mediaItemCount) {
                    ctrl.removeMediaItem(idx)
                }
            }
            reconcileCurrent(ctrl)
        } else {
            val nextTrack = result.queue.getOrNull(result.currentIndex)
            _state.update {
                it.copy(
                    queue = result.queue,
                    currentIndex = result.currentIndex,
                    currentTrack = nextTrack,
                    positionMs = if (removedCurrent) 0L else it.positionMs,
                    durationMs = if (removedCurrent) nextTrack?.durationMs ?: 0L else it.durationMs,
                    lyrics = if (removedCurrent) emptyList() else it.lyrics,
                    queueTotalDurationMs = result.queue.totalDurationMs(),
                )
            }
            if (removedCurrent && nextTrack != null) loadLyricsFor(nextTrack)
            connect()
        }
        persistSnapshot()
        notice("已从队列移除 ${result.removedCount} 首歌曲")
    }

    fun clearError() {
        unregisterNetworkWait()
        networkWaitSince = null
        _state.update { it.copy(errorMessage = null, recoveryHint = null) }
    }

    private fun fail(message: String, recoveryHint: String? = null) {
        _state.update {
            it.copy(
                isPlaying = false,
                isBuffering = false,
                errorMessage = message,
                recoveryHint = recoveryHint,
            )
        }
    }

    fun reloadCurrentLyrics() {
        val track = _state.value.currentTrack ?: return
        loadLyricsFor(track, preferDb = true)
    }

    private fun loadLyricsFor(track: TrackItem, preferDb: Boolean = false) {
        lyricJob?.cancel()
        lyricJob = scope.launch(storageErrors) {
            val key = track.identityKey
            val (raw, dbLyrics) = withContext(Dispatchers.IO) {
                val fromDb = if (preferDb) repository.db.getTrack(key)?.lyricsText.orEmpty() else ""
                val resolved = (if (preferDb) fromDb else track.lyricsText.ifBlank {
                    repository.db.getTrack(key)?.lyricsText.orEmpty()
                }).ifBlank {
                    if (preferDb) return@withContext "" to fromDb
                    if (track.rawSourceJson.isBlank()) return@withContext "" to fromDb
                    val lyrics = repository.fetchDeclarativeLyrics(track).orEmpty()
                    if (lyrics.isNotBlank()) {
                        withContext(writes) { repository.db.updateTrackLyrics(key, lyrics) }
                    }
                    lyrics
                }
                resolved to fromDb
            }
            if (!isActive || _state.value.currentTrack?.identityKey != key) return@launch
            if (raw.isBlank()) {
                if (preferDb) {
                    _state.update { it.copy(lyrics = emptyList(), currentTrack = it.currentTrack?.copy(lyricsText = "")) }
                }
                return@launch
            }
            val res = if (raw.trimStart().startsWith("[") && raw.contains("(") && raw.contains(",0)")) {
                CloudyCore.parseLyrics(yrc = raw)
            } else {
                CloudyCore.parseLyrics(lrc = raw)
            }
            if (isActive && _state.value.currentTrack?.identityKey == key) {
                _state.update { st ->
                    val updatedTrack = if (preferDb && dbLyrics.isNotBlank()) {
                        st.currentTrack?.takeIf { it.identityKey == key }?.copy(lyricsText = dbLyrics) ?: st.currentTrack
                    } else {
                        st.currentTrack
                    }
                    st.copy(currentTrack = updatedTrack, lyrics = res.data.orEmpty())
                }
            }
        }
    }

    private fun startTicker() {
        if (tickerJob?.isActive == true) return
        tickerJob = scope.launch {
            while (isActive) {
                val ctrl = controller ?: break
                reconcileCurrent(ctrl)
                val isBuffering = ctrl.playbackState == Player.STATE_BUFFERING || streamJob?.isActive == true
                listenTracker.onPlaybackStateChanged(isPlaying = ctrl.isPlaying, isBuffering = isBuffering)
                val pos = ctrl.currentPosition.coerceAtLeast(0L)
                _state.update {
                    it.copy(
                        positionMs = pos,
                        durationMs = ctrl.duration.takeIf { d -> d > 0 } ?: it.durationMs,
                    )
                }
                val now = android.os.SystemClock.elapsedRealtime()
                if (now - lastSavedAt > 5000L) {
                    lastSavedAt = now
                    persistSnapshot()
                    val snapshot = _state.value
                    scope.launch(Dispatchers.IO) {
                        com.markio520.cloudymusic.widget.CloudyWidgetUpdater.updateProgress(context, snapshot)
                    }
                }
                delay(progressIntervalMs(screenVisible, overlayVisible))
            }
        }
    }

    private fun persistOnlineTracks(queue: List<TrackItem>) {
        scope.launch(writes + storageErrors) {
            val remote = queue.filter { it.rawSourceJson.isNotBlank() }
            if (remote.isNotEmpty()) repository.db.upsertTracks(remote)
        }
    }

    /** The system sets the restored queue a second time when it resumes playback. Shuffle it the same way. */
    internal fun keepShuffleOrder(timeline: Timeline) {
        pendingShuffle = shuffleOrderOf(timeline)
    }

    // Only the service's ExoPlayer knows the authoritative shuffle permutation.
    // Record it when the playlist changes, not on each position tick.
    internal fun onServicePlaylistChanged(timeline: Timeline): IntArray? {
        val restore = pendingShuffle
        pendingShuffle = null
        if (restore != null && timeline.windowCount == restore.first.size) {
            val window = Timeline.Window()
            if (restore.first.indices.all { timeline.getWindow(it, window).mediaItem.mediaId == restore.first[it] }) {
                return restore.second
            }
        }
        scope.launch(writes + storageErrors) {
            val (ids, order) = shuffleOrderOf(timeline) ?: return@launch
            repository.db.putState(SavedShuffle.KEY, SavedShuffle.encode(ids, order))
        }
        return null
    }

    private fun persistSnapshot() {
        val st = _state.value
        scope.launch(writes + storageErrors) {
            // Position saves run every few seconds. Write the queue only when it differs.
            val changed = savedQueue?.let { it !== st.queue && !it.sameQueue(st.queue) } ?: true
            repository.savePlaybackSnapshot(
                queueKeys = if (changed) st.queue.map { it.identityKey } else null,
                index = st.currentIndex.coerceAtLeast(0),
                positionMs = st.positionMs,
                mode = st.playMode,
            )
            savedQueue = st.queue
        }
    }

    fun release() {
        stopWaitingForNetwork()
        if (controller != null) {
            saveLongAudioProgressForCurrent()
            persistSnapshot()
        }
        listenTracker.finalizeCurrent(completed = false, explicitSkip = false)
        sleepTimer.cancel()
        selectionJob?.cancel()
        streamJob?.cancel()
        lyricJob?.cancel()
        tickerJob?.cancel()
        fadeJob?.cancel()
        connection?.cancel()
        connection = null
        connectJob?.cancel()
        controller?.removeListener(playerListener)
        val old = controller
        controller = null
        old?.release()
        streams.clear(cancel = true)
        _state.update { it.copy(isPlaying = false, isBuffering = false) }
    }

    companion object {
        val SPEED_PRESETS = listOf(0.5f, 0.75f, 1.0f, 1.25f, 1.5f, 1.75f, 2.0f)
        const val MIN_PLAYBACK_SPEED = 0.5f
        const val MAX_PLAYBACK_SPEED = 2.0f

        private const val FADE_IN_DURATION_MS = 220L
        private const val FADE_OUT_DURATION_MS = 180L
        private const val PREVIOUS_RESTART_THRESHOLD_MS = 3_000L
        private const val LONG_AUDIO_INITIAL_POS_THRESHOLD_MS = 5_000L

        private const val KEY_PLAYBACK_SPEED = "playback_speed"
        private const val KEY_PRESERVE_PITCH = "playback_preserve_pitch"
        private const val KEY_FADE_ON_PLAY_PAUSE = "fade_on_play_pause"

        /** Failures that may come from the connection. IO_UNSPECIFIED includes a stream URL that could not be resolved. */
        private val networkErrors = setOf(
            PlaybackException.ERROR_CODE_IO_UNSPECIFIED,
            PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_FAILED,
            PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_TIMEOUT,
        )

        val retryableErrors = setOf(
            PlaybackException.ERROR_CODE_IO_UNSPECIFIED,
            PlaybackException.ERROR_CODE_IO_BAD_HTTP_STATUS,
            PlaybackException.ERROR_CODE_IO_INVALID_HTTP_CONTENT_TYPE,
            PlaybackException.ERROR_CODE_IO_FILE_NOT_FOUND,
            PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_FAILED,
            PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_TIMEOUT,
            PlaybackException.ERROR_CODE_PARSING_CONTAINER_UNSUPPORTED,
        )
    }
}

internal enum class NetworkBack { RESUME, ASK, EXPIRED }

internal const val NETWORK_WAIT_LIMIT_MS = 10 * 60_000L

/**
 * What to do when the network returns. Android 12 and later do not let an app in the background start
 * playback by itself, Android 15 also withholds the audio focus, so there the user has to tap once.
 */
internal fun networkBackAction(waitedMs: Long, sdk: Int, importance: Int, wasPlaying: Boolean = true): NetworkBack = when {
    waitedMs > NETWORK_WAIT_LIMIT_MS -> NetworkBack.EXPIRED
    !wasPlaying -> NetworkBack.ASK
    sdk < Build.VERSION_CODES.S || importance <= ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND_SERVICE -> NetworkBack.RESUME
    else -> NetworkBack.ASK
}

/** Media IDs in list order and the order in which shuffle plays them, or null when it is incomplete. */
internal fun shuffleOrderOf(timeline: Timeline): Pair<List<String>, IntArray>? {
    val window = Timeline.Window()
    val ids = List(timeline.windowCount) { timeline.getWindow(it, window).mediaItem.mediaId }
    var next = timeline.getFirstWindowIndex(true)
    val order = IntArray(ids.size) {
        if (next !in ids.indices) return null
        next.also { next = timeline.getNextWindowIndex(it, Player.REPEAT_MODE_OFF, true) }
    }
    return ids to order
}

internal enum class PlayTap { START, PAUSE, WAIT }

/**
 * What one tap on play/pause does. While another app briefly holds the audio the button shows 「播放」:
 * take the audio back, except during a call, where playback goes on by itself afterwards.
 */
internal fun playTapAction(
    playWhenReady: Boolean,
    failed: Boolean,
    playbackState: Int,
    suppressed: Boolean,
    inCall: Boolean,
): PlayTap = when {
    !playWhenReady || failed || playbackState == Player.STATE_ENDED || playbackState == Player.STATE_IDLE -> PlayTap.START
    suppressed -> if (inCall) PlayTap.WAIT else PlayTap.START
    else -> PlayTap.PAUSE
}

/** Offline: stop on this song. Otherwise the song itself is at fault and is skipped. */
internal fun countsAsOffline(connected: Boolean, validated: Boolean, networkError: Boolean): Boolean =
    !connected || (networkError && !validated)

/** Word-by-word lyrics need smooth updates only while someone can see them. */
internal fun progressIntervalMs(screenVisible: Boolean, overlayVisible: Boolean): Long = when {
    screenVisible -> 60L
    overlayVisible -> 250L
    else -> 1_000L
}

internal fun playerFlagsForPlayMode(mode: PlayMode): Pair<Boolean, Int> = when (mode) {
    PlayMode.SEQUENTIAL -> false to Player.REPEAT_MODE_OFF
    PlayMode.REPEAT_ALL -> false to Player.REPEAT_MODE_ALL
    PlayMode.REPEAT_ONE -> false to Player.REPEAT_MODE_ONE
    PlayMode.SHUFFLE -> true to Player.REPEAT_MODE_ALL
}

internal fun playModeFromPlayer(shuffleEnabled: Boolean, repeatMode: Int): PlayMode = when {
    shuffleEnabled -> PlayMode.SHUFFLE
    repeatMode == Player.REPEAT_MODE_ONE -> PlayMode.REPEAT_ONE
    repeatMode == Player.REPEAT_MODE_ALL -> PlayMode.REPEAT_ALL
    else -> PlayMode.SEQUENTIAL
}

internal fun clampPlaybackSpeed(speed: Float): Float =
    if (speed.isNaN()) 1.0f else speed.coerceIn(PlaybackController.MIN_PLAYBACK_SPEED, PlaybackController.MAX_PLAYBACK_SPEED)

internal fun pitchForSpeed(speed: Float, preservePitch: Boolean): Float =
    if (preservePitch) 1.0f else clampPlaybackSpeed(speed)

internal fun classifyPlaybackError(track: TrackItem, errorCode: Int, errorDetail: String? = null): Pair<String, String> =
    when (errorCode) {
        PlaybackException.ERROR_CODE_IO_FILE_NOT_FOUND -> {
            if (track.isLocal) {
                "本地文件不存在或已被移除：《${track.title}》" to "请重新扫描本地音乐或重新导入该文件"
            } else {
                "音源文件不存在：《${track.title}》" to "请检查音源状态或点击重试刷新播放地址"
            }
        }
        PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_FAILED,
        PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_TIMEOUT -> {
            "网络连接失败，无法播放《${track.title}》" to "请检查网络连接后点击重试"
        }
        PlaybackException.ERROR_CODE_IO_BAD_HTTP_STATUS,
        PlaybackException.ERROR_CODE_IO_INVALID_HTTP_CONTENT_TYPE,
        PlaybackException.ERROR_CODE_IO_NO_PERMISSION,
        PlaybackException.ERROR_CODE_IO_READ_POSITION_OUT_OF_RANGE -> {
            if (track.isLocal) {
                "无法读取本地文件：《${track.title}》" to "请重新授权文件访问权限或重新导入"
            } else {
                "音源地址已失效或无权访问：《${track.title}》" to "请点击重试刷新地址或检查音源配置"
            }
        }
        PlaybackException.ERROR_CODE_PARSING_CONTAINER_UNSUPPORTED,
        PlaybackException.ERROR_CODE_PARSING_MANIFEST_UNSUPPORTED,
        PlaybackException.ERROR_CODE_DECODER_INIT_FAILED,
        PlaybackException.ERROR_CODE_DECODING_FAILED,
        PlaybackException.ERROR_CODE_DECODING_FORMAT_UNSUPPORTED -> {
            "暂不支持《${track.title}》的音频格式" to "当前设备解码器不支持该编码格式"
        }
        PlaybackException.ERROR_CODE_IO_UNSPECIFIED -> {
            if (track.isLocal) {
                "本地文件读取失败：《${track.title}》" to "文件可能已被移动或删除，请重新扫描本地音乐"
            } else {
                "无法加载《${track.title}》的音频流" to "请检查网络连接或音源状态后重试"
            }
        }
        else -> {
            val suffix = errorDetail?.takeIf { it.isNotBlank() && it.length <= 40 }?.let { "（$it）" }.orEmpty()
            "无法播放《${track.title}》$suffix" to "请检查音源或本地文件后重试"
        }
    }

internal fun shouldAutoSkipAfterFailure(
    consecutiveFailures: Int,
    queueSize: Int,
    hasNextItem: Boolean,
    repeatMode: Int,
): Boolean {
    if (queueSize <= 1) return false
    if (repeatMode == Player.REPEAT_MODE_ONE) return false
    if (consecutiveFailures >= queueSize) return false
    return hasNextItem
}

internal fun List<TrackItem>.totalDurationMs(): Long = sumOf { it.durationMs.coerceAtLeast(0L) }

internal fun List<TrackItem>.matchForInsert(current: Int, track: TrackItem): Int = when (track.identityKey) {
    getOrNull(current)?.identityKey -> current
    getOrNull(current + 1)?.identityKey -> current + 1
    else -> indexOfFirst { it.identityKey == track.identityKey }
}

internal fun List<TrackItem>.insertNext(current: Int, track: TrackItem): List<TrackItem> {
    val from = matchForInsert(current, track)
    if (from >= 0 && (from == current || from == current + 1)) return this
    val target = if (from in 0 until current) current else current + 1
    return toMutableList().apply {
        val item = if (from < 0) track else removeAt(from)
        add(target.coerceIn(0, size), item)
    }
}

internal fun List<TrackItem>.insertAllNext(current: Int, tracks: List<TrackItem>): QueueInsertResult {
    val playing = getOrNull(current)?.identityKey
    val inserted = tracks.distinctBy { it.identityKey }.filter { it.identityKey != playing }
    val moving = inserted.mapTo(HashSet()) { it.identityKey }
    val removed = indices.filter { it != current && moving.remove(this[it].identityKey) }
    val gone = removed.toHashSet()
    val index = current - removed.count { it < current }
    val queue = filterIndexedTo(ArrayList(size + inserted.size)) { i, _ -> i !in gone }
    queue.addAll(index + 1, inserted)
    return QueueInsertResult(queue, index, removed, inserted)
}

internal fun List<TrackItem>.appendUnique(additions: List<TrackItem>): List<TrackItem> {
    if (additions.isEmpty()) return this
    val existing = mapTo(HashSet(size)) { it.identityKey }
    val toAppend = mutableListOf<TrackItem>()
    for (track in additions) {
        if (existing.add(track.identityKey)) {
            toAppend.add(track)
        }
    }
    if (toAppend.isEmpty()) return this
    return this + toAppend
}

internal fun reorderQueue(
    queue: List<TrackItem>,
    currentIndex: Int,
    fromIndex: Int,
    toIndex: Int,
): QueueReorderResult? {
    if (fromIndex !in queue.indices || toIndex !in queue.indices || fromIndex == toIndex) return null
    val updated = queue.toMutableList()
    val moved = updated.removeAt(fromIndex)
    updated.add(toIndex, moved)
    val nextCurrent = when {
        currentIndex !in queue.indices -> currentIndex
        currentIndex == fromIndex -> toIndex
        fromIndex < currentIndex && toIndex >= currentIndex -> currentIndex - 1
        fromIndex > currentIndex && toIndex <= currentIndex -> currentIndex + 1
        else -> currentIndex
    }
    return QueueReorderResult(updated, nextCurrent)
}

internal fun removeTracksByIdentity(
    queue: List<TrackItem>,
    currentIndex: Int,
    identityKeys: Set<String>,
): QueueRemovalResult {
    if (identityKeys.isEmpty() || queue.isEmpty()) {
        return QueueRemovalResult(queue, currentIndex, 0, emptyList())
    }
    val removedIndices = mutableListOf<Int>()
    val remaining = mutableListOf<TrackItem>()
    var removedBeforeCurrent = 0
    queue.forEachIndexed { idx, track ->
        if (track.identityKey in identityKeys) {
            removedIndices.add(idx)
            if (idx < currentIndex) removedBeforeCurrent++
        } else {
            remaining.add(track)
        }
    }
    val nextIndex = if (remaining.isEmpty()) {
        -1
    } else {
        (currentIndex - removedBeforeCurrent).coerceIn(0, remaining.lastIndex)
    }
    return QueueRemovalResult(
        queue = remaining,
        currentIndex = nextIndex,
        removedCount = removedIndices.size,
        removedIndices = removedIndices,
    )
}
