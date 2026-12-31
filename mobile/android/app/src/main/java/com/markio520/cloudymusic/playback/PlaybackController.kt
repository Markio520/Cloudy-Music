package com.markio520.cloudymusic.playback

import android.app.ActivityManager
import android.content.ComponentName
import android.content.Context
import android.database.sqlite.SQLiteException
import android.media.AudioManager
import android.net.Uri
import android.os.Build
import android.os.SystemClock
import java.io.File
import java.net.InetSocketAddress
import java.net.Socket
import androidx.media3.common.MediaItem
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
import com.markio520.cloudymusic.data.local.LocalAudioScanner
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
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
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
import kotlin.random.Random

/** High-frequency playback progress, separated from [PlaybackUiState] so ~16Hz ticks do not churn UI state. */
data class PlaybackProgress(
    val positionMs: Long = 0L,
    val bufferedPositionMs: Long = 0L,
)

data class PlaybackUiState(
    val currentTrack: TrackItem? = null,
    val queue: List<TrackItem> = emptyList(),
    val currentIndex: Int = -1,
    val isPlaying: Boolean = false,
    /** Playing or about to: also true while loading. False when a tap on play would start it. */
    val isActive: Boolean = false,
    val isBuffering: Boolean = false,
    val positionMs: Long = 0L,
    val bufferedPositionMs: Long = 0L,
    val durationMs: Long = 0L,
    val playMode: PlayMode = PlayMode.SEQUENTIAL,
    val playbackSpeed: Float = 1.0f,
    val preservePitch: Boolean = true,
    val lyrics: List<LyricLine> = emptyList(),
    /** [lyrics] have no times: text to read, nothing to highlight or seek to. */
    val lyricsPlain: Boolean = false,
    val errorMessage: String? = null,
    val recoveryHint: String? = null,
    /** Stopped on a song because the network is gone. */
    val waitingForNetwork: Boolean = false,
    /** The last queue change that can be taken back, null without one. */
    val queueUndo: QueueUndo? = null,
    val queueTotalDurationMs: Long = 0L,
    val fadeOnPlayPause: Boolean = true,
    val playSource: String = ListeningPlaySources.OTHER,
    /** Media3's full permutation in queue indices. Empty until the matching timeline arrives. */
    val shuffleOrder: List<Int> = emptyList(),
)

/** [label] says what was done, [id] tells one change from the next. */
data class QueueUndo(val label: String, val id: Long)

internal data class QueueUndoSnapshot(
    val queue: List<TrackItem>,
    val currentIndex: Int,
    val positionMs: Long,
    val playSource: String = ListeningPlaySources.OTHER,
    /** The change took the current song away, so taking it back returns to that song. */
    val currentLost: Boolean = true,
    val shuffle: Pair<List<String>, IntArray>? = null,
    /** Original positions, in ascending order, for mapping surviving duplicate rows back on undo. */
    val removedIndices: List<Int> = emptyList(),
)

internal fun PlaybackUiState.restoringQueue(snapshot: QueueUndoSnapshot, keep: Int?): PlaybackUiState =
    copy(
        queue = snapshot.queue,
        shuffleOrder = snapshot.shuffle?.second?.toList().orEmpty(),
        currentIndex = keep ?: snapshot.currentIndex,
        currentTrack = if (keep != null) snapshot.queue[keep] else currentTrack,
        positionMs = if (keep != null) positionMs else snapshot.positionMs,
        bufferedPositionMs = if (keep != null) bufferedPositionMs else 0L,
        playSource = snapshot.playSource,
        queueTotalDurationMs = snapshot.queue.totalDurationMs(),
        errorMessage = if (keep != null) errorMessage else null,
        recoveryHint = if (keep != null) recoveryHint else null,
    )

// Disk snapshots carry no source. Only a still-known FM queue can keep it
// across controller reconnection, including the order of repeated rows.
internal fun PlaybackUiState.reconnectedSource(restored: List<TrackItem>): String =
    if (playSource == ListeningPlaySources.FM && restored.isNotEmpty() && queue.sameQueue(restored)) {
        ListeningPlaySources.FM
    } else ListeningPlaySources.OTHER

internal data class QueueInsertResult(
    val queue: List<TrackItem>,
    val currentIndex: Int,
    val removedIndices: List<Int>,
    val inserted: List<TrackItem>,
    val insertionIndex: Int,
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
    private val streams: QueueStreams = QueueStreams(
        CoroutineScope(scope.coroutineContext + Dispatchers.IO),
        downloaded = { it.localFileUri() ?: downloadedFile(it.identityKey) },
        elapsedMs = SystemClock::elapsedRealtime,
        resolve = { repository.resolveDeclarativeTrack(it, skippedSources(it.identityKey)) },
    )
    private val storageErrors = CoroutineExceptionHandler { _, error ->
        if (error !is SQLiteException) throw error
        _state.update { it.copy(errorMessage = "本地记录读写失败，请检查设备存储空间", recoveryHint = "请清理设备存储空间后重试") }
    }
    private var controller: MediaController? = null
    private var playerListener: Player.Listener? = null
    private var connection: CompletableDeferred<MediaController>? = null
    private var connectJob: Job? = null
    private var selectionJob: Job? = null
    private var streamJob: Job? = null
    private var lyricJob: Job? = null
    private var tickerJob: Job? = null
    private var fadeJob: Job? = null
    private var lastSavedAt = 0L
    private fun skippedSources(key: String): Set<String> = streams.skippedSources(key)

    private val streamRetry = StreamRetry()
    private var recorded = false
    private var consecutiveFailureCount = 0
    private var lastHandledFailureTrackKey: String? = null
    private var undoSnapshot: QueueUndoSnapshot? = null
    private var undoId = 0L
    private var queueSource = ListeningPlaySources.OTHER // Where the queue came from, as [playSource] changes per song.
    private var shuffleNow: Pair<List<String>, IntArray>? = null
    private var leavingKey: String? = null // No longer in the library: leaves the queue once it has finished playing.
    private var pendingShuffle: Pair<List<String>, IntArray>? = null
    private var longAudioResumedKey: String? = null
    private var explicitStart: Pair<Int, String>? = null
    private var networkWait: Job? = null
    private var networkWaitExpiry: Job? = null
    private var networkWaitSince: Long? = null // Kept across retries until playback runs or the user acts.
    private var probeJob: Job? = null
    private var preparedOnly = false // Loaded after the network came back, but only the user may start it.
    private val snapshots = PlaybackSnapshotWriter(repository::savePlaybackSnapshot)
    private val pendingResume = PendingResume(CoroutineScope(scope.coroutineContext + storageErrors))

    private val history = PlayHistory()
    private var goingBackTo: String? = null
    private var globalSpeed = 1f
    private var longAudioSpeed = 1f

    // Insertions meant to follow the current song, as the player will see them: at the end of the list
    // they look the same as songs added to the end of the queue.
    private val nextInsertions = ArrayDeque<Pair<Int, Int>>()
    // Contiguous rows explicitly requested next, including the current song as anchor.
    private var scheduled = IntRange.EMPTY
    private var restoringShuffleMode = false

    /** Set by the activity and the floating lyrics: how fine the position updates need to be. */
    var screenVisible = false
    var overlayVisible = false

    /** Main-thread invalidation token for asynchronous actions such as a voice lookup.
     * Advance on intent, before a connection wait or pause fade can delay the player event.
     * A command and its Media3 acknowledgement may both advance it. Only compare equality.
     */
    internal var controlRevision = 0L
        private set

    internal fun notePlaybackControl() {
        controlRevision++
    }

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
        getState = { key, default -> proAudioProvider()?.getDeviceProfile()?.effectValue(key, default) ?: default },
        putState = { key, value ->
            proAudioProvider()?.let { pro ->
                val device = pro.activeDeviceType.value // The one in use when the change was made.
                scope.launch(writes + storageErrors) { pro.editDeviceProfile(device) { it.withEffectValue(key, value) } }
            }
        },
        scope = scope,
    )
    val audioEffectState: StateFlow<AudioEffectState> = audioEffects.state

    val sleepTimer: SleepTimerManager = SleepTimerManager(
        scope = scope,
        onPausePlayback = {
            notePlaybackControl()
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
    private val _progress = MutableStateFlow(PlaybackProgress())
    val progress: StateFlow<PlaybackProgress> = _progress.asStateFlow()
    internal val streamInfo = MutableStateFlow<Pair<String, com.markio520.cloudymusic.data.audio.VerifiedAudioInfo>?>(null)

    private fun setProgress(positionMs: Long, bufferedPositionMs: Long = _progress.value.bufferedPositionMs) {
        val next = PlaybackProgress(positionMs.coerceAtLeast(0L), bufferedPositionMs.coerceAtLeast(0L))
        if (_progress.value != next) _progress.value = next
    }

    internal fun stateWithLiveProgress(): PlaybackUiState {
        val st = _state.value
        val p = _progress.value
        return if (st.positionMs == p.positionMs && st.bufferedPositionMs == p.bufferedPositionMs) st
        else st.copy(positionMs = p.positionMs, bufferedPositionMs = p.bufferedPositionMs)
    }
    private val _recentUpdates = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val recentUpdates = _recentUpdates.asSharedFlow()
    private val _favoriteUpdates = MutableSharedFlow<Pair<String, Boolean>>(extraBufferCapacity = 4)
    val favoriteUpdates: SharedFlow<Pair<String, Boolean>> = _favoriteUpdates.asSharedFlow()

    internal var onFavoriteStateRefreshNeeded: (() -> Unit)? = null

    // A listener belongs to exactly one connection. Media3 can deliver a pending event
    // after it was removed and a new controller has already restored the same item.
    private fun listenerFor(ctrl: MediaController) = object : Player.Listener {
        override fun onEvents(player: Player, events: Player.Events) {
            if (controller !== ctrl || player !== ctrl) return
            val active = ctrl.runsOrLoads()
            if (_state.value.isActive != active) _state.update { it.copy(isActive = active) }
            if (events.containsAny(
                    Player.EVENT_TIMELINE_CHANGED,
                    Player.EVENT_POSITION_DISCONTINUITY,
                    Player.EVENT_MEDIA_ITEM_TRANSITION,
                    Player.EVENT_IS_PLAYING_CHANGED,
                )
            ) {
                reconcileCurrent(ctrl)
            }
            if (events.containsAny(Player.EVENT_SHUFFLE_MODE_ENABLED_CHANGED, Player.EVENT_REPEAT_MODE_CHANGED)) {
                val mode = playModeFromPlayer(ctrl.shuffleModeEnabled, ctrl.repeatMode)
                if (_state.value.playMode != mode) {
                    _state.update { it.copy(playMode = mode) }
                    persistSnapshot()
                }
            }
            // Paused and suppressed players have no progress ticker. A system seek
            // must also supersede a pending audiobook resume at the very beginning.
            if (events.contains(Player.EVENT_POSITION_DISCONTINUITY) &&
                !events.contains(Player.EVENT_MEDIA_ITEM_TRANSITION) && current(ctrl) != null
            ) {
                val previous = _state.value.positionMs
                if (capturePosition(ctrl) && previous != _state.value.positionMs) {
                    listenTracker.onSeek(_state.value.positionMs)
                    persistSnapshot()
                    saveLongAudioProgressForCurrent()
                    com.markio520.cloudymusic.widget.CloudyWidgetUpdater.updateProgress(context, _state.value)
                }
            }
        }

        @androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
        override fun onPositionDiscontinuity(oldPosition: Player.PositionInfo, newPosition: Player.PositionInfo, reason: Int) {
            if (controller !== ctrl || reason != Player.DISCONTINUITY_REASON_SEEK) return
            if (oldPosition.mediaItem != null) notePlaybackControl()
            if (oldPosition.mediaItemIndex == newPosition.mediaItemIndex &&
                oldPosition.mediaItem?.mediaId == newPosition.mediaItem?.mediaId
            ) {
                cancelResumeForCurrent()
                if (newPosition.positionMs in 0L until LONG_AUDIO_INITIAL_POS_THRESHOLD_MS) {
                    current(ctrl)?.takeIf { it.identityKey == newPosition.mediaItem?.mediaId }
                        ?.let { clearLongAudioBookmark(it, _state.value.durationMs) }
                }
            }
        }

        override fun onIsPlayingChanged(isPlaying: Boolean) {
            if (controller !== ctrl || ctrl.isPlaying != isPlaying) return
            val isBuffering = ctrl.playbackState == Player.STATE_BUFFERING || streamJob?.isActive == true
            listenTracker.onPlaybackStateChanged(isPlaying = isPlaying, isBuffering = isBuffering)
            if (isPlaying) {
                if (!listenTracker.hasActiveTrack) {
                    controller?.let(::current)?.let {
                        listenTracker.onTrackStarted(it, _state.value.playSource, true, isBuffering)
                    }
                }
                stopWaitingForNetwork()
                streamRetry.retried = false
                consecutiveFailureCount = 0
                lastHandledFailureTrackKey = null
                _state.update { it.copy(isPlaying = true, errorMessage = null, recoveryHint = null) }
                recordIfPlaying()
                startTicker()
            } else {
                _state.update { it.copy(isPlaying = false) }
                tickerJob?.cancel()
                if (capturePosition(ctrl)) {
                    saveLongAudioProgressForCurrent()
                    persistSnapshot()
                }
            }
        }

        override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
            if (controller !== ctrl || ctrl.playWhenReady != playWhenReady) return
            notePlaybackControl()
            if (playWhenReady) {
                preparedOnly = false
                if (networkWait != null) stopWaitingForNetwork() // Started by a headset or the notification.
            } else if (fadeJob?.isActive == true) {
                // A system pause must not leave a delayed fade that pauses a later headset play.
                fadeJob?.cancel()
                if (!sleepTimer.isFadingOut()) ctrl.volume = 1f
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
            if (controller !== ctrl || ctrl.playbackState != playbackState) return
            val duration = ctrl.duration.takeIf { it > 0 }
            val isBuffering = playbackState == Player.STATE_BUFFERING || streamJob?.isActive == true
            listenTracker.onPlaybackStateChanged(
                isPlaying = ctrl.isPlaying,
                isBuffering = isBuffering,
            )
            val buffered = ctrl.bufferedPosition.coerceAtLeast(0L)
            setProgress(_progress.value.positionMs, buffered)
            _state.update {
                it.copy(
                    isBuffering = isBuffering,
                    bufferedPositionMs = buffered,
                    durationMs = duration ?: it.durationMs,
                )
            }
            if (playbackState == Player.STATE_READY) {
                if (preparedOnly) {
                    streamRetry.retried = false
                    networkWaitSince = null
                }
                current(ctrl)?.let { track ->
                    useSpeedOf(ctrl, duration ?: track.durationMs)
                    maybeRestoreLongAudioResume(ctrl, track)
                }
            }
            if (playbackState == Player.STATE_ENDED && capturePosition(ctrl)) {
                listenTracker.onTrackCompleted()
                saveLongAudioProgressForCurrent()
                persistSnapshot()
                sleepTimer.onTrackCompleted()
                dropFinished(current(ctrl)?.identityKey)
            }
        }

        override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
            if (controller !== ctrl) return
            if (mediaItem == null || mediaItem.mediaId != ctrl.currentMediaItem?.mediaId) return
            val completed = reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO ||
                reason == Player.MEDIA_ITEM_TRANSITION_REASON_REPEAT
            if (completed) {
                listenTracker.onTrackCompleted()
                if (sleepTimer.onTrackCompleted()) {
                    ctrl.pause()
                }
            }
            transition(ctrl, completedPrevious = completed)
            if (reason == Player.MEDIA_ITEM_TRANSITION_REASON_REPEAT) dropFinished(mediaItem.mediaId)
        }

        override fun onPlayerError(error: PlaybackException) {
            if (controller !== ctrl || ctrl.playerError == null) return
            val track = current(ctrl) ?: return
            if (!mayRecover(ctrl)) {
                streamJob?.cancel()
                val (message, hint) = classifyPlaybackError(track, error.errorCode, error.message)
                fail(message, hint)
                return
            }
            // Refresh a signed/temporary URL once. Preparing again reopens the same
            // Media3 item through the resolver and retains the current position.
            // A downloaded file that does not play falls back to the online song, which keeps its own retry.
            if (track.usesRemoteStream() && streams.skipLocalFile(track.identityKey)) {
                resolveCurrent(ctrl, track, retry = true)
            } else if (track.usesRemoteStream() && error.errorCode in retryableErrors &&
                streamRetry.tryRefresh(SystemClock.elapsedRealtime())
            ) {
                streams.invalidate(track.identityKey)
                resolveCurrent(ctrl, track, retry = true)
            } else if (track.usesRemoteStream() && otherSourceMayHelp(error.errorCode) && streams.skipSource(track.identityKey)) {
                // Each round leaves one more source out, so this ends.
                // With no other source to go to, the listener is told what went wrong with this one.
                resolveCurrent(ctrl, track, retry = true, failure = classifyPlaybackError(track, error.errorCode, error.message))
            } else {
                streamJob?.cancel()
                val (msg, hint) = classifyPlaybackError(track, error.errorCode, error.message)
                handleUnrecoverableTrackFailure(ctrl, track, msg, hint, error.errorCode in networkErrors)
            }
        }
    }

    /** 无法播放时换源: an address that fails while the device is online, or audio it cannot decode. */
    private fun otherSourceMayHelp(errorCode: Int): Boolean =
        (errorCode in retryableErrors || errorCode in decodingErrors) && repository.getSourceFailover() &&
            (errorCode !in networkErrors || repository.network.now().online)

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
                nextInsertions.clear()
                scheduled = IntRange.EMPTY
                playerListener = listenerFor(ctrl).also(ctrl::addListener)
                if (ctrl.mediaItemCount > 0) {
                    transition(ctrl, reconnecting = true)
                    if (ctrl.isPlaying) startTicker()
                }
                ready.complete(ctrl)
            } catch (e: Exception) {
                if (connection === ready) {
                    if (client === controller) playerListener?.let { client?.removeListener(it) }
                    playerListener = null
                    connection = null
                    controller = null
                    fail("播放服务连接失败，请重试", "请稍后重试或重新打开应用")
                }
                client?.release()
                ready.completeExceptionally(e)
                if (e is CancellationException && e !is TimeoutCancellationException) throw e
            }
        }
    }

    private suspend fun restore(ctrl: MediaController) {
        // Drain queued position and preference writes before a reconnect reads the database.
        val (prefs, recordingEnabled) = withContext(writes) {
            proAudioProvider() // Load persisted profiles before the first transition, off main.
            loadPersistedPrefs() to (listeningLedgerProvider()?.isRecordingEnabled ?: true)
        }
        setListeningRecording(recordingEnabled)
        globalSpeed = prefs.speed
        longAudioSpeed = prefs.longAudioSpeed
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
                        val speed = speedFor(restored[index].durationMs)
                        queueSource = _state.value.reconnectedSource(restored)
                        setProgress(position, 0L)
                        _state.value = PlaybackUiState(
                            queue = restored,
                            playSource = queueSource,
                            currentIndex = index,
                            currentTrack = restored[index],
                            positionMs = position,
                            durationMs = restored[index].durationMs,
                            playMode = snap.playMode,
                            playbackSpeed = speed,
                            preservePitch = prefs.preservePitch,
                            queueTotalDurationMs = restored.totalDurationMs(),
                            fadeOnPlayPause = prefs.fadeOnPlayPause,
                        )
                        // Strictly stay paused on restore (never auto-play on launch).
                        ctrl.playWhenReady = false
                        pendingShuffle = shuffle
                        restoringShuffleMode = shuffle != null && !ctrl.shuffleModeEnabled
                        ctrl.setMediaItems(restored.map(::buildMediaItem), index, position)
                        applyPlayMode(ctrl, snap.playMode)
                        applyPlaybackParameters(ctrl, speed, prefs.preservePitch)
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
        queueSource = _state.value.reconnectedSource(queue)
        setProgress(ctrl.currentPosition.coerceAtLeast(0L), ctrl.bufferedPosition.coerceAtLeast(0L))
        _state.value = PlaybackUiState(
            queue = proAudioProvider()?.applyTagOverrides(queue) ?: queue,
            shuffleOrder = shuffleNow?.takeIf { it.first == queue.map { track -> track.identityKey } }?.second?.toList().orEmpty(),
            playSource = queueSource,
            playMode = mode,
            playbackSpeed = activeSpeed,
            preservePitch = prefs.preservePitch,
            queueTotalDurationMs = queue.totalDurationMs(),
            fadeOnPlayPause = prefs.fadeOnPlayPause,
        )
    }

    /** True when the next tap on play/pause pauses. */
    private fun Player.runsOrLoads(): Boolean = playWhenReady && playerError == null &&
        (playbackState == Player.STATE_READY || playbackState == Player.STATE_BUFFERING) &&
        playbackSuppressionReason == Player.PLAYBACK_SUPPRESSION_REASON_NONE

    private data class PersistedPrefs(
        val playMode: PlayMode,
        val speed: Float,
        val longAudioSpeed: Float,
        val preservePitch: Boolean,
        val fadeOnPlayPause: Boolean,
    )

    private fun loadPersistedPrefs(): PersistedPrefs {
        val mode = PlayMode.fromStorage(repository.db.getState("last_play_mode", PlayMode.SEQUENTIAL.name))
        val speed = clampPlaybackSpeed(repository.db.getState(KEY_PLAYBACK_SPEED, "1.0").toFloatOrNull() ?: 1.0f)
        val longSpeed = clampPlaybackSpeed(repository.db.getState(KEY_LONG_AUDIO_SPEED, "1.0").toFloatOrNull() ?: 1.0f)
        val preservePitch = repository.db.getState(KEY_PRESERVE_PITCH, "true") != "false"
        val fade = repository.db.getState(KEY_FADE_ON_PLAY_PAUSE, "true") != "false"
        return PersistedPrefs(mode, speed, longSpeed, preservePitch, fade)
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
                if (controller === connected && connected.isConnected) action(connected)
            }
        }
    }

    // All commands await the same connection. Only the last selection made during
    // startup can take effect, without a fixed delay or a second service binding.
    private fun select(enqueue: Boolean = false, command: (MediaController) -> Unit) {
        notePlaybackControl()
        if (!enqueue) selectionJob?.cancel()
        connect()
        val ready = connection ?: return
        if (controller == null) _state.update { it.copy(isBuffering = true, errorMessage = null, recoveryHint = null) }
        val job = scope.launch {
            try {
                val connected = ready.await()
                if (controller === connected && connected.isConnected) command(connected)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                fail("播放未能开始，请重试", "请检查音频文件或网络连接")
            }
        }
        if (!enqueue) selectionJob = job
    }

    /**
     * [onReplaced] runs when this took the place of another queue, which [undoLastQueueChange] brings back.
     * A confirmed [startPositionMs], even zero, takes precedence over an audiobook bookmark.
     */
    fun playQueue(
        tracks: List<TrackItem>,
        startIndex: Int = 0,
        startPositionMs: Long? = null,
        source: String = _state.value.playSource,
        onReplaced: () -> Unit = {},
    ) {
        if (tracks.isEmpty()) return
        val index = startIndex.coerceIn(tracks.indices)
        consecutiveFailureCount = 0
        lastHandledFailureTrackKey = null
        select { ctrl ->
            val st = _state.value
            val position = tracks[index].confirmedStartPosition(startPositionMs)
            explicitStart = position?.let { index to tracks[index].identityKey }
            if (position != null) {
                cancelResumeForCurrent()
                if (position < LONG_AUDIO_INITIAL_POS_THRESHOLD_MS) clearLongAudioBookmark(tracks[index], tracks[index].durationMs)
            }
            val reuse = ctrl.mediaItemCount == tracks.size &&
                (if (position == null) st.queue.sameQueue(tracks) else st.queue.samePlaybackMedia(tracks))
            val newSource = ListeningPlaySources.normalize(source)
            scheduled = IntRange.EMPTY
            if (reuse) {
                queueSource = newSource
                _state.update { it.copy(playSource = newSource) }
                playIndex(ctrl, index, position)
            } else {
                val queue = tracks.toList()
                if (position != null) streams.clear()
                val replaced = st.queue.isNotEmpty()
                if (replaced) rememberForUndo("已替换播放列表", currentLost = true) else forgetUndo()
                queueSource = newSource
                leavingKey = null
                persistOnlineTracks(queue)
                if (st.playMode == PlayMode.SHUFFLE) {
                    pendingShuffle = queue.map { it.identityKey } to initialShuffleOrder(queue.size, index)
                }
                _state.update {
                    it.copy(
                        queue = queue,
                        shuffleOrder = emptyList(),
                        playSource = newSource,
                        currentTrack = if (position != null && queue[index].identityKey == it.currentTrack?.identityKey) {
                            queue[index]
                        } else it.currentTrack,
                        queueTotalDurationMs = queue.totalDurationMs(),
                        errorMessage = null,
                        recoveryHint = null,
                    )
                }
                ctrl.setMediaItems(queue.map(::buildMediaItem), index, position ?: 0L)
                applyPlayMode(ctrl, st.playMode)
                applyPlaybackParameters(ctrl, st.playbackSpeed, st.preservePitch)
                start(ctrl, restartEnded = position == null)
                if (replaced) onReplaced()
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

    private fun playIndex(ctrl: MediaController, index: Int, position: Long? = null) {
        ctrl.seekTo(index, position ?: 0L)
        reconcileCurrent(ctrl)
        start(ctrl, restartEnded = position == null)
    }

    private fun start(ctrl: MediaController, withFade: Boolean = false, restartEnded: Boolean = true) {
        if (ctrl.mediaItemCount == 0) {
            _state.update { it.copy(isBuffering = false) }
            return
        }
        fadeJob?.cancel()
        stopWaitingForNetwork()
        _state.update { it.copy(errorMessage = null, recoveryHint = null) }
        if (ctrl.playbackState == Player.STATE_IDLE) {
            if (ctrl.playerError != null || streamRetry.retried) {
                streamRetry.reset()
                current(ctrl)?.let { streams.invalidate(it.identityKey) }
            }
            ctrl.prepare()
        } else if (restartEnded && ctrl.playbackState == Player.STATE_ENDED) {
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
        val metadata = track.mediaMetadataBuilder().build()
        return MediaItem.Builder().setMediaId(track.identityKey).setUri(track.playbackUri()).setMediaMetadata(metadata)
            .apply { track.clipping()?.let(::setClippingConfiguration) }
            .build()
    }

    /** Update every occurrence without replacing its media URI, clipping or playback position. */
    internal fun onTagsChanged(edited: TrackItem) {
        val state = _state.value
        val rows = state.queue.indices.filter { state.queue[it].identityKey == edited.identityKey }
        if (rows.isEmpty()) return
        val queue = state.queue.toMutableList()
        for (i in rows) {
            queue[i] = queue[i].copy(
                title = edited.title, artist = edited.artist, album = edited.album, coverUri = edited.coverUri,
                trackNumber = edited.trackNumber, totalTrackCount = edited.totalTrackCount, year = edited.year,
            )
        }
        _state.update { it.copy(queue = queue, currentTrack = if (it.currentIndex in rows) queue[it.currentIndex] else it.currentTrack) }
        controller?.let { ctrl ->
            for (i in rows) {
                if (i < ctrl.mediaItemCount && ctrl.getMediaItemAt(i).mediaId == edited.identityKey) {
                    ctrl.replaceMediaItem(i, buildMediaItem(queue[i]))
                }
            }
        }
        persistSnapshot()
    }

    private fun TrackItem.usesRemoteStream(): Boolean = rawSourceJson.isNotBlank()

    // Invoked by the service's loader, independently of the activity lifecycle.
    internal suspend fun streamUrl(key: String): String? {
        val state = _state.value
        val track = state.currentTrack?.takeIf { it.identityKey == key }
            ?: state.queue.firstOrNull { it.identityKey == key }
            ?: withContext(Dispatchers.IO) { repository.db.getTrack(key) }
            ?: return null
        return streams.get(track)?.url
    }

    /** The file behind a queue item, null when it streams. Waits for the address when that is still being looked up. */
    internal suspend fun localFileOf(item: MediaItem): Uri? {
        val uri = item.localConfiguration?.uri ?: return null
        if (uri.scheme == "file" || uri.scheme == "content") return uri
        if (uri.scheme != STREAM_SCHEME) return null
        streamUrl(item.mediaId) ?: return null
        return streams.localFileOf(item.mediaId)?.let(Uri::parse)
    }

    /** Like [localFileOf], for a song whose address has been looked up. */
    internal fun hasLocalFile(item: MediaItem): Boolean = when (item.localConfiguration?.uri?.scheme) {
        "file", "content" -> true
        STREAM_SCHEME -> streams.localFileOf(item.mediaId) != null
        else -> false
    }

    // A quality or source setting change applies to future loads, leaving ongoing reads intact.
    fun invalidateResolvedStreams() = streams.clear()

    /** May run on a download worker. The player and its current read remain untouched. */
    internal fun onFileDownloaded(identityKey: String) = streams.fileDownloaded(identityKey)

    /** A source was removed or switched off: requests to it stop too. What is already playing goes on. */
    fun onSourcesLost() = streams.clear(cancel = true)

    /** A later pause or selection takes precedence over a car search still reading the library. */
    internal fun replaceExternalQueue(tracks: List<TrackItem>, revision: Long): Boolean {
        if (revision != controlRevision || tracks.isEmpty()) return false
        stopWaitingForNetwork()
        forgetUndo()
        // Do not let private FM refill an unrelated queue selected by an external controller.
        queueSource = ListeningPlaySources.OTHER
        leavingKey = null
        prepareExternalQueue(tracks, queueSource)
        return true
    }

    private fun prepareExternalQueue(tracks: List<TrackItem>, source: String) {
        scheduled = IntRange.EMPTY
        val order = shuffleNow?.takeIf { it.first == tracks.map { track -> track.identityKey } }?.second?.toList().orEmpty()
        _state.update {
            it.copy(queue = tracks, shuffleOrder = order, queueTotalDurationMs = tracks.totalDurationMs(), playSource = source)
        }
    }

    internal fun applyExternalEdit(ids: List<String>, additions: List<TrackItem>, index: Int) {
        val st = _state.value
        val queue = externalQueueOrder(st.queue, additions, ids) ?: return
        if (st.queue.sameQueue(queue) || queue.isNotEmpty() && index !in queue.indices) return
        notePlaybackControl()
        forgetUndo()
        if (queue.isEmpty()) return emptyQueue(clearPlayer = false)
        val current = queue[index]
        prepareExternalQueue(queue, st.playSource)
        if (st.currentTrack?.identityKey == current.identityKey) {
            _state.update { it.copy(currentIndex = index) }
            persistSnapshot()
        } else {
            // The controller may still be receiving this edit. Its next event also reconciles.
            controller?.takeIf { it.currentMediaItem?.mediaId == current.identityKey }?.let(::reconcileCurrent)
        }
    }

    private fun current(ctrl: MediaController): TrackItem? =
        _state.value.queue.getOrNull(ctrl.currentMediaItemIndex)?.takeIf {
            it.identityKey == ctrl.currentMediaItem?.mediaId
        }

    private fun capturePosition(ctrl: MediaController): Boolean {
        val updated = _state.value.atPlayerPosition(
            ctrl.currentMediaItemIndex, ctrl.currentMediaItem?.mediaId, ctrl.currentPosition,
        ) ?: return false
        setProgress(updated.positionMs, ctrl.bufferedPosition.coerceAtLeast(0L))
        _state.value = updated
        return true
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

    private fun transition(ctrl: MediaController, reconnecting: Boolean = false, completedPrevious: Boolean = false) {
        val track = current(ctrl) ?: return
        scheduled = scheduled.remainingAfter(ctrl.currentMediaItemIndex)
        val previousState = _state.value
        val previousTrack = previousState.currentTrack
        if (completedPrevious && previousTrack != null) {
            // A fast audiobook can finish more than the bookmark margin past the last tick.
            // Clear before a repeat reads the same track again on the serial dispatcher.
            clearLongAudioBookmark(previousTrack, previousState.durationMs)
        } else if (!reconnecting && previousTrack != null && previousTrack.identityKey != track.identityKey) {
            saveLongAudioProgress(previousTrack, _progress.value.positionMs, previousState.durationMs)
        }
        if (!reconnecting && previousTrack != null && previousTrack.identityKey != track.identityKey) {
            if (recorded && goingBackTo != track.identityKey) history.push(previousTrack.identityKey)
            goingBackTo = null
        }
        streamJob?.cancel()
        lyricJob?.cancel()
        streamRetry.reset()
        lastHandledFailureTrackKey = null
        if (!reconnecting && previousTrack?.identityKey != track.identityKey) stopWaitingForNetwork()
        // A source left out for a song gets another chance the next time it is played.
        previousTrack?.identityKey?.takeIf { it != track.identityKey }?.let(streams::forgetSkippedSources)
        recorded = reconnecting && ctrl.isPlaying
        pendingResume.cancel()
        // A surviving service, saved queue or confirmed cloud position already owns the position.
        val confirmed = explicitStart == (ctrl.currentMediaItemIndex to track.identityKey)
        explicitStart = null
        val repeating = completedPrevious && previousTrack?.identityKey == track.identityKey
        longAudioResumedKey = if (reconnecting || confirmed || repeating) track.identityKey else null
        val isBuffering = ctrl.playbackState == Player.STATE_BUFFERING
        listenTracker.onTrackStarted(
            track = track,
            playSource = previousState.playSource,
            isPlaying = ctrl.isPlaying,
            isBuffering = isBuffering,
        )
        val pos = ctrl.currentPosition.coerceAtLeast(0L)
        val buffered = ctrl.bufferedPosition.coerceAtLeast(0L)
        setProgress(pos, buffered)
        _state.update {
            it.copy(
                currentTrack = track,
                currentIndex = ctrl.currentMediaItemIndex,
                isPlaying = ctrl.isPlaying,
                isActive = ctrl.runsOrLoads(),
                isBuffering = isBuffering,
                positionMs = pos,
                bufferedPositionMs = buffered,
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
        useSpeedOf(ctrl, _state.value.durationMs)
        if (!reconnecting) {
            maybeRestoreLongAudioResume(ctrl, track)
        }
        recordIfPlaying()
        persistSnapshot()
        onFavoriteStateRefreshNeeded?.invoke()
        if (previousTrack?.identityKey != track.identityKey) dropFinished(previousTrack?.identityKey)
    }

    private fun resolveCurrent(
        ctrl: MediaController,
        track: TrackItem,
        retry: Boolean = false,
        failure: Pair<String, String>? = null,
    ) {
        streamJob?.cancel()
        _state.update { it.copy(isBuffering = true) }
        streamJob = scope.launch {
            val stream = streams.get(track)
            if (!isActive || controller !== ctrl || current(ctrl)?.identityKey != track.identityKey) return@launch
            if (stream == null) {
                // On the initial load while ExoPlayer is actively loading via ResolvingDataSource,
                // let ResolvingDataSource -> onPlayerError own the single retry and failure path
                // so a single track failure is never double-counted.
                if (retry || ctrl.playbackState == Player.STATE_IDLE || !ctrl.playWhenReady) {
                    streamRetry.retried = true
                    handleUnrecoverableTrackFailure(
                        ctrl = ctrl,
                        track = track,
                        message = failure?.first ?: "未能获取《${track.title}》的播放地址",
                        recoveryHint = failure?.second ?: "请检查音源配置或网络连接后重试",
                        networkError = true,
                    )
                } else {
                    _state.update { it.copy(isBuffering = ctrl.playbackState == Player.STATE_BUFFERING) }
                }
                return@launch
            }
            if (retry && mayRecover(ctrl)) ctrl.prepare()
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
        if (!mayRecover(ctrl)) return fail(message, recoveryHint)
        if (lastHandledFailureTrackKey == track.identityKey) return
        lastHandledFailureTrackKey = track.identityKey
        if (track.usesRemoteStream()) {
            val network = repository.network.now()
            if (countsAsOffline(network.online, network.validated, networkError, reachable = false)) {
                if (!network.online) return stopForNetwork(ctrl, track)
                // Phones without access to the system's check address always report 「unverified」.
                // Only a connection attempt tells a broken song from a missing network.
                _state.update { it.copy(isBuffering = true) }
                probeJob = scope.launch {
                    val reachable = internetReachable()
                    if (!isActive || controller !== ctrl || current(ctrl)?.identityKey != track.identityKey ||
                        lastHandledFailureTrackKey != track.identityKey
                    ) return@launch
                    if (!mayRecover(ctrl)) return@launch fail(message, recoveryHint)
                    if (countsAsOffline(network.online, network.validated, networkError, reachable)) stopForNetwork(ctrl, track)
                    else giveUpOn(ctrl, message, recoveryHint)
                }
                return
            }
        }
        giveUpOn(ctrl, message, recoveryHint)
    }

    /**
     * Every online song would fail the same way. Stays on this one, keeps the position and continues when the
     * network is back.
     */
    private fun stopForNetwork(ctrl: MediaController, track: TrackItem) {
        ctrl.pause()
        ctrl.stop()
        fail("网络已断开，停在《${track.title}》", "网络恢复后自动继续，在后台时需点一下播放")
        waitForNetwork()
    }

    private fun giveUpOn(ctrl: MediaController, message: String, recoveryHint: String) {
        // A background refresh may prepare the same song, never skip ahead and start another one.
        if (preparedOnly) return fail(message, recoveryHint)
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

    /** Tries the hosts of the enabled sources, all at once. The private cloud may sit in the local network and proves nothing. */
    private suspend fun internetReachable(): Boolean = withContext(Dispatchers.IO) {
        val hosts = sourceHosts(repository.db.getSourcePacks().filter { it.enabled }.map { it.childrenJson })
        hosts.map { (host, port) ->
            async { runCatching { Socket().use { it.connect(InetSocketAddress(host, port), PROBE_TIMEOUT_MS) } }.isSuccess }
        }.awaitAll().any { it }
    }

    private fun waitForNetwork() {
        unregisterNetworkWait()
        val now = SystemClock.elapsedRealtime()
        val since = networkWaitSince ?: now.also { networkWaitSince = it }
        val failedOn = repository.network.now().network
        // Started only once it is stored: a usable network ends the wait at once.
        val wait = scope.launch(start = CoroutineStart.LAZY) {
            repository.network.state.first { it.online && (it.validated || it.network != failedOn) }
            if (isActive && networkWait === coroutineContext[Job]) onNetworkBack(since)
        }
        networkWait = wait
        _state.update { it.copy(waitingForNetwork = networkWait != null) }
        networkWaitExpiry = scope.launch {
            delay((since + NETWORK_WAIT_LIMIT_MS - now).coerceAtLeast(0L))
            if (networkWait === wait) cancelNetworkWait()
        }
        wait.start()
    }

    private fun unregisterNetworkWait() {
        networkWaitExpiry?.cancel()
        networkWaitExpiry = null
        val wait = networkWait ?: return
        networkWait = null
        _state.update { it.copy(waitingForNetwork = false) }
        wait.cancel()
    }

    private fun stopWaitingForNetwork() {
        probeJob?.cancel()
        unregisterNetworkWait()
        networkWaitSince = null
        preparedOnly = false
    }

    internal val isWaitingForNetwork: Boolean get() = networkWait != null

    /** Ends the wait and says so. The song stays where it is until the user starts it. */
    internal fun cancelNetworkWait() {
        // A headset can disappear while the failed player's connectivity probe or
        // URL refresh is still pending, before there is a network subscription.
        if (networkWait == null) {
            val ctrl = controller ?: return
            if (probeJob?.isActive != true && !(ctrl.playerError != null && streamJob?.isActive == true)) return
            streamJob?.cancel()
            stopWaitingForNetwork()
            ctrl.pause()
            fail("播放已暂停", "点播放继续")
            return
        }
        stopWaitingForNetwork()
        _state.update { if (it.errorMessage == null) it else it.copy(recoveryHint = "已停止等待网络，点播放继续") }
    }

    private fun onNetworkBack(since: Long) {
        val process = ActivityManager.RunningAppProcessInfo().also(ActivityManager::getMyMemoryState)
        when (networkBackAction(SystemClock.elapsedRealtime() - since, Build.VERSION.SDK_INT, process.importance, wasPlaying = !preparedOnly && !inCall())) {
            NetworkBack.EXPIRED -> cancelNetworkWait()
            NetworkBack.RESUME -> {
                unregisterNetworkWait()
                retry()
            }
            NetworkBack.ASK -> select { ctrl ->
                // Loading brings the paused media notification back, and a tap there may start playback.
                unregisterNetworkWait()
                val track = current(ctrl) ?: return@select
                consecutiveFailureCount = 0
                lastHandledFailureTrackKey = null
                streamRetry.reset()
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
        streamRetry.reset()
        streams.invalidate(track.identityKey)
        _state.update { it.copy(errorMessage = null, recoveryHint = null, isBuffering = true) }
        if (track.usesRemoteStream()) {
            ctrl.play()
            resolveCurrent(ctrl, track, retry = true)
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

    private fun inCall(): Boolean =
        context.getSystemService(AudioManager::class.java)?.mode.let { it != null && it != AudioManager.MODE_NORMAL }

    private fun mayRecover(ctrl: MediaController): Boolean =
        canRefreshStream(preparedOnly, ctrl.playWhenReady, ctrl.playbackSuppressionReason, inCall())

    private fun playTap(ctrl: MediaController): PlayTap = playTapAction(
        playWhenReady = ctrl.playWhenReady,
        failed = ctrl.playerError != null,
        playbackState = ctrl.playbackState,
        suppressed = ctrl.playbackSuppressionReason != Player.PLAYBACK_SUPPRESSION_REASON_NONE,
        inCall = inCall(),
    )

    fun seekTo(positionMs: Long) {
        notePlaybackControl()
        val requested = _state.value
        withConnectedController { ctrl ->
            if (requested.currentTrack == null || requested.currentIndex != ctrl.currentMediaItemIndex ||
                requested.currentTrack.identityKey != current(ctrl)?.identityKey
            ) return@withConnectedController
            val duration = ctrl.duration.takeIf { it > 0L } ?: requested.durationMs.takeIf { it > 0L }
            val targetPos = positionMs.coerceIn(0L, duration ?: Long.MAX_VALUE)
            cancelResumeForCurrent()
            listenTracker.onSeek(targetPos)
            ctrl.seekTo(targetPos)
            val buffered = ctrl.bufferedPosition.coerceAtLeast(0L)
            setProgress(targetPos, buffered)
            _state.update { it.copy(positionMs = targetPos, bufferedPositionMs = buffered) }
            persistSnapshot()
            saveLongAudioProgressForCurrent()
            com.markio520.cloudymusic.widget.CloudyWidgetUpdater.updateProgress(context, stateWithLiveProgress())
        }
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

    /** With [restart] a song that has played for a while starts over first: buttons do that, a swipe does not. */
    fun skipToPrevious(restart: Boolean = true) = select { ctrl ->
        consecutiveFailureCount = 0
        lastHandledFailureTrackKey = null
        if (ctrl.mediaItemCount == 0) return@select
        if (previousRestartsSong(ctrl.currentPosition, restart)) {
            ctrl.seekTo(0L)
            setProgress(0L)
            _state.update { it.copy(positionMs = 0L) }
            start(ctrl)
            return@select
        }
        val heard = previouslyHeardIndex()
        if (heard != null) {
            ctrl.seekTo(heard, 0L)
        } else if (ctrl.hasPreviousMediaItem()) {
            ctrl.seekToPreviousMediaItem()
        } else if (_state.value.playMode == PlayMode.REPEAT_ALL) {
            ctrl.seekTo(ctrl.mediaItemCount - 1, 0L)
        } else {
            ctrl.seekTo(0, 0L)
        }
        reconcileCurrent(ctrl)
        start(ctrl)
    }

    /**
     * Shuffle: the song really heard before this one, once. After picking a song or a reshuffle the order says
     * something else. Also used by the notification and headsets, through the service.
     */
    internal fun previouslyHeardIndex(): Int? {
        val st = _state.value
        if (st.playMode != PlayMode.SHUFFLE) return null
        val index = history.popIndex(st.queue.map { it.identityKey }, st.currentIndex) ?: return null
        goingBackTo = st.queue[index].identityKey
        return index
    }

    // --- P01: Play Mode ---

    fun setPlayMode(mode: PlayMode) {
        withConnectedController {
            applyPlayMode(it, mode)
            _state.update { state -> state.copy(playMode = mode) }
            persistSnapshot()
        }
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

    fun extendSleepTimer() = sleepTimer.extend()

    fun setSleepTimerFadeOut(enabled: Boolean) {
        sleepTimer.setFadeOutEnabled(enabled)
    }

    fun cancelSleepTimer() {
        sleepTimer.cancel()
    }

    // --- P03: Playback Speed ---

    fun setPlaybackSpeed(speed: Float, preservePitch: Boolean = _state.value.preservePitch) {
        val clamped = clampPlaybackSpeed(speed)
        val long = hasOwnSpeed(_state.value.durationMs)
        if (long) longAudioSpeed = clamped else globalSpeed = clamped
        _state.update { it.copy(playbackSpeed = clamped, preservePitch = preservePitch) }
        withConnectedController { applyPlaybackParameters(it, clamped, preservePitch) }
        scope.launch(writes + storageErrors) {
            repository.db.putState(if (long) KEY_LONG_AUDIO_SPEED else KEY_PLAYBACK_SPEED, clamped.toString())
            repository.db.putState(KEY_PRESERVE_PITCH, preservePitch.toString())
        }
    }

    fun resetPlaybackSpeed() {
        setPlaybackSpeed(1.0f, preservePitch = true)
    }

    private fun speedFor(durationMs: Long): Float = if (hasOwnSpeed(durationMs)) longAudioSpeed else globalSpeed

    /** Audiobooks and podcasts keep their own speed, songs share one. */
    private fun useSpeedOf(ctrl: MediaController, durationMs: Long) {
        if (durationMs <= 0L) return
        val speed = speedFor(durationMs)
        if (speed == _state.value.playbackSpeed) return
        _state.update { it.copy(playbackSpeed = speed) }
        applyPlaybackParameters(ctrl, speed, _state.value.preservePitch)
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

    private fun clearLongAudioBookmark(track: TrackItem, durationMs: Long) {
        scope.launch(writes + storageErrors) {
            val manager = proAudioProvider() ?: return@launch
            val duration = durationMs.takeIf { it > 0 } ?: track.durationMs
            if (manager.longAudioProgressStore.shouldTrack(duration, manager.playbackConfig.value)) {
                manager.longAudioProgressStore.clearProgress(track.identityKey)
            }
        }
    }

    private fun saveLongAudioProgressForCurrent() {
        val st = _state.value
        val track = st.currentTrack ?: return
        val ctrl = controller?.takeIf { it.isConnected && st.currentIndex == it.currentMediaItemIndex &&
            track.identityKey == it.currentMediaItem?.mediaId }
        val pos = (ctrl?.currentPosition ?: _progress.value.positionMs).coerceAtLeast(0L)
        val dur = ctrl?.duration?.takeIf { it > 0L } ?: st.durationMs
        saveLongAudioProgress(track, pos, dur)
    }

    private fun saveLongAudioProgress(track: TrackItem, positionMs: Long, durationMs: Long) {
        val effectiveDuration = durationMs.takeIf { it > 0L } ?: track.durationMs
        if (effectiveDuration <= 0L) return
        scope.launch(writes + storageErrors) {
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

    private fun cancelResumeForCurrent() {
        pendingResume.cancel()
        longAudioResumedKey = _state.value.currentTrack?.identityKey
    }

    private fun maybeRestoreLongAudioResume(ctrl: MediaController, track: TrackItem) {
        if (longAudioResumedKey == track.identityKey) return
        val effectiveDuration = ctrl.duration.takeIf { it > 0L } ?: track.durationMs
        if (effectiveDuration <= 0L) return
        longAudioResumedKey = track.identityKey
        if (ctrl.currentPosition >= LONG_AUDIO_INITIAL_POS_THRESHOLD_MS) return
        pendingResume.read(load = {
            withContext(writes) {
                val manager = proAudioProvider() ?: return@withContext null
                val config = manager.playbackConfig.value
                if (!manager.longAudioProgressStore.shouldTrack(effectiveDuration, config)) {
                    return@withContext null
                }
                manager.longAudioProgressStore.getResumePosition(track.identityKey, config)
            }
        }) { resumePos ->
            if (controller === ctrl && current(ctrl)?.identityKey == track.identityKey &&
                ctrl.currentPosition < LONG_AUDIO_INITIAL_POS_THRESHOLD_MS
            ) {
                listenTracker.onSeek(resumePos)
                ctrl.seekTo(resumePos)
                setProgress(resumePos)
                _state.update { it.copy(positionMs = resumePos) }
            }
        }
    }

    // --- S03 Favorite sync with MediaSession / Widget ---

    fun notifyFavoriteChanged(identityKey: String, isFavorite: Boolean) {
        _favoriteUpdates.tryEmit(identityKey to isFavorite)
        onFavoriteStateRefreshNeeded?.invoke()
    }

    fun refreshFavorite() {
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
        if (!now) return scheduleNext(listOf(track), notice)
        select { ctrl ->
            val old = _state.value.queue
            val current = if (old.isEmpty()) -1 else ctrl.currentMediaItemIndex
            val from = old.matchForInsert(current, track)
            val queue = old.insertNext(current, track)
            val target = when {
                queue === old -> from
                from in 0 until current -> current
                else -> current + 1
            }
            scheduled = IntRange.EMPTY
            if (queue !== old) {
                forgetUndo()
                persistOnlineTracks(listOf(track))
                _state.update {
                    it.copy(
                        queue = queue,
                        shuffleOrder = emptyList(),
                        currentIndex = (target - 1).coerceAtLeast(0),
                        queueTotalDurationMs = queue.totalDurationMs(),
                    )
                }
                if (from < 0) {
                    nextInsertions += target to 1
                    ctrl.addMediaItem(target, buildMediaItem(track))
                } else ctrl.moveMediaItem(from, target)
            }
            playIndex(ctrl, target)
            persistSnapshot()
        }
    }

    fun insertAllNext(tracks: List<TrackItem>, notice: (String) -> Unit) {
        val playable = tracks.filter { it.playable }
        if (playable.isEmpty()) return notice("所选歌曲均无法播放")
        scheduleNext(playable, notice)
    }

    private fun scheduleNext(tracks: List<TrackItem>, notice: (String) -> Unit) {
        select(enqueue = true) { ctrl ->
            val old = _state.value.queue
            val current = if (old.isEmpty()) -1 else ctrl.currentMediaItemIndex
            val tail = scheduled.remainingAfter(current).lastOrNull() ?: current
            val result = old.insertAllNext(current, tracks, tail)
            if (result.inserted.isEmpty()) {
                return@select notice(if (tracks.all { it.identityKey == old.getOrNull(current)?.identityKey }) {
                    "当前正在播放此曲"
                } else "已安排下一首播放")
            }
            val target = result.insertionIndex
            val block = result.currentIndex.coerceAtLeast(0)..(target + result.inserted.lastIndex)
            // An already-adjacent row still reserves its place ahead of later requests.
            if (!ctrl.shuffleModeEnabled && result.queue == old) {
                scheduled = block
                return@select notice("已安排下一首播放")
            }
            forgetUndo()
            persistOnlineTracks(result.inserted)
            _state.update {
                it.copy(
                    queue = result.queue,
                    shuffleOrder = emptyList(),
                    currentIndex = result.currentIndex.coerceAtLeast(0),
                    queueTotalDurationMs = result.queue.totalDurationMs(),
                )
            }
            result.removedIndices.asReversed().forEach(ctrl::removeMediaItem)
            nextInsertions += target to result.inserted.size
            ctrl.addMediaItems(target, result.inserted.map(::buildMediaItem))
            if (old.isEmpty()) playIndex(ctrl, 0)
            scheduled = block
            persistSnapshot()
            notice(if (tracks.size == 1) "已安排下一首播放" else "已将 ${result.inserted.size} 首歌曲加入下一首播放")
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
            forgetUndo()
            persistOnlineTracks(newTracks)
            if (old.isEmpty()) {
                val st = _state.value
                if (st.playMode == PlayMode.SHUFFLE) {
                    pendingShuffle = appended.map { it.identityKey } to initialShuffleOrder(appended.size, 0)
                }
                _state.update {
                    it.copy(
                        queue = appended,
                        currentIndex = 0,
                        currentTrack = appended.first(),
                        durationMs = appended.first().durationMs,
                        queueTotalDurationMs = appended.totalDurationMs(),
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
                        shuffleOrder = emptyList(),
                        queueTotalDurationMs = appended.totalDurationMs(),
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
        scheduled = IntRange.EMPTY
        notePlaybackControl()
        forgetUndo()
        _state.update {
            it.copy(
                queue = reordered.queue,
                shuffleOrder = emptyList(),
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

    fun removeFromQueue(index: Int) = removeFromQueue(setOf(index))

    /** Rows by their place in the queue, so a song queued twice can lose just one of its rows. */
    fun removeFromQueue(indices: Set<Int>, notice: (String) -> Unit = {}) {
        val queue = _state.value.queue
        val rows = indices.filter { it in queue.indices }
        if (rows.isEmpty()) return
        val label = rows.singleOrNull()?.let { "已移除《${queue[it].title}》" } ?: "已移除 ${rows.size} 首"
        removeRows(rows, label)
        notice(label)
    }

    fun clearQueueWithUndo(notice: (String) -> Unit) {
        if (_state.value.queue.isEmpty()) return
        removeRows(_state.value.queue.indices.toList(), "已清空播放队列")
        notice("已清空播放队列")
    }

    fun clearOtherTracks(notice: (String) -> Unit) {
        val st = _state.value
        if (st.queue.size <= 1 || st.currentIndex !in st.queue.indices) return notice("当前队列中没有其他歌曲")
        val label = "已移除其他 ${st.queue.size - 1} 首"
        removeRows(st.queue.indices - st.currentIndex, label)
        notice(label)
    }

    /** [undoable] is off where the queue drops played songs by itself. */
    fun clearPlayedTracks(undoable: Boolean = true, notice: (String) -> Unit) {
        val st = _state.value
        val rows = playedRows(st.queue.size, st.currentIndex, st.playMode, st.shuffleOrder)
        if (rows.isEmpty()) return notice("当前没有已播放的歌曲")
        val label = "已移除 ${rows.size} 首已播放"
        removeRows(rows, label.takeIf { undoable })
        notice(label)
    }

    /** Every row of these songs, without an undo of its own. */
    fun removeQueueItems(identityKeys: Set<String>) =
        removeRows(removeTracksByIdentity(_state.value.queue, _state.value.currentIndex, identityKeys).removedIndices, null)

    /** The one way rows leave the queue. Without an [undoLabel] the change cannot be taken back. */
    private fun removeRows(rows: List<Int>, undoLabel: String?) {
        if (rows.isEmpty()) return
        notePlaybackControl()
        val st = _state.value
        val result = removeRowsAt(st.queue, st.currentIndex, rows.toSet())
        val removedCurrent = st.currentIndex in rows
        scheduled = if (removedCurrent || st.currentIndex !in scheduled) IntRange.EMPTY else {
            val last = scheduled.last
            result.currentIndex..(last - result.removedIndices.count { it <= last })
        }
        if (undoLabel != null) rememberForUndo(undoLabel, removedCurrent, result.removedIndices) else forgetUndo()
        if (result.queue.isEmpty()) {
            emptyQueue()
            return
        }
        val ctrl = controller
        if (ctrl != null && ctrl.isConnected) {
            // Keep the old currentTrack when it was removed: reconcileCurrent() then sees the change
            // and transition(ctrl) reloads lyrics and duration.
            _state.update {
                it.copy(
                    queue = result.queue,
                    shuffleOrder = emptyList(),
                    currentIndex = result.currentIndex,
                    currentTrack = if (removedCurrent) it.currentTrack else result.queue[result.currentIndex],
                    queueTotalDurationMs = result.queue.totalDurationMs(),
                )
            }
            for ((from, to) in contiguousRuns(result.removedIndices).asReversed()) {
                if (to < ctrl.mediaItemCount) ctrl.removeMediaItems(from, to + 1)
            }
            reconcileCurrent(ctrl)
        } else {
            val track = result.queue[result.currentIndex]
            if (removedCurrent) setProgress(0L, 0L)
            _state.update {
                it.copy(
                    queue = result.queue,
                    shuffleOrder = emptyList(),
                    currentIndex = result.currentIndex,
                    currentTrack = track,
                    positionMs = if (removedCurrent) 0L else it.positionMs,
                    bufferedPositionMs = if (removedCurrent) 0L else it.bufferedPositionMs,
                    durationMs = if (removedCurrent) track.durationMs else it.durationMs,
                    lyrics = if (removedCurrent) emptyList() else it.lyrics,
                    queueTotalDurationMs = result.queue.totalDurationMs(),
                )
            }
            if (removedCurrent) loadLyricsFor(track)
            connect()
        }
        persistSnapshot()
    }

    private fun emptyQueue(clearPlayer: Boolean = true) {
        scheduled = IntRange.EMPTY
        queueSource = ListeningPlaySources.OTHER
        explicitStart = null
        pendingResume.cancel()
        stopWaitingForNetwork()
        saveLongAudioProgressForCurrent()
        listenTracker.finalizeCurrent(completed = false, explicitSkip = false)
        streamJob?.cancel()
        lyricJob?.cancel()
        tickerJob?.cancel()
        fadeJob?.cancel()
        leavingKey = null
        if (clearPlayer) controller?.let { ctrl ->
            ctrl.pause()
            ctrl.stop()
            ctrl.clearMediaItems()
        }
        setProgress(0L, 0L)
        _state.update {
            it.copy(
                currentTrack = null,
                queue = emptyList(),
                shuffleOrder = emptyList(),
                playSource = ListeningPlaySources.OTHER,
                currentIndex = -1,
                isPlaying = false,
                isActive = false,
                isBuffering = false,
                positionMs = 0L,
                bufferedPositionMs = 0L,
                durationMs = 0L,
                lyrics = emptyList(),
                errorMessage = null,
                recoveryHint = null,
                queueTotalDurationMs = 0L,
            )
        }
        persistSnapshot()
        onFavoriteStateRefreshNeeded?.invoke()
    }

    // --- Taking back the last queue change ---

    private fun rememberForUndo(label: String, currentLost: Boolean, removedIndices: List<Int> = emptyList()) {
        val st = _state.value
        pendingShuffle = null
        undoSnapshot = QueueUndoSnapshot(
            queue = st.queue,
            currentIndex = st.currentIndex.coerceIn(0, st.queue.lastIndex),
            positionMs = (controller?.currentPosition ?: _progress.value.positionMs).coerceAtLeast(0L),
            playSource = queueSource,
            currentLost = currentLost,
            shuffle = shuffleNow,
            removedIndices = if (currentLost) emptyList() else removedIndices,
        )
        _state.update { it.copy(queueUndo = QueueUndo(label, ++undoId)) }
    }

    private fun forgetUndo() {
        pendingShuffle = null
        undoSnapshot = null
        _state.update { it.copy(queueUndo = null) }
    }

    /**
     * Brings back the queue from before the last removal, clearing or replacement, with its shuffle order.
     * A song that was never taken away keeps playing. Otherwise the old song returns at its old position, and
     * plays on only if something is playing now.
     */
    fun undoLastQueueChange(notice: (String) -> Unit) {
        val snap = undoSnapshot ?: return notice("没有可撤销的队列改动")
        scheduled = IntRange.EMPTY
        forgetUndo()
        select { ctrl ->
            val st = _state.value
            val keep = undoKeepIndex(snap, ctrl.currentMediaItem?.mediaId, ctrl.currentMediaItemIndex)
            pendingShuffle = snap.shuffle?.takeIf { (ids, _) -> ids == snap.queue.map { it.identityKey } }
            queueSource = snap.playSource
            leavingKey = null
            val index = keep ?: snap.currentIndex
            if (keep == null) setProgress(snap.positionMs, 0L)
            _state.update { it.restoringQueue(snap, keep) }
            if (keep != null) {
                val at = ctrl.currentMediaItemIndex
                if (at + 1 < ctrl.mediaItemCount) ctrl.removeMediaItems(at + 1, ctrl.mediaItemCount)
                if (at > 0) ctrl.removeMediaItems(0, at)
                if (index < snap.queue.lastIndex) ctrl.addMediaItems(snap.queue.drop(index + 1).map(::buildMediaItem))
                if (index > 0) ctrl.addMediaItems(0, snap.queue.take(index).map(::buildMediaItem))
            } else {
                val playing = ctrl.playWhenReady && ctrl.mediaItemCount > 0
                stopWaitingForNetwork()
                ctrl.playWhenReady = playing
                ctrl.setMediaItems(snap.queue.map(::buildMediaItem), index, snap.positionMs)
                applyPlayMode(ctrl, st.playMode)
                applyPlaybackParameters(ctrl, st.playbackSpeed, st.preservePitch)
                if (playing) ctrl.prepare()
            }
            reconcileCurrent(ctrl)
            persistSnapshot()
            onFavoriteStateRefreshNeeded?.invoke()
            notice("已恢复播放队列")
        }
    }

    // --- Songs that are gone from the library or the storage. Safe to call from any thread. ---

    /** Left the library: they leave the queue, the one being played once it has finished. */
    fun onTracksRemoved(keys: Set<String>) {
        if (keys.isNotEmpty()) scope.launch { dropTracks(keys) }
    }

    private fun dropTracks(keys: Set<String>) {
        val st = _state.value
        val rows = st.queue.indices.filter { st.queue[it].identityKey in keys }
        if (rows.isEmpty()) return
        val playing = st.currentIndex.takeIf { it in rows && st.isPlaying }
        if (playing != null) leavingKey = st.queue[playing].identityKey
        removeRows(rows - listOfNotNull(playing).toSet(), null)
        forgetUndo()
    }

    /**
     * Their files were deleted. [online] names the song to stream instead of a downloaded one (by the deleted
     * song's key). The rows switch over, the current one keeps its position. Songs without an online source
     * are treated like [onTracksRemoved].
     */
    fun onLocalFilesDeleted(keys: Set<String>, online: Map<String, TrackItem> = emptyMap()) {
        if (keys.isNotEmpty()) scope.launch {
            val st = _state.value
            val swaps = onlineReplacements(st.queue, keys, online)
            swaps.values.forEach { streams.forgetLocalFile(it.identityKey) }
            if (swaps.isNotEmpty()) {
                forgetUndo()
                val queue = st.queue.mapIndexed { i, track -> swaps[i] ?: track }
                val position = controller?.currentPosition ?: _progress.value.positionMs
                _state.update { it.copy(queue = queue) }
                controller?.let { ctrl ->
                    for ((i, track) in swaps) {
                        // Already played through the resolver, which finds the online address by itself.
                        if (st.queue[i].identityKey == track.identityKey && st.queue[i].playsThroughResolver()) continue
                        if (i < ctrl.mediaItemCount) ctrl.replaceMediaItem(i, buildMediaItem(track))
                        if (i == st.currentIndex) ctrl.seekTo(i, position.coerceAtLeast(0L))
                    }
                    reconcileCurrent(ctrl)
                }
                persistOnlineTracks(swaps.values.toList())
                persistSnapshot()
            }
            dropTracks(keys - swaps.keys.mapTo(HashSet()) { st.queue[it].identityKey })
        }
    }

    /** Called when the song changes or ends: the one kept only to finish playing goes now. */
    private fun dropFinished(finishedKey: String?) {
        val key = leavingKey ?: return
        if (finishedKey != key) return
        leavingKey = null
        removeRows(_state.value.queue.indices.filter { _state.value.queue[it].identityKey == key }, null)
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
                isActive = false,
                isBuffering = false,
                errorMessage = message,
                recoveryHint = recoveryHint,
            )
        }
    }

    /** Drops what is shown and reads the song's lyrics again from the start, as when it began to play. */
    fun restoreCurrentLyrics() {
        val track = _state.value.currentTrack ?: return
        _state.update { it.copy(lyrics = emptyList()) }
        loadLyricsFor(track)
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
                // A version chosen by hand wins until the choice is undone.
                val picked = repository.pickedLyrics(key)
                if (picked.isNotBlank()) return@withContext picked to ""
                val resolved = (if (preferDb) fromDb else track.lyricsText.ifBlank {
                    repository.db.getTrack(key)?.lyricsText.orEmpty()
                }).ifBlank {
                    if (preferDb) return@withContext "" to fromDb
                    if (track.rawSourceJson.isBlank()) return@withContext LocalAudioScanner.embeddedLyrics(context, track) to fromDb
                    val lyrics = repository.fetchDeclarativeLyrics(track).orEmpty()
                    if (lyrics.isNotBlank()) {
                        withContext(writes) { repository.db.storeTrackLyrics(track, lyrics) }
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
            val parsed = CloudyCore.parseLyrics(raw).data
            if (isActive && _state.value.currentTrack?.identityKey == key) {
                _state.update { st ->
                    val updatedTrack = if (preferDb && dbLyrics.isNotBlank()) {
                        st.currentTrack?.takeIf { it.identityKey == key }?.copy(lyricsText = dbLyrics) ?: st.currentTrack
                    } else {
                        st.currentTrack
                    }
                    st.copy(currentTrack = updatedTrack, lyrics = parsed?.lines.orEmpty(), lyricsPlain = parsed?.plain == true)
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
                if (current(ctrl) == null) {
                    // The queue is being edited. Wait for the matching Media3 timeline.
                    delay(progressIntervalMs(screenVisible, overlayVisible))
                    continue
                }
                val isBuffering = ctrl.playbackState == Player.STATE_BUFFERING || streamJob?.isActive == true
                listenTracker.onPlaybackStateChanged(isPlaying = ctrl.isPlaying, isBuffering = isBuffering)
                val pos = ctrl.currentPosition.coerceAtLeast(0L)
                val buffered = ctrl.bufferedPosition.coerceAtLeast(0L)
                val duration = ctrl.duration.takeIf { d -> d > 0 }
                if (!isFading()) sleepTimer.onTrackProgress(pos, ctrl.duration)
                setProgress(pos, buffered)
                if (duration != null && duration != _state.value.durationMs) {
                    _state.update { it.copy(durationMs = duration) }
                }
                val now = SystemClock.elapsedRealtime()
                val live = stateWithLiveProgress()
                com.markio520.cloudymusic.widget.CloudyWidgetUpdater.updateLyric(context, live, now)
                if (now - lastSavedAt > 5_000L) {
                    persistSnapshot()
                    saveLongAudioProgressForCurrent()
                    com.markio520.cloudymusic.widget.CloudyWidgetUpdater.updateProgress(context, live)
                }
                val interval = progressIntervalMs(screenVisible, overlayVisible)
                delay(if (sleepTimer.stopsAfterThisTrack && sleepTimer.isFadingOut()) minOf(interval, 250L) else interval)
            }
        }
    }

    private fun persistOnlineTracks(queue: List<TrackItem>) {
        scope.launch(writes + storageErrors) {
            val remote = queue.filter { it.rawSourceJson.isNotBlank() }
            if (remote.isNotEmpty()) repository.db.upsertTracks(remote)
        }
    }

    /** Whether this insertion is a 「下一首播放」 rather than songs added to the end. Each one is asked for once. */
    internal fun takeNextInsertion(index: Int, count: Int): Boolean = nextInsertions.remove(index to count)

    /** The system sets the restored queue a second time when it resumes playback. Shuffle it the same way. */
    internal fun keepShuffleOrder(timeline: Timeline) {
        pendingShuffle = shuffleOrderOf(timeline)
    }

    /** Enabling shuffle from the app, car or notification starts a new round, except on resume. */
    internal fun onServiceShuffleEnabled(size: Int, current: Int): IntArray? {
        if (restoringShuffleMode) {
            restoringShuffleMode = false
            return null
        }
        if (current !in 0 until size) return null
        val tail = scheduled.remainingAfter(current).lastOrNull()?.coerceAtMost(size - 1) ?: current
        return initialShuffleOrder(size, current, tail)
    }

    // Only the service's ExoPlayer knows the authoritative shuffle permutation.
    // Record it when the playlist changes, not on each position tick.
    internal fun onServicePlaylistChanged(timeline: Timeline): IntArray? {
        val restore = pendingShuffle
        val now = shuffleOrderOf(timeline) ?: return null
        if (restore != null && restore.first == now.first) {
            pendingShuffle = null
            if (!restore.second.contentEquals(now.second)) return restore.second
        }
        shuffleNow = now
        val queue = _state.value.queue
        if (now.first.size == queue.size && queue.indices.all { queue[it].identityKey == now.first[it] }) {
            _state.update { it.copy(shuffleOrder = now.second.toList()) }
        }
        // While an undo rebuilds the queue in several steps its order is still to come.
        if (pendingShuffle == null) scope.launch(writes + storageErrors) {
            repository.db.putState(SavedShuffle.KEY, SavedShuffle.encode(now.first, now.second))
        }
        return null
    }

    private fun persistSnapshot() {
        val st = stateWithLiveProgress()
        lastSavedAt = SystemClock.elapsedRealtime()
        scope.launch(writes + storageErrors) { snapshots.save(st) }
    }

    fun release() {
        restoringShuffleMode = false
        notePlaybackControl()
        explicitStart = null
        pendingResume.cancel()
        stopWaitingForNetwork()
        controller?.let { ctrl ->
            if (ctrl.isConnected) capturePosition(ctrl)
            saveLongAudioProgressForCurrent()
            persistSnapshot()
        }
        if (listenTracker.hasActiveTrack) listenTracker.finalizeCurrent(completed = false, explicitSkip = false)
        sleepTimer.cancel()
        selectionJob?.cancel()
        streamJob?.cancel()
        lyricJob?.cancel()
        tickerJob?.cancel()
        fadeJob?.cancel()
        connection?.cancel()
        connection = null
        connectJob?.cancel()
        playerListener?.let { controller?.removeListener(it) }
        playerListener = null
        val old = controller
        controller = null
        old?.release()
        streams.clear(cancel = true)
        streamInfo.value = null
        _state.update { it.copy(isPlaying = false, isActive = false, isBuffering = false) }
    }

    companion object {
        val SPEED_PRESETS = listOf(0.5f, 0.75f, 1.0f, 1.25f, 1.5f, 1.75f, 2.0f)
        const val MIN_PLAYBACK_SPEED = 0.5f
        const val MAX_PLAYBACK_SPEED = 2.0f

        private const val FADE_IN_DURATION_MS = 220L
        private const val FADE_OUT_DURATION_MS = 180L
        private const val PROBE_TIMEOUT_MS = 3_000
        private const val LONG_AUDIO_INITIAL_POS_THRESHOLD_MS = 5_000L

        private const val KEY_PLAYBACK_SPEED = "playback_speed"
        private const val KEY_LONG_AUDIO_SPEED = "playback_speed_long"
        private const val KEY_PRESERVE_PITCH = "playback_preserve_pitch"
        private const val KEY_FADE_ON_PLAY_PAUSE = "fade_on_play_pause"

        /** Failures that may come from the connection. IO_UNSPECIFIED includes a stream URL that could not be resolved. */
        private val networkErrors = setOf(
            PlaybackException.ERROR_CODE_IO_UNSPECIFIED,
            PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_FAILED,
            PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_TIMEOUT,
        )

        private val decodingErrors = setOf(
            PlaybackException.ERROR_CODE_DECODING_FAILED,
            PlaybackException.ERROR_CODE_DECODING_FORMAT_UNSUPPORTED,
            PlaybackException.ERROR_CODE_PARSING_CONTAINER_MALFORMED,
        )

        val retryableErrors = setOf(
            PlaybackException.ERROR_CODE_IO_READ_POSITION_OUT_OF_RANGE,
            PlaybackException.ERROR_CODE_IO_NO_PERMISSION,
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

/**
 * A song with an online source always goes through [STREAM_SCHEME]: the loader looks for its file on a background
 * thread and goes online when there is none. Building a queue must not touch the storage.
 */
internal fun TrackItem.playsThroughResolver(): Boolean = rawSourceJson.isNotBlank() || uri.isBlank()

internal fun TrackItem.playbackUri(): Uri =
    if (playsThroughResolver()) Uri.fromParts(STREAM_SCHEME, identityKey, null) else Uri.parse(uri.trim())

/** The song's own file while it is there. Reads the storage. */
internal fun TrackItem.localFileUri(): String? {
    val raw = uri.trim()
    return raw.takeIf {
        it.startsWith("content://", true) ||
            it.startsWith("file:", true) && Uri.parse(it).path?.let { path -> File(path).exists() } == true
    }
}

/** One automatic refresh per failure. A momentary success must not create a rapid retry loop. */
internal class StreamRetry {
    var retried = false
    private var lastRefreshMs: Long? = null

    fun tryRefresh(nowMs: Long): Boolean {
        val last = lastRefreshMs
        if (retried || last != null && nowMs - last < 5_000L) return false
        retried = true
        lastRefreshMs = nowMs
        return true
    }

    fun reset() {
        retried = false
        lastRefreshMs = null
    }
}

/** Only an explicit network-recovery preparation is allowed to refresh while paused. */
internal fun canRefreshStream(preparedOnly: Boolean, playWhenReady: Boolean, suppression: Int, inCall: Boolean): Boolean =
    if (preparedOnly) !playWhenReady else canRecoverPlayback(playWhenReady, suppression, inCall)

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

/**
 * Offline: stop on this song. Otherwise the song itself is at fault and is skipped. [reachable] is the result of a
 * connection attempt on a network the system could not verify.
 */
internal fun countsAsOffline(connected: Boolean, validated: Boolean, networkError: Boolean, reachable: Boolean): Boolean =
    !connected || (networkError && !validated && !reachable)

private val HTTP_ORIGIN = Regex("""(https?):(?:\\?/){2}([A-Za-z0-9.-]+)(?::(\d{1,5}))?""")

/** Hosts and ports named in the sources of the installed packs, a few are enough to tell whether the network works. */
internal fun sourceHosts(documents: List<String>, limit: Int = 4): List<Pair<String, Int>> =
    documents.asSequence().flatMap { HTTP_ORIGIN.findAll(it) }.mapNotNull { match ->
        val (scheme, host, port) = match.destructured
        val number = port.toIntOrNull() ?: if (scheme == "https") 443 else 80
        (host to number).takeIf { number in 1..65535 }
    }.distinct().take(limit).toList()

private const val PREVIOUS_RESTART_THRESHOLD_MS = 3_000L

internal fun previousRestartsSong(positionMs: Long, restart: Boolean): Boolean =
    restart && positionMs > PREVIOUS_RESTART_THRESHOLD_MS

internal const val LONG_AUDIO_MS = 15 * 60_000L

internal fun hasOwnSpeed(durationMs: Long): Boolean = durationMs >= LONG_AUDIO_MS

/** The songs really heard, newest last. */
internal class PlayHistory(private val limit: Int = 50) {
    private val keys = ArrayDeque<String>()

    fun push(key: String) {
        keys += key
        if (keys.size > limit) keys.removeFirst()
    }

    /** Takes songs off until one is in [queue] and not the one at [current]. */
    fun popIndex(queue: List<String>, current: Int): Int? {
        while (true) {
            val index = queue.indexOf(keys.removeLastOrNull() ?: return null)
            if (index >= 0 && index != current) return index
        }
    }
}

/**
 * The order for the next round of shuffle, made when its last song starts so it can be preloaded. Null while the
 * round still has songs to go.
 */
internal fun nextRoundOrder(order: IntArray, current: Int, random: Random = Random.Default): IntArray? {
    if (order.size < 3 || order.last() != current) return null
    return order.copyOf(order.size - 1).apply { shuffle(random) } + current
}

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

/** Once playback leaves the scheduled block, jumping back must not revive the old requests. */
internal fun IntRange.remainingAfter(current: Int): IntRange =
    if (current in this && current < last) current..last else IntRange.EMPTY

/** Keep the current song and all explicit next requests ahead of the randomized remainder. */
internal fun initialShuffleOrder(size: Int, current: Int, tail: Int = current, random: Random = Random.Default): IntArray {
    require(current in 0..tail && tail < size)
    val reserved = tail - current + 1
    val remaining = IntArray(size - reserved) { if (it < current) it else it + reserved }
    remaining.shuffle(random)
    return IntArray(reserved) { current + it } + remaining
}

internal fun List<TrackItem>.insertAllNext(current: Int, tracks: List<TrackItem>, tail: Int = current): QueueInsertResult {
    val reserved = (current..tail).mapNotNullTo(HashSet()) { getOrNull(it)?.identityKey }
    val inserted = tracks.distinctBy { it.identityKey }.filter { it.identityKey !in reserved }
    val removed = if (inserted.size == 1 && getOrNull(tail + 1)?.identityKey == inserted.single().identityKey) {
        // A duplicate before the current song must stay there if the requested copy is already next.
        listOf(tail + 1)
    } else {
        val moving = inserted.mapTo(HashSet()) { it.identityKey }
        indices.filter { it != current && moving.remove(this[it].identityKey) }
    }
    val gone = removed.toHashSet()
    val index = current - removed.count { it < current }
    val queue = filterIndexedTo(ArrayList(size + inserted.size)) { i, _ -> i !in gone }
    val target = index + (tail - current) + 1
    queue.addAll(target, inserted)
    return QueueInsertResult(queue, index, removed, inserted, target)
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

/**
 * Which rows count as "already played" for 清除已播放. In [PlayMode.SHUFFLE], with a shuffle order
 * that matches the current queue size, that is every row before [currentIndex]'s position in the
 * shuffle order — not every row before it in the (unrelated) queue/original order, which would both
 * miss unplayed songs that merely precede it and clear songs actually still to come. Until the
 * shuffle order catches up with a just-changed queue (sizes differ), fall back to original order.
 */
internal fun playedRows(queueSize: Int, currentIndex: Int, playMode: PlayMode, shuffleOrder: List<Int>): List<Int> {
    if (currentIndex <= 0 || currentIndex !in 0 until queueSize) return emptyList()
    if (playMode == PlayMode.SHUFFLE && shuffleOrder.size == queueSize) {
        val pos = shuffleOrder.indexOf(currentIndex)
        if (pos <= 0) return emptyList()
        return shuffleOrder.subList(0, pos)
    }
    return (0 until currentIndex).toList()
}

internal fun removeTracksByIdentity(
    queue: List<TrackItem>,
    currentIndex: Int,
    identityKeys: Set<String>,
): QueueRemovalResult =
    removeRowsAt(queue, currentIndex, queue.indices.filterTo(HashSet()) { queue[it].identityKey in identityKeys })

internal fun removeRowsAt(queue: List<TrackItem>, currentIndex: Int, rows: Set<Int>): QueueRemovalResult {
    val removed = queue.indices.filter { it in rows }
    if (removed.isEmpty()) return QueueRemovalResult(queue, currentIndex, 0, emptyList())
    val remaining = queue.filterIndexed { i, _ -> i !in rows }
    val index = if (remaining.isEmpty()) -1 else {
        (currentIndex - removed.count { it < currentIndex }).coerceIn(0, remaining.lastIndex)
    }
    return QueueRemovalResult(remaining, index, removed.size, removed)
}

/** Ascending [indices] as inclusive ranges, so a large removal is a few player commands instead of hundreds. */
internal fun contiguousRuns(indices: List<Int>): List<Pair<Int, Int>> {
    val runs = mutableListOf<Pair<Int, Int>>()
    for (i in indices) {
        val last = runs.lastOrNull()
        if (last != null && last.second == i - 1) runs[runs.lastIndex] = last.first to i else runs += i to i
    }
    return runs
}

/** Where the song playing now continues in the restored queue, null when the restored queue takes over. */
internal fun undoKeepIndex(snapshot: QueueUndoSnapshot, playingKey: String?, playingIndex: Int? = null): Int? {
    if (snapshot.currentLost || playingKey == null) return null
    if (playingIndex != null) {
        var original: Int = playingIndex
        for (removed in snapshot.removedIndices) {
            if (removed > original) break
            original++
        }
        return original.takeIf { snapshot.queue.getOrNull(it)?.identityKey == playingKey }
    }
    if (snapshot.queue.getOrNull(snapshot.currentIndex)?.identityKey == playingKey) return snapshot.currentIndex
    return snapshot.queue.indexOfFirst { it.identityKey == playingKey }.takeIf { it >= 0 }
}

/**
 * Row → online song for the queued songs in [keys] that can go on without their file. A row whose online song
 * is queued already gets none and is dropped.
 */
/** One song of an album file. */
internal fun TrackItem.clipping(): MediaItem.ClippingConfiguration? =
    if (startMs <= 0L && endMs <= 0L) null
    else MediaItem.ClippingConfiguration.Builder()
        .setStartPositionMs(startMs.coerceAtLeast(0L))
        .apply { if (endMs > startMs) setEndPositionMs(endMs) }
        .build()

internal fun onlineReplacements(
    queue: List<TrackItem>,
    keys: Set<String>,
    online: Map<String, TrackItem>,
): Map<Int, TrackItem> {
    val queued = queue.mapTo(HashSet()) { it.identityKey }
    return buildMap {
        queue.forEachIndexed { i, track ->
            if (track.identityKey !in keys) return@forEachIndexed
            val other = (online[track.identityKey] ?: track).takeIf { it.rawSourceJson.isNotBlank() } ?: return@forEachIndexed
            if (other.identityKey == track.identityKey || queued.add(other.identityKey)) put(i, other.copy(uri = ""))
        }
    }
}
