package com.markio520.cloudymusic.playback

import android.media.audiofx.AudioEffect
import android.media.audiofx.BassBoost
import android.media.audiofx.Equalizer

/** The effects of one audio session. Tests stand in for the hardware here. */
internal interface AudioEffectUnits {
    /** Throws [UnsupportedOperationException] when this device has none, anything else when it may work later. */
    fun equalizer(session: Int, onControl: (Boolean) -> Unit): EqualizerUnit

    /** Null without adjustable bass on this device. */
    fun bassBoost(session: Int): BassBoostUnit?
}

internal interface EqualizerUnit {
    val minMb: Int
    val maxMb: Int
    val centerFreqsHz: List<Int>
    var enabled: Boolean
    fun setLevel(band: Int, levelMb: Int)
    fun release()
}

internal interface BassBoostUnit {
    var enabled: Boolean
    fun setStrength(strength: Int)
    fun release()
}

/** Hands the effect to [use] and frees it again when that fails. A lost reference would keep the slot taken. */
private inline fun <E : AudioEffect, R> E.keepIf(use: (E) -> R): R = try {
    use(this)
} catch (e: Exception) {
    release()
    throw e
}

internal object DeviceEffectUnits : AudioEffectUnits {
    override fun equalizer(session: Int, onControl: (Boolean) -> Unit): EqualizerUnit = Equalizer(0, session).keepIf { eq ->
        val count = eq.numberOfBands.toInt()
        if (count <= 0) throw UnsupportedOperationException("No equalizer bands")
        val range = eq.bandLevelRange
        val freqs = List(count) { (eq.getCenterFreq(it.toShort()) / 1000).coerceAtLeast(1) }
        eq.setControlStatusListener { _, granted -> onControl(granted) }
        object : EqualizerUnit {
            override val minMb = range?.getOrNull(0)?.toInt() ?: DEFAULT_MIN_BAND_MB
            override val maxMb = range?.getOrNull(1)?.toInt() ?: DEFAULT_MAX_BAND_MB
            override val centerFreqsHz = freqs
            override var enabled: Boolean
                get() = eq.enabled
                set(value) { eq.enabled = value }
            override fun setLevel(band: Int, levelMb: Int) = eq.setBandLevel(band.toShort(), levelMb.toShort())
            override fun release() = eq.release()
        }
    }

    override fun bassBoost(session: Int): BassBoostUnit? = BassBoost(0, session).keepIf { bass ->
        if (!bass.strengthSupported) {
            bass.release()
            return@keepIf null
        }
        object : BassBoostUnit {
            override var enabled: Boolean
                get() = bass.enabled
                set(value) { bass.enabled = value }
            override fun setStrength(strength: Int) = bass.setStrength(strength.toShort())
            override fun release() = bass.release()
        }
    }
}
