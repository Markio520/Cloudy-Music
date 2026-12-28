package com.markio520.cloudymusic.playback

import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import android.media.AudioManager
import android.net.Uri
import android.os.Build
import android.system.Os
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.Tracks
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.audio.*
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.overlay.FloatingLyricsPermission
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import java.io.FileInputStream
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.sin

/** The headphones or Bluetooth output among [types], or the speaker when there is none. */
internal fun audioOutputOf(types: List<Int>): AudioOutputDeviceType = when {
    types.any { it == AudioDeviceInfo.TYPE_BLUETOOTH_A2DP || it == AudioDeviceInfo.TYPE_BLE_HEADSET ||
        it == AudioDeviceInfo.TYPE_BLE_SPEAKER || it == AudioDeviceInfo.TYPE_HEARING_AID } -> AudioOutputDeviceType.BLUETOOTH
    types.any { it == AudioDeviceInfo.TYPE_WIRED_HEADPHONES || it == AudioDeviceInfo.TYPE_WIRED_HEADSET ||
        it == AudioDeviceInfo.TYPE_USB_HEADSET || it == AudioDeviceInfo.TYPE_USB_DEVICE } -> AudioOutputDeviceType.WIRED_HEADSET
    else -> AudioOutputDeviceType.SPEAKER
}

/** Only unplugging what is in use matters: a wired headset may go while the sound comes from Bluetooth. */
internal fun currentOutputRemoved(current: AudioOutputDeviceType, removed: List<Int>): Boolean =
    current != AudioOutputDeviceType.SPEAKER && removed.any { audioOutputOf(listOf(it)) == current }

/** Volumes of the song going out and the one coming in, equally loud together from start to end. */
internal fun crossfadeVolumes(fraction: Float): Pair<Float, Float> {
    val angle = fraction.coerceIn(0f, 1f) * (Math.PI / 2).toFloat()
    return cos(angle) to sin(angle)
}

/** Loudness tags by file and its last change, so that a song coming round again is not read again. */
internal class LoudnessCache(private val limit: Int = 256) {
    private val known = object : LinkedHashMap<String, ReplayGainInfo>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, ReplayGainInfo>) = size > limit
    }

    fun get(key: String, read: () -> ReplayGainInfo): ReplayGainInfo =
        synchronized(known) { known[key] } ?: read().also { synchronized(known) { known[key] = it } }
}

/** Binds the live decoder, audio route and local overlap player to the service lifecycle. */
@UnstableApi
internal class PlaybackAudioBridge(
    private val app: CloudyApp,
    private val scope: CoroutineScope,
    private val player: ExoPlayer,
    private val processor: ChannelBalanceAudioProcessor,
    private val newPlayer: (ChannelBalanceAudioProcessor) -> ExoPlayer,
) : Player.Listener {
    private val manager = app.getSystemService(AudioManager::class.java)
    private val item = MutableStateFlow<MediaItem?>(null)
    private val loudness = LoudnessCache()
    private var profile: DeviceAudioProfile? = null
    private var balance = 0f
    private var output = AudioOutputDeviceType.SPEAKER
    private val playing = MutableStateFlow(false)
    private var incoming: ExoPlayer? = null
    private var incomingProcessor: ChannelBalanceAudioProcessor? = null
    private var handover: Job? = null
    private var handingOver = false // Set before the job starts, whose first steps run at once.
    private var handoverSeekMs: Long? = null
    private var originalVolume: Float? = null
    private var closed = false
    private val devices = object : AudioDeviceCallback() {
        override fun onAudioDevicesAdded(added: Array<out AudioDeviceInfo>) = refreshRoute()
        override fun onAudioDevicesRemoved(removed: Array<out AudioDeviceInfo>) {
            if (closed) return
            // Nothing plays while waiting for the network, so the system does not announce the unplugging itself.
            // The song must not come back through the speaker.
            if (currentOutputRemoved(output, removed.filter { it.isSink }.map { it.type })) app.playback.cancelNetworkWait()
            refreshRoute()
        }
    }

    fun start() {
        player.addListener(this)
        manager.registerAudioDeviceCallback(devices, null)
        scope.launch {
            val pro = withContext(Dispatchers.IO) { app.proAudio }
            refreshRoute()
            // Equalizer, bass and balance are kept per output.
            launch { pro.activeDeviceType.collect { app.playback.audioEffects.reload() } }
            combine(pro.activeDeviceType, pro.deviceProfiles) { device, _ -> pro.getDeviceProfile(device) }
                .combine(item) { p, item -> p to item }.distinctUntilChanged().collectLatest { (p, item) ->
                    profile = p
                    processor.setReplayGain(gainOf(item, p))
                }
        }
        scope.launch {
            val pro = withContext(Dispatchers.IO) { app.proAudio }
            combine(playing, pro.playbackConfig) { active, config -> if (active) config else null }
                .collectLatest { config ->
                    if (config == null || config.crossfadeDurationMs <= 0) return@collectLatest
                    try {
                        while (isActive) delay(mix(config))
                    } finally {
                        releaseIncoming()
                    }
                }
        }
    }

    private fun refreshRoute() {
        if (closed) return
        val types = runCatching {
            if (Build.VERSION.SDK_INT >= 33) {
                val media = android.media.AudioAttributes.Builder().setUsage(android.media.AudioAttributes.USAGE_MEDIA).build()
                manager.getAudioDevicesForAttributes(media).map { it.type }
            } else emptyList()
        }.getOrDefault(emptyList()).ifEmpty { manager.getDevices(AudioManager.GET_DEVICES_OUTPUTS).map { it.type } }
        val device = audioOutputOf(types)
        // Another output means another chance for an equalizer the system refused before.
        if (device != output) app.playback.audioEffects.retryIfRefused()
        output = device
        scope.launch {
            val pro = withContext(Dispatchers.IO) { app.proAudio }
            if (!closed && output == device) pro.setActiveDevice(device)
        }
    }

    fun setBalance(value: Float) {
        balance = value
        processor.setBalance(value)
        incomingProcessor?.setBalance(value)
    }

    private suspend fun gainOf(item: MediaItem?, profile: DeviceAudioProfile): Float {
        if (item == null || profile.replayGainMode == ReplayGainMode.OFF) return 1f
        // Streams carry no tags to read without loading them twice.
        val file = app.playback.localFileOf(item)
        val tags = if (file == null) ReplayGainInfo() else withContext(Dispatchers.IO) { readGain(file) }
        return ReplayGainEngine.computeLinearGain(tags, profile.replayGainMode, profile.preampDb, profile.preventClipping)
    }

    private fun readGain(file: Uri): ReplayGainInfo = runCatching {
        requireNotNull(app.contentResolver.openFileDescriptor(file, "r")).use { descriptor ->
            val stat = Os.fstat(descriptor.fileDescriptor)
            loudness.get("$file|${stat.st_mtime}|${stat.st_size}") {
                FileInputStream(descriptor.fileDescriptor).channel.use { ReplayGainReader.read(FileAudioBytes(it)) }
            }
        }
    }.getOrDefault(ReplayGainInfo())

    override fun onIsPlayingChanged(isPlaying: Boolean) {
        // Taking over from the incoming player loads for a moment. That is not a pause.
        if (!isPlaying && handingOver && player.playWhenReady && player.playbackState == Player.STATE_BUFFERING &&
            player.playbackSuppressionReason == Player.PLAYBACK_SUPPRESSION_REASON_NONE) return
        playing.value = isPlaying
        if (isPlaying) {
            refreshRoute()
            app.playback.audioEffects.retryIfRefused()
            scope.launch {
                val config = withContext(Dispatchers.IO) { FloatingLyricsConfig.load(app.repository.db) }
                if (!closed && player.isPlaying && config.enabled) FloatingLyricsPermission.syncService(app, config)
            }
        } else releaseIncoming()
    }

    // Handover temporarily buffers the main player while the overlap player is audible.
    // A pause, call or error then need not produce another onIsPlayingChanged(false).
    override fun onEvents(player: Player, events: Player.Events) {
        if (closed || !handingOver) return
        if (!keepPlaybackService(player.playWhenReady, player.mediaItemCount, player.playbackState) ||
            player.playbackSuppressionReason != Player.PLAYBACK_SUPPRESSION_REASON_NONE
        ) {
            playing.value = false
            releaseIncoming()
        }
    }

    override fun onPositionDiscontinuity(oldPosition: Player.PositionInfo, newPosition: Player.PositionInfo, reason: Int) {
        if (reason != Player.DISCONTINUITY_REASON_SEEK || incoming == null) return
        // The seek issued inside a transition can itself be dispatched after seekTo returns.
        if (handingOver && handoverSeekMs == newPosition.positionMs) handoverSeekMs = null else releaseIncoming()
    }

    override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
        val next = incoming
        if (reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO && next != null && next.isPlaying &&
            next.currentMediaItem?.mediaId == mediaItem?.mediaId) takeOver(next) else releaseIncoming()
        app.playback.streamInfo.value = null
        item.value = mediaItem
    }

    override fun onTracksChanged(tracks: Tracks) {
        val id = player.currentMediaItem?.mediaId ?: return
        for (group in tracks.groups) {
            if (group.type != C.TRACK_TYPE_AUDIO) continue
            for (i in 0 until group.length) {
                if (!group.isTrackSelected(i)) continue
                val format = group.getTrackFormat(i)
                val info = RealAudioProbe.probeHeaderBytes(
                    headerBytes = byteArrayOf(), extractorMime = format.sampleMimeType.orEmpty(),
                    extractorBitrateKbps = format.bitrate.coerceAtLeast(0) / 1000,
                    extractorSampleRateHz = format.sampleRate.coerceAtLeast(0),
                    extractorChannelCount = format.channelCount.coerceAtLeast(0),
                    decoderAvailable = group.isTrackSupported(i),
                )
                app.playback.streamInfo.value = id to info.copy(summaryNote = "来自 Media3 当前选中的音轨")
                return
            }
        }
    }

    // Only local, finite items are eligible. Keep Media3's native gapless path for albums.
    private fun mix(config: AdvancedPlaybackConfig): Long {
        val nextIndex = player.nextMediaItemIndex
        val current = player.currentMediaItem
        val next = if (nextIndex >= 0) player.getMediaItemAt(nextIndex) else null
        val remain = player.duration - player.currentPosition
        val window = config.crossfadeDurationMs.toLong()
        val playback = app.playback
        if (handingOver) return 60L
        if (!player.isPlaying || next == null || current == null || current.mediaId == next.mediaId ||
            player.repeatMode == Player.REPEAT_MODE_ONE || playback.sleepTimerState.value.active ||
            playback.isFading() || player.duration < window * 2 ||
            remain > window + 1000 || remain <= 0 || !playback.hasLocalFile(current) || !playback.hasLocalFile(next) ||
            (config.albumGaplessEnabled && !current.mediaMetadata.albumTitle.isNullOrBlank() &&
                current.mediaMetadata.albumTitle == next.mediaMetadata.albumTitle &&
                current.mediaMetadata.artist == next.mediaMetadata.artist)
        ) {
            releaseIncoming()
            return 300L
        }
        if (incoming?.currentMediaItem?.mediaId != next.mediaId) {
            releaseIncoming()
            val own = ChannelBalanceAudioProcessor()
            own.setBalance(balance)
            profile?.let { p -> scope.launch { own.setReplayGain(gainOf(next, p)) } }
            incomingProcessor = own
            incoming = newPlayer(own).apply {
                // One session, so the equalizer covers both.
                audioSessionId = player.audioSessionId
                setAudioAttributes(player.audioAttributes, false)
                setHandleAudioBecomingNoisy(true)
                volume = 0f
                setMediaItem(next)
                prepare()
            }
        }
        val preview = incoming ?: return 100L
        if (remain > window || preview.playbackState != Player.STATE_READY || preview.duration < 2 * window) return 60L
        if (originalVolume == null) originalVolume = player.volume
        val base = originalVolume ?: 1f
        val fraction = 1f - (remain.toFloat() / window).coerceIn(0f, 1f)
        preview.playbackParameters = player.playbackParameters
        if (!preview.playWhenReady) preview.play()
        val (outgoing, coming) = crossfadeVolumes(fraction)
        preview.volume = coming * base
        player.volume = outgoing * base
        return 40L
    }

    /**
     * The player has reached the song that [next] is already playing. It catches up in silence, then the two swap
     * volumes, so nothing is heard of the jump.
     */
    private fun takeOver(next: ExoPlayer) {
        val base = originalVolume ?: player.volume
        player.volume = 0f
        next.volume = base
        handover?.cancel()
        handingOver = true
        handover = scope.launch {
            var lead = HANDOVER_LEAD_MS
            for (attempt in 1..HANDOVER_TRIES) {
                val target = (next.currentPosition + lead).coerceAtLeast(0L)
                handoverSeekMs = target
                player.seekTo(target)
                val ready = withTimeoutOrNull(HANDOVER_WAIT_MS) {
                    while (player.playbackState != Player.STATE_READY) delay(5L)
                }
                if (ready == null || !next.isPlaying) break
                val ahead = player.currentPosition - next.currentPosition
                if (abs(ahead) <= HANDOVER_TOLERANCE_MS) break
                lead -= ahead
            }
            for (step in 1..HANDOVER_STEPS) {
                val part = step.toFloat() / HANDOVER_STEPS
                player.volume = base * part
                next.volume = base * (1f - part)
                delay(HANDOVER_STEP_MS)
            }
            releaseIncoming()
        }
    }

    private fun releaseIncoming() {
        handingOver = false
        handoverSeekMs = null
        handover?.cancel()
        handover = null
        incomingProcessor = null
        val old = incoming ?: return
        incoming = null
        old.release()
        // A pause fade or the sleep timer has the volume in hand.
        originalVolume?.let { if (!app.playback.sleepTimer.isFadingOut() && !app.playback.isFading()) player.volume = it }
        originalVolume = null
    }

    fun close() {
        if (closed) return
        closed = true
        player.removeListener(this)
        manager.unregisterAudioDeviceCallback(devices)
        releaseIncoming()
    }

    private companion object {
        const val HANDOVER_LEAD_MS = 200L
        const val HANDOVER_WAIT_MS = 1_500L
        const val HANDOVER_TOLERANCE_MS = 40L
        const val HANDOVER_TRIES = 3
        const val HANDOVER_STEPS = 6
        const val HANDOVER_STEP_MS = 10L
    }
}
