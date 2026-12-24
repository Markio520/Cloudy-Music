package com.markio520.cloudymusic.playback

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.view.KeyEvent
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.Timeline
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultDataSource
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
import java.io.IOException
import java.io.InterruptedIOException
import kotlin.random.Random
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.guava.future
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull

private const val RESTORE_WAIT_MS = 2_000L
private const val RESTORE_POLL_MS = 20L

/**
 * Foreground Media3 MediaLibraryService powering background playback,
 * Android Auto browse/voice search, notification & lockscreen controls
 * (including favorite toggle), native audio effects binding, widget state
 * broadcasts, audio focus, and wired/Bluetooth headset disconnect handling.
 */
class CloudyPlaybackService : MediaLibraryService() {

    private var mediaLibrarySession: MediaLibrarySession? = null
    private var audioBridge: PlaybackAudioBridge? = null
    private var headsetMonitor: BluetoothHeadsetMonitor? = null
    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    @androidx.annotation.OptIn(UnstableApi::class)
    override fun onCreate() {
        super.onCreate()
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
        playback.audioEffects.bindChannelBalanceSink(balanceProcessor::setBalance)

        // ResolvingDataSource runs on Media3's loader thread, including during
        // pre-buffering. Never hand a placeholder URI to the network stack.
        val source = ResolvingDataSource.Factory(DefaultDataSource.Factory(this)) { spec ->
            if (spec.uri.scheme != STREAM_SCHEME) return@Factory spec
            val url = try {
                runBlocking { playback.streamUrl(spec.uri.schemeSpecificPart.orEmpty()) }
            } catch (_: InterruptedException) {
                throw InterruptedIOException()
            } catch (_: CancellationException) {
                throw InterruptedIOException()
            } ?: throw IOException("无法获取播放地址")
            spec.withUri(Uri.parse(url))
        }

        val renderersFactory = object : DefaultRenderersFactory(this) {
            override fun buildAudioSink(
                context: Context,
                enableFloatOutput: Boolean,
                enableAudioTrackPlaybackParams: Boolean,
            ): AudioSink {
                return DefaultAudioSink.Builder(context)
                    .setEnableFloatOutput(enableFloatOutput)
                    .setEnableAudioTrackPlaybackParams(enableAudioTrackPlaybackParams)
                    .setAudioProcessors(arrayOf(balanceProcessor))
                    .build()
            }
        }

        val player = ExoPlayer.Builder(this, renderersFactory)
            .setMediaSourceFactory(DefaultMediaSourceFactory(source))
            .setAudioAttributes(audioAttributes, /* handleAudioFocus = */ true)
            .setHandleAudioBecomingNoisy(true)
            .setWakeMode(C.WAKE_MODE_LOCAL)
            .build()
        player.setShuffleOrder(QueueShuffleOrder(ShuffleOrder.DefaultShuffleOrder(0)))
        // 「播完当前停止」 has to stop inside this song. Pausing after the change lets the next one be heard.
        serviceScope.launch {
            playback.sleepTimerState.collect { player.pauseAtEndOfMediaItems = playback.sleepTimer.stopsAfterThisTrack }
        }

        audioBridge = PlaybackAudioBridge(app, serviceScope, player, balanceProcessor).also { it.start() }
        playback.audioEffects.attachToAudioSession(player.audioSessionId)

        val openAppIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val sessionActivity = PendingIntent.getActivity(
            this,
            0,
            openAppIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val toggleFavoriteCommand = SessionCommand(CUSTOM_COMMAND_TOGGLE_FAVORITE, Bundle.EMPTY)

        val libraryCallback = object : MediaLibrarySession.Callback {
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
                        if (toggled != null) {
                            updateNotificationCustomLayout(toggled.second)
                            broadcastWidgetState(player, toggled.second)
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
                    val all = CloudyAutoBrowseTree.getChildren(repository, parentId)
                    val slice = paginateMediaItems(all, page, pageSize)
                    LibraryResult.ofItemList(slice, params)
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
                            CloudyAutoBrowseTree.playableItem(track).buildUpon().setMediaId(mediaId).build(), null,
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
                    val slice = paginateMediaItems(all, page, pageSize)
                    LibraryResult.ofItemList(slice, params)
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
                        key?.let { CloudyAutoBrowseTree.resolveTrackItem(repository, it) }?.takeIf { it.playable }
                    }
                    externalQueue(requested).toMutableList()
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
                return serviceScope.future(Dispatchers.IO) {
                    val item = mediaItems.singleOrNull()
                    val selection = if (item == null) {
                        CloudyAutoBrowseTree.Selection(
                            mediaItems.mapNotNull { CloudyAutoBrowseTree.resolveTrackItem(repository, it.mediaId) }
                                .filter { it.playable },
                            startIndex.coerceAtLeast(0),
                        )
                    } else {
                        CloudyAutoBrowseTree.selection(repository, item.mediaId, item.requestMetadata.searchQuery.orEmpty())
                    }
                    // A failed request leaves the queue on the phone as it is.
                    if (selection.tracks.isEmpty()) throw UnsupportedOperationException("没有找到匹配的歌曲")
                    MediaSession.MediaItemsWithStartPosition(
                        externalQueue(selection.tracks),
                        selection.index.coerceAtMost(selection.tracks.lastIndex),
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
                val key = androidx.core.content.IntentCompat.getParcelableExtra(intent, Intent.EXTRA_KEY_EVENT, KeyEvent::class.java)
                if (key?.action == KeyEvent.ACTION_DOWN &&
                    (key.keyCode == KeyEvent.KEYCODE_MEDIA_PAUSE || key.keyCode == KeyEvent.KEYCODE_MEDIA_STOP)
                ) playback.cancelNetworkWait()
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

            private suspend fun externalQueue(requested: List<TrackItem>): List<MediaItem> {
                val tracks = app.proAudio.applyTagOverrides(requested)
                if (tracks.isNotEmpty()) {
                    kotlinx.coroutines.withContext(Dispatchers.Main.immediate) {
                        playback.prepareExternalQueue(tracks)
                    }
                }
                return tracks.map { track ->
                    val resolved = if (track.uri.isNotBlank()) Uri.parse(track.uri)
                        else Uri.fromParts(STREAM_SCHEME, track.identityKey, null)
                    CloudyAutoBrowseTree.playableItem(track).buildUpon()
                        .setMediaId(track.identityKey).setUri(resolved).build()
                }
            }
        }

        mediaLibrarySession = MediaLibrarySession.Builder(this, player, libraryCallback)
            .setSessionActivity(sessionActivity)
            .setBitmapLoader(CacheBitmapLoader(ArtworkBitmapLoader(this, serviceScope)))
            .build()

        player.addListener(object : Player.Listener {
            override fun onTimelineChanged(timeline: Timeline, reason: Int) {
                if (reason != Player.TIMELINE_CHANGE_REASON_PLAYLIST_CHANGED) return
                val order = playback.onServicePlaylistChanged(timeline) ?: return
                player.setShuffleOrder(QueueShuffleOrder(ShuffleOrder.DefaultShuffleOrder(order, Random.nextLong())))
            }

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
                refreshFavoriteAndWidget(playback, player)
            }

            override fun onIsPlayingChanged(isPlaying: Boolean) {
                refreshFavoriteAndWidget(playback, player)
            }

            override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
                if (playWhenReady && !playback.sleepTimer.isFadingOut() && !playback.isFading() && player.volume == 0f) {
                    player.volume = 1.0f
                }
            }
        })

        playback.onFavoriteStateRefreshNeeded = {
            refreshFavoriteAndWidget(playback, player)
        }

        headsetMonitor = BluetoothHeadsetMonitor(
            context = this,
            // Waiting for the network counts: it would otherwise go on through the speaker later.
            isPlaying = { player.isPlaying || player.playWhenReady || playback.isWaitingForNetwork },
            onForcePause = {
                playback.cancelNetworkWait()
                player.pause()
            },
        ).also { it.register() }

        refreshFavoriteAndWidget(playback, player)
    }

    @androidx.annotation.OptIn(UnstableApi::class)
    private fun updateNotificationCustomLayout(isFavorite: Boolean) {
        val session = mediaLibrarySession ?: return
        val icon = if (isFavorite) CommandButton.ICON_HEART_FILLED else CommandButton.ICON_HEART_UNFILLED
        val label = if (isFavorite) "取消收藏" else "收藏"
        val button = CommandButton.Builder(icon)
            .setDisplayName(label)
            .setSessionCommand(SessionCommand(CUSTOM_COMMAND_TOGGLE_FAVORITE, Bundle.EMPTY))
            .build()
        session.setCustomLayout(listOf(button))
    }

    private fun paginateMediaItems(
        items: List<MediaItem>,
        page: Int,
        pageSize: Int,
    ): List<MediaItem> {
        if (items.isEmpty()) return emptyList()
        if (pageSize <= 0) return items
        val start = (page.coerceAtLeast(0).toLong() * pageSize.toLong()).coerceAtMost(items.size.toLong()).toInt()
        val end = (start.toLong() + pageSize.toLong()).coerceAtMost(items.size.toLong()).toInt()
        return if (start < end) items.subList(start, end) else emptyList()
    }

    private fun refreshFavoriteAndWidget(playback: PlaybackController, player: Player) {
        serviceScope.launch {
            val mediaId = player.currentMediaItem?.mediaId.orEmpty()
            val isFav = if (mediaId.isNotBlank()) playback.isTrackFavorite(mediaId) else false
            if (mediaId != player.currentMediaItem?.mediaId.orEmpty()) return@launch
            updateNotificationCustomLayout(isFav)
            broadcastWidgetState(player, isFav)
        }
    }

    private fun broadcastWidgetState(player: Player, isFavorite: Boolean) {
        val item = player.currentMediaItem
        val meta = item?.mediaMetadata
        val intent = Intent(ACTION_PLAYBACK_STATE_CHANGED).apply {
            setPackage(packageName)
            putExtra(EXTRA_TRACK_ID, item?.mediaId.orEmpty())
            putExtra(EXTRA_TITLE, meta?.title?.toString().orEmpty())
            putExtra(EXTRA_ARTIST, meta?.artist?.toString().orEmpty())
            putExtra(EXTRA_ALBUM, meta?.albumTitle?.toString().orEmpty())
            putExtra(EXTRA_COVER_URI, meta?.artworkUri?.toString().orEmpty())
            putExtra(EXTRA_IS_PLAYING, player.isPlaying)
            putExtra(EXTRA_IS_FAVORITE, isFavorite)
        }
        sendBroadcast(intent)
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? {
        // Media resumption / Android Auto may bind before first-run consent: refuse until it is given.
        if ((application as? CloudyApp)?.consent?.isAccepted == false) return null
        return mediaLibrarySession
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        (application as? CloudyApp)?.playback?.cancelNetworkWait()
        val player = mediaLibrarySession?.player
        if (player == null || !player.playWhenReady || player.mediaItemCount == 0 || player.playbackState == Player.STATE_ENDED) {
            stopSelf()
        }
    }

    @androidx.annotation.OptIn(UnstableApi::class)
    override fun onDestroy() {
        audioBridge?.close()
        audioBridge = null
        val playback = (application as? CloudyApp)?.playback
        playback?.onFavoriteStateRefreshNeeded = null
        playback?.audioEffects?.release()
        headsetMonitor?.unregister()
        headsetMonitor = null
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
        const val ACTION_PLAYBACK_STATE_CHANGED = "com.markio520.cloudymusic.action.PLAYBACK_STATE_CHANGED"

        const val EXTRA_TRACK_ID = "extra_track_id"
        const val EXTRA_TITLE = "extra_title"
        const val EXTRA_ARTIST = "extra_artist"
        const val EXTRA_ALBUM = "extra_album"
        const val EXTRA_COVER_URI = "extra_cover_uri"
        const val EXTRA_IS_PLAYING = "extra_is_playing"
        const val EXTRA_IS_FAVORITE = "extra_is_favorite"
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

@UnstableApi
private class QueueShuffleOrder(private val order: ShuffleOrder) : ShuffleOrder by order {
    override fun cloneAndInsert(insertionIndex: Int, insertionCount: Int): ShuffleOrder {
        if (insertionCount < 1 || insertionIndex <= 0 || insertionIndex >= order.length) {
            return QueueShuffleOrder(order.cloneAndInsert(insertionIndex, insertionCount))
        }
        var item = order.firstIndex
        val previous = IntArray(order.length) { item.also { item = order.getNextIndex(it) } }
        val shuffled = insertNext(previous, insertionIndex, insertionCount)
        return QueueShuffleOrder(ShuffleOrder.DefaultShuffleOrder(shuffled, Random.nextLong()))
    }

    override fun cloneAndRemove(indexFrom: Int, indexToExclusive: Int) =
        QueueShuffleOrder(order.cloneAndRemove(indexFrom, indexToExclusive))

    override fun cloneAndClear() = QueueShuffleOrder(order.cloneAndClear())
}
