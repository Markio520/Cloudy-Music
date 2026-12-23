package com.markio520.cloudymusic.playback

import android.bluetooth.BluetoothA2dp
import android.bluetooth.BluetoothProfile
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.media.AudioManager
import androidx.core.content.ContextCompat

internal enum class AudioRouteEvent {
    BECOMING_NOISY,
    WIRED_HEADSET_UNPLUGGED,
    WIRED_HEADSET_PLUGGED,
    BLUETOOTH_A2DP_DISCONNECTED,
    BLUETOOTH_A2DP_CONNECTED,
}

internal class HeadsetDisconnectPolicy(
    private val isPlaying: () -> Boolean,
    private val onForcePause: () -> Unit,
    private val onResumeAfterReconnect: () -> Unit,
    private val isResumeOnBluetoothReconnect: () -> Boolean,
) {
    private var pausedByDisconnect = false

    fun onManualPlaybackChange() {
        pausedByDisconnect = false
    }

    fun onPausedByBecomingNoisy() {
        pausedByDisconnect = true
    }

    fun reset() {
        pausedByDisconnect = false
    }

    fun handleAudioRouteEvent(event: AudioRouteEvent) {
        when (event) {
            AudioRouteEvent.BECOMING_NOISY,
            AudioRouteEvent.WIRED_HEADSET_UNPLUGGED,
            AudioRouteEvent.BLUETOOTH_A2DP_DISCONNECTED -> {
                if (isPlaying()) {
                    pausedByDisconnect = true
                    onForcePause()
                }
            }
            AudioRouteEvent.BLUETOOTH_A2DP_CONNECTED,
            AudioRouteEvent.WIRED_HEADSET_PLUGGED -> {
                if (pausedByDisconnect && isResumeOnBluetoothReconnect()) {
                    pausedByDisconnect = false
                    onResumeAfterReconnect()
                }
            }
        }
    }
}

/**
 * Monitors wired headset plug/unplug, AUDIO_BECOMING_NOISY, and Bluetooth A2DP
 * connection state changes. Safely tolerates missing Bluetooth permissions.
 *
 * Policy:
 * - Always pauses immediately when headphones are unplugged or Bluetooth disconnects.
 * - Never auto-resumes to device speakers.
 * - Only auto-resumes on Bluetooth/headset reconnect if explicitly opted-in by user preference
 *   AND playback was previously paused by a disconnect event.
 */
class BluetoothHeadsetMonitor(
    private val context: Context,
    isPlaying: () -> Boolean,
    onForcePause: () -> Unit,
    onResumeAfterReconnect: () -> Unit,
    isResumeOnBluetoothReconnect: () -> Boolean,
) {
    private var registered = false
    private val policy = HeadsetDisconnectPolicy(
        isPlaying = isPlaying,
        onForcePause = onForcePause,
        onResumeAfterReconnect = onResumeAfterReconnect,
        isResumeOnBluetoothReconnect = isResumeOnBluetoothReconnect,
    )

    private val receiver = object : BroadcastReceiver() {
        override fun onReceive(ctx: Context?, intent: Intent?) {
            val action = intent?.action ?: return
            val event = runCatching {
                when (action) {
                    AudioManager.ACTION_AUDIO_BECOMING_NOISY -> AudioRouteEvent.BECOMING_NOISY
                    Intent.ACTION_HEADSET_PLUG -> {
                        val state = intent.getIntExtra("state", -1)
                        when (state) {
                            0 -> AudioRouteEvent.WIRED_HEADSET_UNPLUGGED
                            1 -> AudioRouteEvent.WIRED_HEADSET_PLUGGED
                            else -> null
                        }
                    }
                    BluetoothA2dp.ACTION_CONNECTION_STATE_CHANGED -> {
                        val state = intent.getIntExtra(BluetoothProfile.EXTRA_STATE, -1)
                        when (state) {
                            BluetoothProfile.STATE_DISCONNECTED,
                            BluetoothProfile.STATE_DISCONNECTING -> AudioRouteEvent.BLUETOOTH_A2DP_DISCONNECTED
                            BluetoothProfile.STATE_CONNECTED -> AudioRouteEvent.BLUETOOTH_A2DP_CONNECTED
                            else -> null
                        }
                    }
                    else -> null
                }
            }.getOrNull() ?: return

            handleAudioRouteEvent(event)
        }
    }

    fun register() {
        if (registered) return
        // AUDIO_BECOMING_NOISY is handled authoritatively by ExoPlayer (setHandleAudioBecomingNoisy(true))
        // and reported back via onPlayerPausedByBecomingNoisy() to avoid receiver-order races.
        val filter = IntentFilter().apply {
            addAction(Intent.ACTION_HEADSET_PLUG)
            addAction(BluetoothA2dp.ACTION_CONNECTION_STATE_CHANGED)
        }
        runCatching {
            ContextCompat.registerReceiver(
                context,
                receiver,
                filter,
                ContextCompat.RECEIVER_EXPORTED,
            )
            registered = true
        }.onFailure {
            // Fallback without Bluetooth action if platform restricts registration without BT permission.
            val fallback = IntentFilter().apply {
                addAction(Intent.ACTION_HEADSET_PLUG)
            }
            runCatching {
                ContextCompat.registerReceiver(
                    context,
                    receiver,
                    fallback,
                    ContextCompat.RECEIVER_EXPORTED,
                )
                registered = true
            }
        }
    }

    fun unregister() {
        if (!registered) return
        runCatching { context.unregisterReceiver(receiver) }
        registered = false
        policy.reset()
    }

    /** Call when ExoPlayer pauses with PLAY_WHEN_READY_CHANGE_REASON_AUDIO_BECOMING_NOISY. */
    fun onPlayerPausedByBecomingNoisy() {
        policy.onPausedByBecomingNoisy()
    }

    /** Call when the user manually plays/pauses so stale disconnect state won't auto-resume later. */
    fun onManualPlaybackChange() {
        policy.onManualPlaybackChange()
    }

    internal fun handleAudioRouteEvent(event: AudioRouteEvent) {
        policy.handleAudioRouteEvent(event)
    }
}
