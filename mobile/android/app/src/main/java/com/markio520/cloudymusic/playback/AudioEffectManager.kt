package com.markio520.cloudymusic.playback

import android.media.audiofx.BassBoost
import android.media.audiofx.Equalizer
import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor
import androidx.media3.common.audio.AudioProcessor.AudioFormat
import androidx.media3.common.audio.BaseAudioProcessor
import androidx.media3.common.util.UnstableApi
import java.nio.ByteBuffer
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

enum class AudioEffectPreset(val label: String, val gainsMb: List<Int>) {
    FLAT("平直", listOf(0, 0, 0, 0, 0)),
    POP("流行", listOf(-100, 200, 350, 150, -100)),
    ROCK("摇滚", listOf(350, 200, -100, 250, 400)),
    VOCAL("人声", listOf(-200, 100, 350, 300, 100)),
    CLASSICAL("古典", listOf(300, 150, -100, 150, 250)),
    BASS("低音", listOf(500, 350, 50, 0, 0)),
    ELECTRONIC("电子", listOf(400, 200, -150, 200, 400)),
    JAZZ("爵士", listOf(200, 100, -100, 150, 250)),
    CUSTOM("自定义", emptyList()),
    ;

    companion object {
        fun fromStorage(raw: String): AudioEffectPreset =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: FLAT
    }
}

data class EqualizerBand(
    val index: Int,
    val centerFreqHz: Int,
    val levelMb: Int,
    val minLevelMb: Int = DEFAULT_MIN_BAND_MB,
    val maxLevelMb: Int = DEFAULT_MAX_BAND_MB,
) {
    val freqLabel: String
        get() = if (centerFreqHz >= 1000) {
            val khz = centerFreqHz / 1000f
            if (khz % 1f == 0f) "${khz.toInt()}kHz" else "%.1fkHz".format(khz)
        } else {
            "${centerFreqHz}Hz"
        }
}

data class AudioEffectState(
    val supported: Boolean = false,
    val bassBoostSupported: Boolean = false,
    val balanceSupported: Boolean = true,
    val unsupportedReason: String? = null,
    val enabled: Boolean = false,
    val preset: AudioEffectPreset = AudioEffectPreset.FLAT,
    val bands: List<EqualizerBand> = defaultEqualizerBands(),
    val minBandLevelMb: Int = DEFAULT_MIN_BAND_MB,
    val maxBandLevelMb: Int = DEFAULT_MAX_BAND_MB,
    val bassBoostStrength: Int = 0,
    val channelBalance: Float = 0f,
    val audioSessionId: Int = 0,
)

/**
 * Manages native Android [Equalizer], [BassBoost], and stereo channel balance,
 * persisting user settings into kv_state without modifying SQLite schema.
 */
class AudioEffectManager(
    private val getState: (key: String, default: String) -> String,
    private val putState: (key: String, value: String) -> Unit,
    scope: CoroutineScope? = null,
    ioDispatcher: CoroutineDispatcher = Dispatchers.IO,
) {
    // As saved, with the band count of this device's equalizer. The state shows five bands until one is attached.
    private var savedLevels: List<Int> = if (scope == null) readSavedLevels() else emptyList()
    private val _state = MutableStateFlow(if (scope == null) loadInitialState() else AudioEffectState())
    val state: StateFlow<AudioEffectState> = _state.asStateFlow()

    @Volatile
    private var userModified = false
    private var equalizer: Equalizer? = null
    private var bassBoost: BassBoost? = null
    private var balanceSink: ((Float) -> Unit)? = null

    init {
        if (scope != null) {
            scope.launch {
                val (loaded, levels) = withContext(ioDispatcher) { loadInitialState() to readSavedLevels() }
                if (!userModified) {
                    savedLevels = levels
                    _state.update { current ->
                        val bands = if (current.audioSessionId > 0 && current.supported) {
                            val mapped = resolveBandLevelsForHardware(
                                state = loaded,
                                bandCount = current.bands.size,
                                minMb = current.minBandLevelMb,
                                maxMb = current.maxBandLevelMb,
                            )
                            current.bands.mapIndexed { idx, band -> band.copy(levelMb = mapped[idx]) }
                        } else {
                            loaded.bands
                        }
                        current.copy(
                            enabled = loaded.enabled,
                            preset = loaded.preset,
                            bands = bands,
                            bassBoostStrength = loaded.bassBoostStrength,
                            channelBalance = loaded.channelBalance,
                        )
                    }
                    applyCurrentSettingsToHardware()
                    applyBalanceToSink()
                }
            }
        }
    }

    fun bindChannelBalanceSink(sink: ((Float) -> Unit)?) {
        balanceSink = sink
        applyBalanceToSink()
    }

    fun updateBalanceSupported(supported: Boolean) {
        _state.update { it.copy(balanceSupported = supported) }
    }

    fun attachToAudioSession(audioSessionId: Int) {
        if (audioSessionId <= 0) {
            _state.update { it.copy(audioSessionId = 0) }
            return
        }
        if (audioSessionId == _state.value.audioSessionId && (equalizer != null || !_state.value.supported)) {
            applyCurrentSettingsToHardware()
            return
        }
        releaseHardware()

        var eqSupported = false
        var bassSupported = false
        var reason: String? = null
        var minMb = DEFAULT_MIN_BAND_MB
        var maxMb = DEFAULT_MAX_BAND_MB
        var hardwareBands: List<EqualizerBand> = _state.value.bands

        val eqResult = runCatching {
            val eq = Equalizer(0, audioSessionId)
            val range = eq.bandLevelRange
            if (range != null && range.size >= 2) {
                minMb = range[0].toInt()
                maxMb = range[1].toInt()
            }
            val count = eq.numberOfBands.toInt().coerceAtLeast(0)
            if (count <= 0) {
                eq.release()
                throw UnsupportedOperationException("No equalizer bands available")
            }
            val current = _state.value
            val desiredLevels = resolveBandLevelsForHardware(current, count, minMb, maxMb)
            hardwareBands = List(count) { idx ->
                val centerHz = (eq.getCenterFreq(idx.toShort()) / 1000).coerceAtLeast(1)
                EqualizerBand(
                    index = idx,
                    centerFreqHz = centerHz,
                    levelMb = desiredLevels[idx],
                    minLevelMb = minMb,
                    maxLevelMb = maxMb,
                )
            }
            equalizer = eq
            eqSupported = true
        }
        if (eqResult.isFailure) {
            reason = "当前设备音频驱动不支持原生均衡器"
        }

        runCatching {
            val bb = BassBoost(0, audioSessionId)
            if (bb.strengthSupported) {
                bassBoost = bb
                bassSupported = true
            } else {
                bb.release()
            }
        }

        _state.update {
            it.copy(
                supported = eqSupported,
                bassBoostSupported = bassSupported,
                unsupportedReason = reason,
                bands = hardwareBands,
                minBandLevelMb = minMb,
                maxBandLevelMb = maxMb,
                audioSessionId = audioSessionId,
            )
        }
        applyCurrentSettingsToHardware()
    }

    fun setEnabled(enabled: Boolean) {
        userModified = true
        _state.update { it.copy(enabled = enabled) }
        putState(KEY_FX_ENABLED, enabled.toString())
        applyCurrentSettingsToHardware()
        applyBalanceToSink()
    }

    fun selectPreset(preset: AudioEffectPreset) {
        userModified = true
        val current = _state.value
        val updatedBands = if (preset == AudioEffectPreset.CUSTOM) {
            current.bands
        } else {
            val mapped = mapPresetGainsToBandCount(
                gainsMb = preset.gainsMb,
                bandCount = current.bands.size,
                minMb = current.minBandLevelMb,
                maxMb = current.maxBandLevelMb,
            )
            current.bands.mapIndexed { idx, band -> band.copy(levelMb = mapped[idx]) }
        }
        _state.update { it.copy(preset = preset, bands = updatedBands) }
        putState(KEY_FX_PRESET, preset.name)
        persistBandLevels(updatedBands)
        applyCurrentSettingsToHardware()
    }

    fun setBandLevel(bandIndex: Int, levelMb: Int) {
        userModified = true
        val current = _state.value
        if (bandIndex !in current.bands.indices) return
        val clamped = clampBandLevel(levelMb, current.minBandLevelMb, current.maxBandLevelMb)
        val updatedBands = current.bands.mapIndexed { idx, band ->
            if (idx == bandIndex) band.copy(levelMb = clamped) else band
        }
        _state.update {
            it.copy(
                preset = AudioEffectPreset.CUSTOM,
                bands = updatedBands,
            )
        }
        putState(KEY_FX_PRESET, AudioEffectPreset.CUSTOM.name)
        persistBandLevels(updatedBands)
        applyCurrentSettingsToHardware()
    }

    fun setBassBoostStrength(strength: Int) {
        userModified = true
        val clamped = clampBassBoost(strength)
        _state.update { it.copy(bassBoostStrength = clamped) }
        putState(KEY_FX_BASS_STRENGTH, clamped.toString())
        applyCurrentSettingsToHardware()
    }

    fun setChannelBalance(balance: Float) {
        userModified = true
        val clamped = clampChannelBalance(balance)
        _state.update { it.copy(channelBalance = clamped) }
        putState(KEY_FX_BALANCE, clamped.toString())
        applyBalanceToSink()
    }

    fun resetToDefault() {
        userModified = true
        val current = _state.value
        val flatBands = current.bands.map { it.copy(levelMb = 0) }
        _state.update {
            it.copy(
                enabled = false,
                preset = AudioEffectPreset.FLAT,
                bands = flatBands,
                bassBoostStrength = 0,
                channelBalance = 0f,
            )
        }
        putState(KEY_FX_ENABLED, "false")
        putState(KEY_FX_PRESET, AudioEffectPreset.FLAT.name)
        persistBandLevels(flatBands)
        putState(KEY_FX_BASS_STRENGTH, "0")
        putState(KEY_FX_BALANCE, "0.0")
        applyCurrentSettingsToHardware()
        applyBalanceToSink()
    }

    fun release() {
        releaseHardware()
        balanceSink = null
        _state.update { it.copy(audioSessionId = 0) }
    }

    private fun releaseHardware() {
        runCatching { equalizer?.release() }
        equalizer = null
        runCatching { bassBoost?.release() }
        bassBoost = null
    }

    private fun applyCurrentSettingsToHardware() {
        val st = _state.value
        equalizer?.let { eq ->
            runCatching {
                eq.enabled = st.enabled
                val bandCount = eq.numberOfBands.toInt()
                st.bands.forEachIndexed { idx, band ->
                    if (idx < bandCount) {
                        val clamped = clampBandLevel(band.levelMb, st.minBandLevelMb, st.maxBandLevelMb)
                        eq.setBandLevel(idx.toShort(), clamped.toShort())
                    }
                }
            }
        }
        bassBoost?.let { bb ->
            runCatching {
                bb.enabled = st.enabled && st.bassBoostStrength > 0
                bb.setStrength(clampBassBoost(st.bassBoostStrength).toShort())
            }
        }
    }

    private fun applyBalanceToSink() {
        val st = _state.value
        val effective = if (st.enabled) st.channelBalance else 0f
        balanceSink?.invoke(effective)
    }

    private fun loadInitialState(): AudioEffectState {
        val enabled = getState(KEY_FX_ENABLED, "false") == "true"
        val preset = AudioEffectPreset.fromStorage(getState(KEY_FX_PRESET, AudioEffectPreset.FLAT.name))
        val bass = clampBassBoost(getState(KEY_FX_BASS_STRENGTH, "0").toIntOrNull() ?: 0)
        val balance = clampChannelBalance(getState(KEY_FX_BALANCE, "0.0").toFloatOrNull() ?: 0f)
        val savedLevels = readSavedLevels()
        val baseBands = defaultEqualizerBands()
        val bands = when {
            preset != AudioEffectPreset.CUSTOM && savedLevels.isEmpty() -> {
                val mapped = mapPresetGainsToBandCount(preset.gainsMb, baseBands.size, DEFAULT_MIN_BAND_MB, DEFAULT_MAX_BAND_MB)
                baseBands.mapIndexed { idx, b -> b.copy(levelMb = mapped[idx]) }
            }
            savedLevels.isNotEmpty() -> {
                val mapped = mapPresetGainsToBandCount(savedLevels, baseBands.size, DEFAULT_MIN_BAND_MB, DEFAULT_MAX_BAND_MB)
                baseBands.mapIndexed { idx, b -> b.copy(levelMb = mapped[idx]) }
            }
            else -> baseBands
        }
        return AudioEffectState(
            enabled = enabled,
            preset = preset,
            bands = bands,
            bassBoostStrength = bass,
            channelBalance = balance,
        )
    }

    private fun readSavedLevels() = parseBandLevels(getState(KEY_FX_BAND_LEVELS, ""))

    internal fun resolveBandLevelsForHardware(
        state: AudioEffectState,
        bandCount: Int,
        minMb: Int,
        maxMb: Int,
    ): List<Int> {
        val source = if (savedLevels.isNotEmpty()) {
            savedLevels
        } else if (state.preset == AudioEffectPreset.CUSTOM || state.bands.isNotEmpty()) {
            state.bands.map { it.levelMb }
        } else {
            state.preset.gainsMb
        }
        return mapPresetGainsToBandCount(source, bandCount, minMb, maxMb)
    }

    private fun persistBandLevels(bands: List<EqualizerBand>) {
        savedLevels = bands.map { it.levelMb }
        putState(KEY_FX_BAND_LEVELS, bands.joinToString(",") { it.levelMb.toString() })
    }

    companion object {
        const val KEY_FX_ENABLED = "fx_enabled"
        const val KEY_FX_PRESET = "fx_preset"
        const val KEY_FX_BAND_LEVELS = "fx_band_levels"
        const val KEY_FX_BASS_STRENGTH = "fx_bass_strength"
        const val KEY_FX_BALANCE = "fx_balance"
    }
}

/**
 * Lightweight stereo PCM-16 / PCM-Float channel balance processor for ExoPlayer.
 * Passes through untouched when balance == 0f or audio is not 2-channel 16-bit/float PCM.
 */
@UnstableApi
internal class ChannelBalanceAudioProcessor(
    private val onSupportChanged: ((Boolean) -> Unit)? = null,
) : BaseAudioProcessor() {

    @Volatile
    private var balance: Float = 0f

    @Volatile private var targetGain = 1f
    private var currentGain = 1f

    fun setReplayGain(gain: Float) {
        targetGain = if (gain.isFinite()) gain.coerceIn(0.05f, 2f) else 1f
    }

    fun setBalance(value: Float) {
        balance = clampChannelBalance(value)
    }

    override fun onConfigure(inputAudioFormat: AudioFormat): AudioFormat {
        val supported = inputAudioFormat.channelCount in 1..2 &&
            (inputAudioFormat.encoding == C.ENCODING_PCM_16BIT || inputAudioFormat.encoding == C.ENCODING_PCM_FLOAT)
        onSupportChanged?.invoke(supported && inputAudioFormat.channelCount == 2)
        if (!supported) {
            return AudioFormat.NOT_SET
        }
        return inputAudioFormat
    }

    override fun queueInput(inputBuffer: ByteBuffer) {
        val remaining = inputBuffer.remaining()
        if (remaining == 0) return
        val stereo = inputAudioFormat.channelCount == 2
        val currentBalance = if (stereo) balance else 0f
        val gain = targetGain
        val out = replaceOutputBuffer(remaining)
        if (currentBalance == 0f && gain == 1f && currentGain == 1f) {
            out.put(inputBuffer)
            out.flip()
            return
        }
        val (leftGain, rightGain) = channelGainsForBalance(currentBalance)
        val isFloat = inputAudioFormat.encoding == C.ENCODING_PCM_FLOAT
        val frames = remaining / inputAudioFormat.bytesPerFrame
        // Ramp changes over ~20ms independently of player volume (sleep timer and pause fades).
        val ramp = 1f / (inputAudioFormat.sampleRate / 50).coerceAtLeast(1)
        repeat(frames) {
            currentGain += (gain - currentGain).coerceIn(-ramp, ramp)
            if (isFloat) {
                out.putFloat((inputBuffer.float * leftGain * currentGain).coerceIn(-1f, 1f))
                if (stereo) out.putFloat((inputBuffer.float * rightGain * currentGain).coerceIn(-1f, 1f))
            } else {
                out.putShort(scalePcm16(inputBuffer.short, leftGain * currentGain))
                if (stereo) out.putShort(scalePcm16(inputBuffer.short, rightGain * currentGain))
            }
        }
        if (inputBuffer.hasRemaining()) {
            out.put(inputBuffer)
        }
        out.flip()
    }
}

internal fun scalePcm16(sample: Short, gain: Float): Short =
    kotlin.math.round(sample * gain).toInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt()).toShort()

internal const val DEFAULT_MIN_BAND_MB = -1500
internal const val DEFAULT_MAX_BAND_MB = 1500

internal fun defaultEqualizerBands(): List<EqualizerBand> = listOf(
    EqualizerBand(0, 60, 0),
    EqualizerBand(1, 230, 0),
    EqualizerBand(2, 910, 0),
    EqualizerBand(3, 3600, 0),
    EqualizerBand(4, 14000, 0),
)

internal fun clampBandLevel(levelMb: Int, minMb: Int, maxMb: Int): Int {
    val lo = minOf(minMb, maxMb)
    val hi = maxOf(minMb, maxMb)
    return levelMb.coerceIn(lo, hi)
}

internal fun clampBassBoost(strength: Int): Int = strength.coerceIn(0, 1000)

internal fun clampChannelBalance(balance: Float): Float =
    if (balance.isNaN()) 0f else balance.coerceIn(-1.0f, 1.0f)

internal fun channelGainsForBalance(balance: Float): Pair<Float, Float> {
    val clamped = clampChannelBalance(balance)
    return when {
        clamped < 0f -> 1.0f to (1.0f + clamped).coerceIn(0f, 1f)
        clamped > 0f -> (1.0f - clamped).coerceIn(0f, 1f) to 1.0f
        else -> 1.0f to 1.0f
    }
}

internal fun mapPresetGainsToBandCount(
    gainsMb: List<Int>,
    bandCount: Int,
    minMb: Int,
    maxMb: Int,
): List<Int> {
    if (bandCount <= 0) return emptyList()
    if (gainsMb.isEmpty()) return List(bandCount) { 0 }
    if (gainsMb.size == bandCount) {
        return gainsMb.map { clampBandLevel(it, minMb, maxMb) }
    }
    if (bandCount == 1) {
        return listOf(clampBandLevel(gainsMb.first(), minMb, maxMb))
    }
    return List(bandCount) { idx ->
        val pos = idx.toFloat() * (gainsMb.size - 1) / (bandCount - 1)
        val lo = pos.toInt().coerceIn(0, gainsMb.lastIndex)
        val hi = (lo + 1).coerceIn(0, gainsMb.lastIndex)
        val frac = pos - lo
        val interpolated = gainsMb[lo] + ((gainsMb[hi] - gainsMb[lo]) * frac).toInt()
        clampBandLevel(interpolated, minMb, maxMb)
    }
}

internal fun parseBandLevels(raw: String): List<Int> {
    if (raw.isBlank()) return emptyList()
    return raw.split(",").mapNotNull { it.trim().toIntOrNull() }
}
