package com.markio520.cloudymusic.playback

import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import android.media.AudioManager
import android.net.Uri
import android.os.Build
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
import java.io.File

/** The headphones or Bluetooth output among [types], or the speaker when there is none. */
internal fun audioOutputOf(types: List<Int>): AudioOutputDeviceType = when {
    types.any { it == AudioDeviceInfo.TYPE_BLUETOOTH_A2DP || it == AudioDeviceInfo.TYPE_BLE_HEADSET ||
        it == AudioDeviceInfo.TYPE_BLE_SPEAKER || it == AudioDeviceInfo.TYPE_HEARING_AID } -> AudioOutputDeviceType.BLUETOOTH
    types.any { it == AudioDeviceInfo.TYPE_WIRED_HEADPHONES || it == AudioDeviceInfo.TYPE_WIRED_HEADSET ||
        it == AudioDeviceInfo.TYPE_USB_HEADSET || it == AudioDeviceInfo.TYPE_USB_DEVICE } -> AudioOutputDeviceType.WIRED_HEADSET
    else -> AudioOutputDeviceType.SPEAKER
}

/** Binds the live decoder, audio route and local overlap player to the service lifecycle. */
@UnstableApi
internal class PlaybackAudioBridge(
    private val app: CloudyApp,
    private val scope: CoroutineScope,
    private val player: ExoPlayer,
    private val processor: ChannelBalanceAudioProcessor,
) : Player.Listener {
    private val manager = app.getSystemService(AudioManager::class.java)
    private val uri = MutableStateFlow<Uri?>(null)
    private val playing = MutableStateFlow(false)
    private var incoming: ExoPlayer? = null
    private var originalVolume: Float? = null
    private val devices = object : AudioDeviceCallback() {
        override fun onAudioDevicesAdded(added: Array<out AudioDeviceInfo>) = refreshRoute()
        override fun onAudioDevicesRemoved(removed: Array<out AudioDeviceInfo>) {
            // Nothing plays while waiting for the network, so the system does not announce the unplugging itself.
            // The song must not come back through the speaker.
            if (audioOutputOf(removed.map { it.type }) != AudioOutputDeviceType.SPEAKER) app.playback.cancelNetworkWait()
            refreshRoute()
        }
    }

    fun start() {
        player.addListener(this)
        manager.registerAudioDeviceCallback(devices, null)
        scope.launch {
            val pro = withContext(Dispatchers.IO) { app.proAudio }
            refreshRoute()
            val profile = combine(pro.activeDeviceType, pro.deviceProfiles) { device, _ -> pro.getDeviceProfile(device) }
            profile.combine(uri) { p, source -> p to source }.distinctUntilChanged().collectLatest { (p, source) ->
                if (p.replayGainMode == ReplayGainMode.OFF || source == null) {
                    processor.setReplayGain(1f)
                } else {
                    val tags = withContext(Dispatchers.IO) { readGain(source) }
                    processor.setReplayGain(ReplayGainEngine.computeLinearGain(tags, p.replayGainMode, p.preampDb, p.preventClipping))
                }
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
        val types = runCatching {
            if (Build.VERSION.SDK_INT >= 33) {
                val media = android.media.AudioAttributes.Builder().setUsage(android.media.AudioAttributes.USAGE_MEDIA).build()
                manager.getAudioDevicesForAttributes(media).map { it.type }
            } else emptyList()
        }.getOrDefault(emptyList()).ifEmpty { manager.getDevices(AudioManager.GET_DEVICES_OUTPUTS).map { it.type } }
        val device = audioOutputOf(types)
        scope.launch(Dispatchers.IO) { app.proAudio.setActiveDevice(device) }
    }

    private fun readGain(source: Uri): ReplayGainInfo = runCatching {
        val input = when (source.scheme) {
            "content" -> app.contentResolver.openInputStream(source)
            "file" -> File(requireNotNull(source.path)).inputStream()
            else -> null
        } ?: return ReplayGainInfo()
        input.use {
            val bytes = ByteArray(256 * 1024)
            var offset = 0
            while (offset < bytes.size) {
                val n = it.read(bytes, offset, bytes.size - offset)
                if (n <= 0) break
                offset += n
            }
            ReplayGainEngine.parseReplayGainFromBytes(bytes.copyOf(offset))
        }
    }.getOrDefault(ReplayGainInfo())

    override fun onIsPlayingChanged(isPlaying: Boolean) {
        playing.value = isPlaying
        if (isPlaying) {
            refreshRoute()
            scope.launch {
                val config = withContext(Dispatchers.IO) { FloatingLyricsConfig.load(app.repository.db) }
                if (config.enabled) FloatingLyricsPermission.syncService(app, config)
            }
        } else releaseIncoming()
    }

    override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
        val next = incoming
        val played = if (reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO && next != null &&
            next.currentMediaItem?.mediaId == mediaItem?.mediaId) next.currentPosition else 0L
        releaseIncoming()
        if (played > 0) player.seekTo(played)
        app.playback.streamInfo.value = null
        uri.value = mediaItem?.localConfiguration?.uri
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
        if (!player.isPlaying || next == null || current == null || current.mediaId == next.mediaId ||
            player.repeatMode == Player.REPEAT_MODE_ONE || playback.sleepTimerState.value.active ||
            playback.isFading() || player.duration < window * 2 ||
            remain > window + 1000 || remain <= 0 || !isLocal(current) || !isLocal(next) ||
            (config.albumGaplessEnabled && !current.mediaMetadata.albumTitle.isNullOrBlank() &&
                current.mediaMetadata.albumTitle == next.mediaMetadata.albumTitle &&
                current.mediaMetadata.artist == next.mediaMetadata.artist)
        ) {
            releaseIncoming()
            return 300L
        }
        if (incoming?.currentMediaItem?.mediaId != next.mediaId) {
            releaseIncoming()
            incoming = ExoPlayer.Builder(app).build().apply {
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
        preview.volume = fraction * base
        player.volume = (1f - fraction) * base
        return 40L
    }

    private fun isLocal(item: MediaItem): Boolean = when (item.localConfiguration?.uri?.scheme) {
        "file", "content" -> true
        else -> false
    }

    private fun releaseIncoming() {
        val old = incoming ?: return
        incoming = null
        old.release()
        originalVolume?.let { if (!app.playback.sleepTimer.isFadingOut()) player.volume = it }
        originalVolume = null
    }

    fun close() {
        player.removeListener(this)
        manager.unregisterAudioDeviceCallback(devices)
        releaseIncoming()
    }
}
