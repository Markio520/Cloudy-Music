package com.markio520.cloudymusic.playback

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.view.KeyEvent
import android.view.ViewConfiguration
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.ForwardingPlayer
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.Timeline
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.ResolvingDataSource
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.audio.DefaultAudioSink
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.exoplayer.source.ShuffleOrder
import androidx.media3.session.CacheBitmapLoader
import androidx.media3.session.CommandButton
import androidx.media3.session.LibraryResult
import androidx.media3.session.MediaButtonReceiver
import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaSession
import androidx.media3.session.SessionCommand
import androidx.media3.session.SessionError
import androidx.media3.session.SessionResult
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.MainActivity
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.overlay.FloatingLyricsService
import com.markio520.cloudymusic.widget.CloudyWidgetUpdater
import com.markio520.cloudymusic.widget.EXTRA_OPEN_NOW_PLAYING
import java.io.IOException
import java.io.InterruptedIOException
import kotlin.random.Random
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.guava.future
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

private const val RESTORE_WAIT_MS = 2_000L
private const val RESTORE_POLL_MS = 20L

/**
 * Foreground Media3 MediaLibraryService powering background playback,
 * Android Auto browse/voice search, notification & lockscreen controls
 * (including favorite toggle), native audio effects binding, widget updates
 * and audio focus. ExoPlayer pauses when the headphones go away.
 */
class CloudyPlaybackService : MediaLibraryService() {

    private var mediaLibrarySession: MediaLibrarySession? = null
    @androidx.annotation.OptIn(UnstableApi::class)
    private var audioBridge: PlaybackAudioBridge? = null
    private var detachPlayerListener: (() -> Unit)? = null
    private var favoriteRefresh: Job? = null
    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val gate = PlaybackServiceGate()

    // A browser can create this service before consent. Leave onCreate to Media3 and
    // allocate the player only on a consented session request or service command.
    private fun ensurePlayback(): Boolean =
        gate.ensureStarted((application as CloudyApp).consent.isAccepted, ::initializePlayback)

    @androidx.annotation.OptIn(UnstableApi::class)
    private fun initializePlayback() {
        val audioAttributes = AudioAttributes.Builder()
            .setUsage(C.USAGE_MEDIA)
            .setContentType(C.AUDIO_CONTENT_TYPE_MUSIC)
            .build()

        val app = application as CloudyApp
        val playback = app.playback
        val repository = app.repository
        val balanceProcessor = ChannelBalanceAudioProcessor(
            onSupportChanged = { supported ->
                playback.audioEffects.updateBalanceSupported(supported)
            },
        )

        // ResolvingDataSource runs on Media3's loader thread, including during
        // pre-buffering. Never hand a placeholder URI to the network stack.
        val source = ResolvingDataSource.Factory(app.downloadManager.playbackCache.dataSourceFactory()) { spec ->
            if (spec.uri.scheme != STREAM_SCHEME) return@Factory spec
            val url = try {
                runBlocking { playback.streamUrl(spec.uri.schemeSpecificPart.orEmpty()) }
            } catch (_: InterruptedException) {
                throw InterruptedIOException()
            } catch (_: CancellationException) {
                throw InterruptedIOException()
            } ?: throw IOException("无法获取播放地址")
            spec.buildUpon().setUri(Uri.parse(url)).setKey(spec.uri.schemeSpecificPart).build()
        }

        fun renderers(processor: ChannelBalanceAudioProcessor) = object : DefaultRenderersFactory(this) {
            override fun buildAudioSink(
                context: Context,
                enableFloatOutput: Boolean,
                enableAudioTrackPlaybackParams: Boolean,
            ): AudioSink {
                return DefaultAudioSink.Builder(context)
                    .setEnableFloatOutput(enableFloatOutput)
                    .setEnableAudioTrackPlaybackParams(enableAudioTrackPlaybackParams)
                    .setAudioProcessors(arrayOf(processor))
                    .build()
            }
        }

        // The player and, during a crossfade, the one bringing the next song in: same files, same processing.
        fun newPlayer(processor: ChannelBalanceAudioProcessor) = ExoPlayer.Builder(this, renderers(processor))
            .setMediaSourceFactory(DefaultMediaSourceFactory(source))

        val player = newPlayer(balanceProcessor)
            .setAudioAttributes(audioAttributes, /* handleAudioFocus = */ true)
            .setHandleAudioBecomingNoisy(true)
            .setWakeMode(C.WAKE_MODE_LOCAL)
            .build()
        player.setShuffleOrder(QueueShuffleOrder(ShuffleOrder.DefaultShuffleOrder(0), playback::takeNextInsertion))
        // 「播完当前停止」 has to stop inside this song. Pausing after the change lets the next one be heard.
        serviceScope.launch {
            playback.sleepTimerState.collect { player.pauseAtEndOfMediaItems = playback.sleepTimer.stopsAfterThisTrack }
        }

        serviceScope.launch { SleepTimerNotice(this@CloudyPlaybackService).follow(playback.sleepTimerState) }

        audioBridge = PlaybackAudioBridge(app, serviceScope, player, balanceProcessor) { newPlayer(it).build() }.also {
            it.start()
            playback.audioEffects.bindChannelBalanceSink(it::setBalance)
        }
        playback.audioEffects.attachToAudioSession(player.audioSessionId)

        val openAppIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            putExtra(EXTRA_OPEN_NOW_PLAYING, true)
        }
        val sessionActivity = PendingIntent.getActivity(
            this,
            0,
            openAppIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val toggleFavoriteCommand = SessionCommand(CUSTOM_COMMAND_TOGGLE_FAVORITE, Bundle.EMPTY)

        val headsetClicks = HeadsetClicks(serviceScope, ViewConfiguration.getDoubleTapTimeout().toLong()) { count ->
            when (count) {
                1 -> playback.togglePlayPause()
                2 -> playback.skipToNext()
                else -> playback.skipToPrevious(restart = false)
            }
        }

        val libraryCallback = object : MediaLibrarySession.Callback {
            private val additions = mutableMapOf<MediaSession.ControllerInfo, MutableList<TrackItem>>()

            override fun onDisconnected(session: MediaSession, controller: MediaSession.ControllerInfo) {
                additions.remove(controller)
                super.onDisconnected(session, controller)
            }

            override fun onPlayerInteractionFinished(
                session: MediaSession,
                controller: MediaSession.ControllerInfo,
                playerCommands: Player.Commands,
            ) {
                // Our own controller pauses and stops to begin a network wait. Only a separate
                // controller's pause/stop command should revoke that intent.
                if (!gate.ready || controller.uid == applicationInfo.uid) return
                if (externalPause(playerCommands, player.playWhenReady)) {
                    playback.notePlaybackControl()
                    headsetClicks.cancel()
                    playback.cancelNetworkWait()
                }
                if (!playerCommands.contains(Player.COMMAND_CHANGE_MEDIA_ITEMS)) return
                val tracks = additions.remove(controller).orEmpty()
                val ids = List(player.mediaItemCount) { player.getMediaItemAt(it).mediaId }
                playback.applyExternalEdit(ids, tracks, player.currentMediaItemIndex)
            }

            override fun onConnect(
                session: MediaSession,
                controller: MediaSession.ControllerInfo,
            ): MediaSession.ConnectionResult {
                if (controller.uid != applicationInfo.uid && !controller.isTrusted) {
                    return MediaSession.ConnectionResult.reject()
                }
                val base = super.onConnect(session, controller)
                val sessionCommands = base.availableSessionCommands.buildUpon()
                    .add(toggleFavoriteCommand)
                    .build()
                return MediaSession.ConnectionResult.AcceptedResultBuilder(session)
                    .setAvailableSessionCommands(sessionCommands)
                    .setAvailablePlayerCommands(base.availablePlayerCommands)
                    .build()
            }

            override fun onCustomCommand(
                session: MediaSession,
                controller: MediaSession.ControllerInfo,
                customCommand: SessionCommand,
                args: Bundle,
            ): ListenableFuture<SessionResult> {
                if (customCommand.customAction == CUSTOM_COMMAND_TOGGLE_FAVORITE) {
                    serviceScope.launch {
                        val toggled = playback.toggleCurrentFavoriteFromService(player.currentMediaItem)
                        if (toggled != null && toggled.first.identityKey == player.currentMediaItem?.mediaId) {
                            refreshFavoriteAndWidget(playback, player)
                        }
                    }
                    return Futures.immediateFuture(SessionResult(SessionResult.RESULT_SUCCESS))
                }
                return super.onCustomCommand(session, controller, customCommand, args)
            }

            override fun onGetLibraryRoot(
                session: MediaLibrarySession,
                browser: MediaSession.ControllerInfo,
                params: LibraryParams?,
            ): ListenableFuture<LibraryResult<MediaItem>> {
                return Futures.immediateFuture(
                    LibraryResult.ofItem(CloudyAutoBrowseTree.buildRootItem(), params),
                )
            }

            override fun onGetChildren(
                session: MediaLibrarySession,
                browser: MediaSession.ControllerInfo,
                parentId: String,
                page: Int,
                pageSize: Int,
                params: LibraryParams?,
            ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> {
                return serviceScope.future(Dispatchers.IO) {
                    val items = CloudyAutoBrowseTree.getChildren(repository, parentId, page, pageSize)
                    LibraryResult.ofItemList(items.map { withSharedCover(it, browser) }, params)
                }
            }

            override fun onGetItem(
                session: MediaLibrarySession,
                browser: MediaSession.ControllerInfo,
                mediaId: String,
            ): ListenableFuture<LibraryResult<MediaItem>> {
                return serviceScope.future(Dispatchers.IO) {
                    if (mediaId == CloudyAutoBrowseTree.ROOT_ID) {
                        return@future LibraryResult.ofItem(CloudyAutoBrowseTree.buildRootItem(), null)
                    }
                    val track = CloudyAutoBrowseTree.resolveTrackItem(repository, mediaId)
                    if (track != null) {
                        LibraryResult.ofItem(
                            withSharedCover(CloudyAutoBrowseTree.playableItem(track).buildUpon().setMediaId(mediaId).build(), browser), null,
                        )
                    } else {
                        LibraryResult.ofError(SessionError(SessionError.ERROR_BAD_VALUE, "未找到曲目"))
                    }
                }
            }

            override fun onSearch(
                session: MediaLibrarySession,
                browser: MediaSession.ControllerInfo,
                query: String,
                params: LibraryParams?,
            ): ListenableFuture<LibraryResult<Void>> {
                return serviceScope.future(Dispatchers.IO) {
                    val count = CloudyAutoBrowseTree.searchTracks(repository, query).size
                    session.notifySearchResultChanged(browser, query, count, params)
                    LibraryResult.ofVoid(params)
                }
            }

            override fun onGetSearchResult(
                session: MediaLibrarySession,
                browser: MediaSession.ControllerInfo,
                query: String,
                page: Int,
                pageSize: Int,
                params: LibraryParams?,
            ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> {
                return serviceScope.future(Dispatchers.IO) {
                    val all = CloudyAutoBrowseTree.searchTracks(repository, query)
                    LibraryResult.ofItemList(pageOf(all, page, pageSize).map { withSharedCover(it, browser) }, params)
                }
            }

            override fun onAddMediaItems(
                mediaSession: MediaSession,
                controller: MediaSession.ControllerInfo,
                mediaItems: MutableList<MediaItem>,
            ): ListenableFuture<MutableList<MediaItem>> {
                return serviceScope.future(Dispatchers.IO) {
                    // Only our in-process controller can supply a URI. External clients
                    // (including voice commands) must resolve through the local library.
                    if (controller.uid == applicationInfo.uid && mediaItems.all { it.localConfiguration != null }) {
                        return@future mediaItems
                    }
                    val requested = mediaItems.mapNotNull { item ->
                        val query = item.requestMetadata.searchQuery.orEmpty()
                        val key = if (query.isNotBlank()) {
                            CloudyAutoBrowseTree.searchTracks(repository, query).firstOrNull()?.mediaId
                        } else item.mediaId
                        key?.let { CloudyAutoBrowseTree.resolveTrackItem(repository, it) }
                    }
                    externalQueue(requested, addingFor = controller).toMutableList()
                }
            }

            override fun onSetMediaItems(
                mediaSession: MediaSession,
                controller: MediaSession.ControllerInfo,
                mediaItems: MutableList<MediaItem>,
                startIndex: Int,
                startPositionMs: Long,
            ): ListenableFuture<MediaSession.MediaItemsWithStartPosition> {
                if (controller.uid == applicationInfo.uid && mediaItems.all { it.localConfiguration != null }) {
                    return super.onSetMediaItems(mediaSession, controller, mediaItems, startIndex, startPositionMs)
                }
                playback.notePlaybackControl()
                val revision = playback.controlRevision
                return serviceScope.future(Dispatchers.IO) {
                    val item = mediaItems.singleOrNull()
                    val selection = if (item == null) {
                        CloudyAutoBrowseTree.playableSelection(
                            mediaItems.map { CloudyAutoBrowseTree.resolveTrackItem(repository, it.mediaId) },
                            if (startIndex == C.INDEX_UNSET) 0 else startIndex,
                        )
                    } else {
                        CloudyAutoBrowseTree.selection(repository, item.mediaId, item.requestMetadata.searchQuery.orEmpty())
                    }
                    // A failed request leaves the queue on the phone as it is.
                    if (selection.tracks.isEmpty()) throw UnsupportedOperationException("没有找到匹配的歌曲")
                    MediaSession.MediaItemsWithStartPosition(
                        externalQueue(selection.tracks, revision = revision),
                        selection.index,
                        startPositionMs,
                    )
                }
            }

            // A pause key while waiting for the network changes nothing in the player itself.
            override fun onMediaButtonEvent(
                session: MediaSession,
                controllerInfo: MediaSession.ControllerInfo,
                intent: Intent,
            ): Boolean {
                if (!gate.ready) return true
                val key = androidx.core.content.IntentCompat.getParcelableExtra(intent, Intent.EXTRA_KEY_EVENT, KeyEvent::class.java)
                if (key?.action == KeyEvent.ACTION_DOWN && key.repeatCount == 0) playback.notePlaybackControl()
                if (key?.action == KeyEvent.ACTION_DOWN &&
                    (key.keyCode == KeyEvent.KEYCODE_MEDIA_PAUSE || key.keyCode == KeyEvent.KEYCODE_MEDIA_STOP)
                ) {
                    headsetClicks.cancel()
                    playback.cancelNetworkWait()
                }
                // Media3 takes the third click for a first one and pauses. Without a queue it still has to restore one.
                if (key?.action == KeyEvent.ACTION_DOWN && player.mediaItemCount > 0 &&
                    controllerInfo.controllerVersion == MediaSession.ControllerInfo.LEGACY_CONTROLLER_VERSION &&
                    (key.keyCode == KeyEvent.KEYCODE_HEADSETHOOK || key.keyCode == KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE)
                ) {
                    if (key.repeatCount == 0) headsetClicks.click()
                    return true
                }
                return super.onMediaButtonEvent(session, controllerInfo, intent)
            }

            /** Headset play key or the system media card after the process was gone. */
            override fun onPlaybackResumption(
                mediaSession: MediaSession,
                controller: MediaSession.ControllerInfo,
            ): ListenableFuture<MediaSession.MediaItemsWithStartPosition> = serviceScope.future(Dispatchers.Main.immediate) {
                // Connecting restores the saved queue, position, play mode and speed into this player.
                playback.awaitRestored()
                // The restored queue is sent to the player in a later message of this thread.
                withTimeoutOrNull(RESTORE_WAIT_MS) {
                    while (player.mediaItemCount == 0 && playback.state.value.queue.isNotEmpty()) delay(RESTORE_POLL_MS)
                }
                if (player.mediaItemCount == 0) throw UnsupportedOperationException("没有可继续播放的歌曲")
                playback.keepShuffleOrder(player.currentTimeline)
                MediaSession.MediaItemsWithStartPosition(
                    List(player.mediaItemCount, player::getMediaItemAt),
                    player.currentMediaItemIndex,
                    player.currentPosition.coerceAtLeast(0L),
                )
            }

            private suspend fun externalQueue(
                requested: List<TrackItem>,
                addingFor: MediaSession.ControllerInfo? = null,
                revision: Long? = null,
            ): List<MediaItem> {
                val tracks = app.proAudio.applyTagOverrides(requested)
                val items = tracks.map { track ->
                    CloudyAutoBrowseTree.playableItem(track).buildUpon()
                        .setMediaId(track.identityKey).setUri(track.playbackUri()).build()
                }
                if (tracks.isNotEmpty()) {
                    withContext(Dispatchers.Main.immediate) {
                        if (addingFor == null) {
                            if (!gate.ready || !playback.replaceExternalQueue(tracks, checkNotNull(revision))) {
                                throw CancellationException("播放请求已变更")
                            }
                        } else if (addingFor.uid != applicationInfo.uid) {
                            additions.getOrPut(addingFor) { mutableListOf() }.addAll(tracks)
                        }
                        Unit
                    }
                }
                return items
            }
        }

        // 「上一首」 from the notification, headsets and the car goes back the same way as in the app.
        val sessionPlayer = object : ForwardingPlayer(player) {
            override fun seekToPrevious() {
                if (previousRestartsSong(currentPosition, restart = true)) seekTo(0L) else seekToPreviousMediaItem()
            }

            override fun seekToPreviousMediaItem() {
                val heard = playback.previouslyHeardIndex()
                if (heard != null && heard < mediaItemCount) seekTo(heard, 0L) else super.seekToPreviousMediaItem()
            }
        }
        mediaLibrarySession = MediaLibrarySession.Builder(this, sessionPlayer, libraryCallback)
            .setSessionActivity(sessionActivity)
            .setBitmapLoader(CacheBitmapLoader(ArtworkBitmapLoader(this, serviceScope)))
            .build()

        val listener = object : Player.Listener {
            override fun onShuffleModeEnabledChanged(shuffleModeEnabled: Boolean) {
                if (shuffleModeEnabled) {
                    playback.onServiceShuffleEnabled(player.mediaItemCount, player.currentMediaItemIndex)
                        ?.let { player.setShuffleOrder(queueOrder(it)) }
                }
            }

            override fun onTimelineChanged(timeline: Timeline, reason: Int) {
                if (reason != Player.TIMELINE_CHANGE_REASON_PLAYLIST_CHANGED) return
                val order = playback.onServicePlaylistChanged(timeline) ?: return
                player.setShuffleOrder(queueOrder(order))
            }

            private fun queueOrder(order: IntArray) =
                QueueShuffleOrder(ShuffleOrder.DefaultShuffleOrder(order, Random.nextLong()), playback::takeNextInsertion)

            override fun onAudioSessionIdChanged(audioSessionId: Int) {
                playback.audioEffects.attachToAudioSession(audioSessionId)
            }

            override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
                // Auto may be the first client after a process restart. Connect only
                // after a real selection, so browsing alone never starts a queue.
                if (mediaItem != null) playback.connect()
                // Online songs also need Wi-Fi kept awake once the screen is off.
                val scheme = mediaItem?.localConfiguration?.uri?.scheme
                player.setWakeMode(if (isOnlineScheme(scheme)) C.WAKE_MODE_NETWORK else C.WAKE_MODE_LOCAL)
                // The last song of a shuffled round: the round after it gets an order of its own.
                if (player.shuffleModeEnabled && reason != Player.MEDIA_ITEM_TRANSITION_REASON_PLAYLIST_CHANGED) {
                    shuffleOrderOf(player.currentTimeline)?.second
                        ?.let { nextRoundOrder(it, player.currentMediaItemIndex) }
                        ?.let { player.setShuffleOrder(queueOrder(it)) }
                }
                refreshFavoriteAndWidget(playback, player)
            }

            override fun onIsPlayingChanged(isPlaying: Boolean) {
                refreshFavoriteAndWidget(playback, player)
            }

            override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
                if (!playWhenReady) headsetClicks.cancel()
                if (playWhenReady && !playback.sleepTimer.isFadingOut() && !playback.isFading() && player.volume == 0f) {
                    player.volume = 1.0f
                }
            }
        }
        player.addListener(listener)
        detachPlayerListener = { player.removeListener(listener) }

        playback.onFavoriteStateRefreshNeeded = {
            refreshFavoriteAndWidget(playback, player)
        }

        refreshFavoriteAndWidget(playback, player)
    }

    @androidx.annotation.OptIn(UnstableApi::class)
    private fun updateNotificationCustomLayout(isFavorite: Boolean) {
        val session = mediaLibrarySession ?: return
        val icon = if (isFavorite) CommandButton.ICON_HEART_FILLED else CommandButton.ICON_HEART_UNFILLED
        val label = if (isFavorite) "取消喜欢" else "喜欢"
        val button = CommandButton.Builder(icon)
            .setDisplayName(label)
            .setSessionCommand(SessionCommand(CUSTOM_COMMAND_TOGGLE_FAVORITE, Bundle.EMPTY))
            .build()
        session.setCustomLayout(listOf(button))
    }

    private fun withSharedCover(item: MediaItem, browser: MediaSession.ControllerInfo): MediaItem {
        val cover = item.mediaMetadata.artworkUri ?: return item
        val shared = ArtworkProvider.share(this, browser.packageName, CloudyAutoBrowseTree.parseTrackId(item.mediaId).second, cover)
        return item.buildUpon().setMediaMetadata(item.mediaMetadata.buildUpon().setArtworkUri(shared).build()).build()
    }

    private fun refreshFavoriteAndWidget(playback: PlaybackController, player: Player) {
        favoriteRefresh?.cancel()
        favoriteRefresh = serviceScope.launch {
            val mediaId = player.currentMediaItem?.mediaId.orEmpty()
            val isFav = if (mediaId.isNotBlank()) playback.isTrackFavorite(mediaId) else false
            if (mediaId != player.currentMediaItem?.mediaId.orEmpty()) return@launch
            updateNotificationCustomLayout(isFav)
            showInWidgets(player, isFav)
        }
    }

    private suspend fun showInWidgets(player: Player, isFavorite: Boolean) {
        val item = player.currentMediaItem
        val meta = item?.mediaMetadata
        val state = PlaybackUiState(
            currentTrack = item?.let {
                TrackItem(
                    identityKey = it.mediaId,
                    title = meta?.title?.toString().orEmpty(),
                    artist = meta?.artist?.toString().orEmpty(),
                    album = meta?.albumTitle?.toString().orEmpty(),
                    coverUri = meta?.artworkUri?.toString().orEmpty(),
                )
            },
            isPlaying = player.isPlaying,
            positionMs = player.currentPosition,
            durationMs = player.duration.coerceAtLeast(0L),
        )
        withContext(Dispatchers.IO) { CloudyWidgetUpdater.show(applicationContext, state, isFavorite) }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (!ensurePlayback()) {
            stopSelfResult(startId)
            return START_NOT_STICKY
        }
        if (intent?.action == ACTION_EXTEND_SLEEP_TIMER) {
            (application as? CloudyApp)?.playback?.extendSleepTimer()
        }
        return super.onStartCommand(intent, flags, startId)
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? {
        // Media resumption / Android Auto may bind before first-run consent: refuse until it is given.
        return if (ensurePlayback()) mediaLibrarySession else null
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        if (mediaLibrarySession == null) {
            stopSelf()
            return
        }
        val playback = (application as? CloudyApp)?.playback
        playback?.cancelNetworkWait()
        val player = mediaLibrarySession?.player
        if (player == null || !keepPlaybackService(player.playWhenReady, player.mediaItemCount, player.playbackState)) {
            // stopSelf alone does not unbind our application-scoped controller.
            playback?.release()
            stopSelf()
        }
    }

    @androidx.annotation.OptIn(UnstableApi::class)
    override fun onDestroy() {
        gate.close()
        detachPlayerListener?.invoke()
        detachPlayerListener = null
        audioBridge?.close()
        audioBridge = null
        val playback = if (mediaLibrarySession != null) (application as? CloudyApp)?.playback else null
        playback?.onFavoriteStateRefreshNeeded = null
        playback?.audioEffects?.release()
        // Swiped away earlier, the lyrics window stayed for the music only.
        if (playback?.screenVisible == false) stopService(Intent(this, FloatingLyricsService::class.java))
        serviceScope.cancel()
        mediaLibrarySession?.run {
            player.release()
            release()
        }
        mediaLibrarySession = null
        super.onDestroy()
    }

    companion object {
        const val CUSTOM_COMMAND_TOGGLE_FAVORITE = "com.markio520.cloudymusic.action.TOGGLE_FAVORITE"
    }
}

/** Wakes the service for a media key only when there is a queue to continue and consent was given. */
@UnstableApi
class CloudyMediaButtonReceiver : MediaButtonReceiver() {
    override fun shouldStartForegroundService(intent: Intent): Boolean = canResume()

    companion object {
        /** Set when the process starts. A foreground start without anything to play would be a crash. */
        internal var canResume: () -> Boolean = { false }
    }
}

internal fun isOnlineScheme(scheme: String?): Boolean = scheme == STREAM_SCHEME || scheme == "http" || scheme == "https"

/** [followsCurrent] tells a 「下一首播放」 at the end of the list from songs added there, which are spread at random. */
@UnstableApi
internal class QueueShuffleOrder(
    private val order: ShuffleOrder,
    private val followsCurrent: (index: Int, count: Int) -> Boolean,
) : ShuffleOrder by order {
    override fun cloneAndInsert(insertionIndex: Int, insertionCount: Int): ShuffleOrder {
        val next = followsCurrent(insertionIndex, insertionCount)
        if (next && order.length == 0 && insertionIndex == 0) {
            val requested = ShuffleOrder.DefaultShuffleOrder(IntArray(insertionCount) { it }, Random.nextLong())
            return QueueShuffleOrder(requested, followsCurrent)
        }
        if (insertionCount < 1 || insertionIndex <= 0 || insertionIndex >= order.length && !next) {
            return QueueShuffleOrder(order.cloneAndInsert(insertionIndex, insertionCount), followsCurrent)
        }
        var item = order.firstIndex
        val previous = IntArray(order.length) { item.also { item = order.getNextIndex(it) } }
        val shuffled = insertNext(previous, insertionIndex, insertionCount)
        return QueueShuffleOrder(ShuffleOrder.DefaultShuffleOrder(shuffled, Random.nextLong()), followsCurrent)
    }

    override fun cloneAndRemove(indexFrom: Int, indexToExclusive: Int) =
        QueueShuffleOrder(order.cloneAndRemove(indexFrom, indexToExclusive), followsCurrent)

    override fun cloneAndClear() = QueueShuffleOrder(order.cloneAndClear(), followsCurrent)
}
