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
    BLUETOOTH_A2DP_DISCONNECTED,
}

internal class HeadsetDisconnectPolicy(
    private val isPlaying: () -> Boolean,
    private val onForcePause: () -> Unit,
) {
    fun handleAudioRouteEvent(event: AudioRouteEvent) {
        when (event) {
            AudioRouteEvent.BECOMING_NOISY,
            AudioRouteEvent.WIRED_HEADSET_UNPLUGGED,
            AudioRouteEvent.BLUETOOTH_A2DP_DISCONNECTED -> {
                if (isPlaying()) onForcePause()
            }
        }
    }
}

/**
 * Monitors wired headset plug/unplug, AUDIO_BECOMING_NOISY, and Bluetooth A2DP
 * connection state changes. Safely tolerates missing Bluetooth permissions.
 *
 * Policy: always pauses immediately when headphones are unplugged or Bluetooth disconnects,
 * and never resumes by itself on reconnect.
 */
class BluetoothHeadsetMonitor(
    private val context: Context,
    isPlaying: () -> Boolean,
    onForcePause: () -> Unit,
) {
    private var registered = false
    private val policy = HeadsetDisconnectPolicy(
        isPlaying = isPlaying,
        onForcePause = onForcePause,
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
                            else -> null
                        }
                    }
                    BluetoothA2dp.ACTION_CONNECTION_STATE_CHANGED -> {
                        val state = intent.getIntExtra(BluetoothProfile.EXTRA_STATE, -1)
                        when (state) {
                            BluetoothProfile.STATE_DISCONNECTED,
                            BluetoothProfile.STATE_DISCONNECTING -> AudioRouteEvent.BLUETOOTH_A2DP_DISCONNECTED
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
                ContextCompat.RECEIVER_NOT_EXPORTED,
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
                    ContextCompat.RECEIVER_NOT_EXPORTED,
                )
                registered = true
            }
        }
    }

    fun unregister() {
        if (!registered) return
        runCatching { context.unregisterReceiver(receiver) }
        registered = false
    }

    internal fun handleAudioRouteEvent(event: AudioRouteEvent) {
        policy.handleAudioRouteEvent(event)
    }
}
