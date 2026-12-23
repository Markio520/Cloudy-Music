package com.markio520.cloudymusic.data.audio

import android.content.Context
import android.media.AudioFormat
import android.media.MediaCodecList
import android.media.MediaExtractor
import android.media.MediaFormat
import android.net.Uri
import android.os.Build
import com.markio520.cloudymusic.data.local.KeyValueStore
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.nio.charset.StandardCharsets
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.io.RandomAccessFile
import java.util.Locale
import java.util.UUID
import kotlin.math.abs
import kotlin.math.pow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import org.json.JSONArray
import org.json.JSONObject

// =============================================================================
// H01: Audio Quality Truthfulness (VerifiedAudioInfo & RealAudioProbe)
// =============================================================================

enum class VerifiedQualityTier(val badge: String, val label: String) {
    HI_RES("Hi-Res", "高解析无损"),
    LOSSLESS("SQ", "无损"),
    HIGH("HQ", "高品质"),
    STANDARD("STD", "标准"),
    UNKNOWN("未知", "未验证"),
}

/**
 * Verified audio stream metadata derived from actual file headers / container magic
 * and [MediaExtractor], strictly separated from [userPreference].
 */
data class VerifiedAudioInfo(
    val detectedCodec: String = "UNKNOWN",
    val mimeType: String = "",
    val containerFormat: String = "UNKNOWN",
    val claimedExtension: String = "",
    val extensionMismatch: Boolean = false,
    val bitrateKbps: Int = 0,
    val sampleRateHz: Int = 0,
    val bitDepth: Int = 0,
    val channelCount: Int = 0,
    val durationMs: Long = 0L,
    val fileSizeBytes: Long = 0L,
    val decoderAvailable: Boolean = true,
    val verifiedTier: VerifiedQualityTier = VerifiedQualityTier.UNKNOWN,
    val userPreference: AudioQualityPreference? = null,
    val isActualStreamVerified: Boolean = false,
    val summaryNote: String = "",
)

object RealAudioProbe {

    private val losslessCodecs = setOf("FLAC", "WAV", "ALAC", "PCM", "APE", "DSD")

    private val losslessMimes = setOf(
        "audio/flac",
        "audio/x-flac",
        "audio/wav",
        "audio/x-wav",
        "audio/raw",
        "audio/alac",
        "audio/ape",
        "audio/dsd",
    )

    /**
     * Detects actual container and codec from file header magic bytes.
     * Never relies on filename extension.
     */
    fun detectContainerAndCodecFromHeader(headerBytes: ByteArray): Pair<String, String> {
        if (headerBytes.size < 4) return "UNKNOWN" to "UNKNOWN"

        // FLAC magic: "fLaC"
        if (matchesAscii(headerBytes, 0, "fLaC")) {
            return "FLAC" to "FLAC"
        }

        // RIFF / WAVE
        if (headerBytes.size >= 12 &&
            matchesAscii(headerBytes, 0, "RIFF") &&
            matchesAscii(headerBytes, 8, "WAVE")
        ) {
            return "RIFF/WAV" to "WAV"
        }

        // OGG container: "OggS" -> Opus / Vorbis / Ogg-FLAC
        if (matchesAscii(headerBytes, 0, "OggS")) {
            return when {
                containsAscii(headerBytes, "OpusHead") -> "OGG" to "OPUS"
                containsAscii(headerBytes, "FLAC") -> "OGG" to "FLAC"
                containsAscii(headerBytes, "vorbis") -> "OGG" to "OGG"
                else -> "OGG" to "OGG"
            }
        }

        // MP4 / M4A container: bytes 4..7 == "ftyp"
        if (headerBytes.size >= 8 && matchesAscii(headerBytes, 4, "ftyp")) {
            return when {
                containsAscii(headerBytes, "alac") -> "MP4/M4A" to "ALAC"
                containsAscii(headerBytes, "fLaC") -> "MP4/M4A" to "FLAC"
                containsAscii(headerBytes, "Opus") -> "MP4/M4A" to "OPUS"
                else -> "MP4/M4A" to "AAC"
            }
        }

        // ID3v2 header (most commonly MP3; check for trailing fLaC just in case)
        if (matchesAscii(headerBytes, 0, "ID3") && headerBytes.size >= 10) {
            val tagSize = syncSafeInt(headerBytes, 6)
            val afterTag = 10 + tagSize
            if (afterTag + 4 <= headerBytes.size && matchesAscii(headerBytes, afterTag, "fLaC")) {
                return "FLAC" to "FLAC"
            }
            return "MP3/ID3" to "MP3"
        }

        // Raw MPEG audio frame sync (MP3) vs ADTS AAC sync
        val b0 = headerBytes[0].toInt() and 0xFF
        val b1 = headerBytes[1].toInt() and 0xFF
        if (b0 == 0xFF && (b1 and 0xE0) == 0xE0) {
            val layer = (b1 and 0x06) ushr 1
            return if (layer == 0) {
                "ADTS" to "AAC"
            } else {
                "MP3/MPEG" to "MP3"
            }
        }

        return "UNKNOWN" to "UNKNOWN"
    }

    /**
     * Pure JVM-testable probe combining real header magic bytes with optional MediaExtractor metadata.
     * Strictly ignores [claimedExtension] when deciding lossless / Hi-Res tier.
     */
    fun probeHeaderBytes(
        headerBytes: ByteArray,
        claimedExtension: String = "",
        extractorMime: String = "",
        extractorBitrateKbps: Int = 0,
        extractorSampleRateHz: Int = 0,
        extractorBitDepth: Int = 0,
        extractorChannelCount: Int = 0,
        durationMs: Long = 0L,
        fileSizeBytes: Long = 0L,
        decoderAvailable: Boolean = true,
        userPreference: AudioQualityPreference? = null,
    ): VerifiedAudioInfo {
        val normalizedExt = claimedExtension.trim().removePrefix(".").uppercase(Locale.ROOT)
        val (container, headerCodec) = detectContainerAndCodecFromHeader(headerBytes)
        val mimeCodec = codecFromMime(extractorMime)

        // Header magic takes precedence over MIME when header is recognized; never use extension.
        val resolvedCodec = when {
            container in setOf("RIFF/WAV", "MP4/M4A", "MP3/ID3") && mimeCodec != "UNKNOWN" -> mimeCodec
            headerCodec != "UNKNOWN" -> headerCodec
            mimeCodec != "UNKNOWN" -> mimeCodec
            else -> "UNKNOWN"
        }

        val resolvedMime = extractorMime.ifBlank { defaultMimeForCodec(resolvedCodec) }

        // Parse embedded FLAC STREAMINFO or WAV fmt chunk if extractor values are absent.
        var sampleRate = extractorSampleRateHz
        var bitDepth = extractorBitDepth
        var channels = extractorChannelCount

        if (resolvedCodec == "FLAC") {
            val flacOffset = findAsciiOffset(headerBytes, "fLaC")
            if (flacOffset >= 0) {
                parseFlacStreamInfo(headerBytes, flacOffset)?.let { info ->
                    if (sampleRate <= 0) sampleRate = info.sampleRateHz
                    if (bitDepth <= 0) bitDepth = info.bitDepth
                    if (channels <= 0) channels = info.channelCount
                }
            }
        } else if (resolvedCodec == "WAV") {
            parseWavFmtChunk(headerBytes)?.let { info ->
                if (sampleRate <= 0) sampleRate = info.sampleRateHz
                if (bitDepth <= 0) bitDepth = info.bitDepth
                if (channels <= 0) channels = info.channelCount
            }
        }

        val verified = resolvedCodec != "UNKNOWN" || extractorMime.isNotBlank()
        val mismatch = isExtensionMismatch(normalizedExt, resolvedCodec)

        val preliminary = VerifiedAudioInfo(
            detectedCodec = resolvedCodec,
            mimeType = resolvedMime,
            containerFormat = container,
            claimedExtension = normalizedExt,
            extensionMismatch = mismatch,
            bitrateKbps = extractorBitrateKbps.coerceAtLeast(0),
            sampleRateHz = sampleRate.coerceAtLeast(0),
            bitDepth = bitDepth.coerceAtLeast(0),
            channelCount = channels.coerceAtLeast(0),
            durationMs = durationMs.coerceAtLeast(0L),
            fileSizeBytes = fileSizeBytes.coerceAtLeast(0L),
            decoderAvailable = decoderAvailable,
            userPreference = userPreference,
            isActualStreamVerified = verified,
        )
        val tier = classifyVerifiedQuality(preliminary)
        val note = buildSummaryNote(preliminary.copy(verifiedTier = tier))
        return preliminary.copy(verifiedTier = tier, summaryNote = note)
    }

    /**
     * Probes an Android audio URI or local file path using real header bytes + [MediaExtractor].
     */
    fun probeUri(
        context: Context,
        uriString: String,
        userPreference: AudioQualityPreference? = null,
    ): VerifiedAudioInfo {
        val trimmed = uriString.trim()
        if (trimmed.isBlank()) {
            return VerifiedAudioInfo(
                userPreference = userPreference,
                summaryNote = "无有效音频地址",
            )
        }
        if (!trimmed.startsWith("content://") && !trimmed.startsWith("file://") && !File(trimmed).isAbsolute) {
            return VerifiedAudioInfo(userPreference = userPreference, summaryNote = "在线编码需在实际播放时读取")
        }
        val claimedExt = extractExtension(trimmed)
        var headerBytes = ByteArray(0)
        var fileSize = 0L

        runCatching {
            if (trimmed.startsWith("content://", ignoreCase = true)) {
                val uri = Uri.parse(trimmed)
                context.contentResolver.openInputStream(uri)?.use { input ->
                    headerBytes = readUpTo(input, 4096)
                }
                context.contentResolver.openAssetFileDescriptor(uri, "r")?.use { afd ->
                    if (afd.length > 0L) fileSize = afd.length
                }
            } else {
                val localPath = if (trimmed.startsWith("file://", ignoreCase = true)) {
                    Uri.parse(trimmed).path.orEmpty()
                } else {
                    trimmed
                }
                val file = File(localPath)
                if (file.exists() && file.isFile) {
                    fileSize = file.length()
                    FileInputStream(file).use { input ->
                        headerBytes = readUpTo(input, 4096)
                    }
                }
            }
        }

        var mime = ""
        var sampleRate = 0
        var bitDepth = 0
        var channels = 0
        var bitrateKbps = 0
        var durationMs = 0L
        var decoderAvailable = false

        val extractor = MediaExtractor()
        try {
            if (trimmed.startsWith("content://", ignoreCase = true)) {
                extractor.setDataSource(context, Uri.parse(trimmed), null)
            } else {
                val localPath = if (trimmed.startsWith("file://", ignoreCase = true)) {
                    Uri.parse(trimmed).path.orEmpty()
                } else {
                    trimmed
                }
                extractor.setDataSource(localPath)
            }
            for (i in 0 until extractor.trackCount) {
                val format = extractor.getTrackFormat(i)
                val trackMime = format.getString(MediaFormat.KEY_MIME).orEmpty()
                if (trackMime.startsWith("audio/", ignoreCase = true)) {
                    mime = trackMime
                    if (format.containsKey(MediaFormat.KEY_SAMPLE_RATE)) {
                        sampleRate = format.getInteger(MediaFormat.KEY_SAMPLE_RATE)
                    }
                    if (format.containsKey(MediaFormat.KEY_CHANNEL_COUNT)) {
                        channels = format.getInteger(MediaFormat.KEY_CHANNEL_COUNT)
                    }
                    if (format.containsKey(MediaFormat.KEY_BIT_RATE)) {
                        bitrateKbps = format.getInteger(MediaFormat.KEY_BIT_RATE) / 1000
                    }
                    if (format.containsKey(MediaFormat.KEY_DURATION)) {
                        durationMs = format.getLong(MediaFormat.KEY_DURATION) / 1000L
                    }
                    if (format.containsKey(MediaFormat.KEY_PCM_ENCODING)) {
                        bitDepth = pcmEncodingToBitDepth(format.getInteger(MediaFormat.KEY_PCM_ENCODING))
                    }
                    decoderAvailable = runCatching {
                        trackMime == "audio/raw" || MediaCodecList(MediaCodecList.REGULAR_CODECS).findDecoderForFormat(format) != null
                    }.getOrDefault(false)
                    break
                }
            }
        } catch (_: Exception) {
            // Fall back to header-only verification when MediaExtractor cannot open stream.
        } finally {
            runCatching { extractor.release() }
        }

        if (bitrateKbps <= 0 && fileSize > 0L && durationMs > 0L) {
            bitrateKbps = ((fileSize * 8L) / durationMs).toInt().coerceAtLeast(0)
        }

        return probeHeaderBytes(
            headerBytes = headerBytes,
            claimedExtension = claimedExt,
            extractorMime = mime,
            extractorBitrateKbps = bitrateKbps,
            extractorSampleRateHz = sampleRate,
            extractorBitDepth = bitDepth,
            extractorChannelCount = channels,
            durationMs = durationMs,
            fileSizeBytes = fileSize,
            decoderAvailable = decoderAvailable,
            userPreference = userPreference,
        )
    }

    /**
     * Classifies verified audio quality strictly from real codec / MIME / sample rate / bit depth.
     * NEVER promotes lossy streams or unverified extensions to Lossless or Hi-Res.
     */
    fun classifyVerifiedQuality(info: VerifiedAudioInfo): VerifiedQualityTier {
        val codec = info.detectedCodec.uppercase(Locale.ROOT)
        val mime = info.mimeType.lowercase(Locale.ROOT)

        if (codec == "UNKNOWN" && mime.isBlank()) {
            return VerifiedQualityTier.UNKNOWN
        }

        val isRealLossless = codec in losslessCodecs || (codec == "UNKNOWN" && mime in losslessMimes)
        if (isRealLossless) {
            return if (codec == "DSD" || info.sampleRateHz > 48_000 || info.bitDepth > 16) {
                VerifiedQualityTier.HI_RES
            } else {
                VerifiedQualityTier.LOSSLESS
            }
        }

        // Lossy codecs can never be marked Lossless or Hi-Res regardless of sample rate or extension.
        val isHighLossy = when (codec) {
            "OPUS" -> info.bitrateKbps >= 160
            else -> info.bitrateKbps >= 256
        }
        return if (isHighLossy) {
            VerifiedQualityTier.HIGH
        } else {
            VerifiedQualityTier.STANDARD
        }
    }

    fun formatStreamVsPreferenceLabel(info: VerifiedAudioInfo): String {
        val streamPart = buildString {
            append("实际流: ")
            append(if (info.detectedCodec == "UNKNOWN") "未验证" else info.detectedCodec)
            if (info.bitDepth > 0) append(" ${info.bitDepth}-bit")
            if (info.sampleRateHz > 0) {
                val khz = info.sampleRateHz / 1000.0
                val rateStr = if (info.sampleRateHz % 1000 == 0) {
                    "${info.sampleRateHz / 1000}kHz"
                } else {
                    String.format(Locale.US, "%.1fkHz", khz)
                }
                append("/$rateStr")
            }
            if (info.bitrateKbps > 0) append(" ${info.bitrateKbps}kbps")
            append(" (${info.verifiedTier.badge})")
        }
        val prefPart = info.userPreference?.let { " · 偏好: ${it.label}" }.orEmpty()
        val mismatchPart = if (info.extensionMismatch) " · 扩展名与真实编码不符" else ""
        return streamPart + prefPart + mismatchPart
    }

    private data class ParsedPcmInfo(val sampleRateHz: Int, val bitDepth: Int, val channelCount: Int)

    private fun parseFlacStreamInfo(bytes: ByteArray, flacOffset: Int): ParsedPcmInfo? {
        // 4 bytes "fLaC" + 4 bytes metadata header + at least 18 bytes of STREAMINFO
        if (flacOffset + 4 + 4 + 18 > bytes.size) return null
        val blockType = bytes[flacOffset + 4].toInt() and 0x7F
        if (blockType != 0) return null
        val s = flacOffset + 8
        // Bytes s+10..s+13 contain: 20-bit sampleRate | 3-bit (channels-1) | 5-bit (bps-1) | 4-bit totalSamples high
        val b10 = bytes[s + 10].toInt() and 0xFF
        val b11 = bytes[s + 11].toInt() and 0xFF
        val b12 = bytes[s + 12].toInt() and 0xFF
        val b13 = bytes[s + 13].toInt() and 0xFF
        val sampleRate = (b10 shl 12) or (b11 shl 4) or (b12 ushr 4)
        val channels = ((b12 ushr 1) and 0x07) + 1
        val bps = (((b12 and 0x01) shl 4) or (b13 ushr 4)) + 1
        if (sampleRate <= 0) return null
        return ParsedPcmInfo(sampleRateHz = sampleRate, bitDepth = bps, channelCount = channels)
    }

    private fun parseWavFmtChunk(bytes: ByteArray): ParsedPcmInfo? {
        val fmtOffset = findAsciiOffset(bytes, "fmt ")
        if (fmtOffset < 0 || fmtOffset + 24 > bytes.size) return null
        val channels = readLittleEndianUShort(bytes, fmtOffset + 10)
        val sampleRate = readLittleEndianInt(bytes, fmtOffset + 12)
        val bitsPerSample = readLittleEndianUShort(bytes, fmtOffset + 22)
        if (sampleRate <= 0) return null
        return ParsedPcmInfo(sampleRateHz = sampleRate, bitDepth = bitsPerSample, channelCount = channels)
    }

    private fun isExtensionMismatch(ext: String, detectedCodec: String): Boolean {
        if (ext.isBlank() || detectedCodec == "UNKNOWN") return false
        val expected = when (ext) {
            "FLAC" -> setOf("FLAC")
            "WAV", "WAVE" -> setOf("WAV", "PCM")
            "MP3" -> setOf("MP3")
            "AAC" -> setOf("AAC")
            "M4A", "MP4" -> setOf("AAC", "ALAC", "FLAC", "OPUS")
            "ALAC" -> setOf("ALAC")
            "OGG", "OGA" -> setOf("OGG", "OPUS", "FLAC")
            "OPUS" -> setOf("OPUS")
            else -> return false
        }
        return detectedCodec !in expected
    }

    internal fun codecFromMime(mime: String): String {
        val m = mime.lowercase(Locale.ROOT)
        return when {
            m.contains("flac") -> "FLAC"
            m.contains("alac") -> "ALAC"
            m.contains("wav") || m == "audio/raw" -> "WAV"
            m.contains("mp4a") || m.contains("aac") -> "AAC"
            m.contains("mpeg") || m.contains("mp3") -> "MP3"
            m.contains("opus") -> "OPUS"
            m.contains("vorbis") || m.contains("ogg") -> "OGG"
            else -> "UNKNOWN"
        }
    }

    private fun defaultMimeForCodec(codec: String): String = when (codec) {
        "FLAC" -> "audio/flac"
        "WAV" -> "audio/wav"
        "ALAC" -> "audio/alac"
        "MP3" -> "audio/mpeg"
        "AAC" -> "audio/mp4a-latm"
        "OGG" -> "audio/ogg"
        "OPUS" -> "audio/opus"
        else -> ""
    }

    private fun pcmEncodingToBitDepth(encoding: Int): Int = when (encoding) {
        AudioFormat.ENCODING_PCM_8BIT -> 8
        AudioFormat.ENCODING_PCM_16BIT -> 16
        AudioFormat.ENCODING_PCM_FLOAT -> 32
        else -> if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            when (encoding) {
                AudioFormat.ENCODING_PCM_24BIT_PACKED -> 24
                AudioFormat.ENCODING_PCM_32BIT -> 32
                else -> 0
            }
        } else {
            0
        }
    }

    private fun buildSummaryNote(info: VerifiedAudioInfo): String = buildString {
        if (info.extensionMismatch) {
            append("文件扩展名(.${info.claimedExtension.lowercase(Locale.ROOT)})与真实编码(${info.detectedCodec})不符，已按真实流标记为 ${info.verifiedTier.label}")
        } else if (!info.decoderAvailable) {
            append("设备暂未提供 ${info.detectedCodec} 原生解码器")
        } else if (info.isActualStreamVerified) {
            append("已通过文件头与容器核验: ${info.detectedCodec} (${info.verifiedTier.label})")
        } else {
            append("音频流信息尚未核验")
        }
    }

    private fun extractExtension(uriOrPath: String): String {
        val clean = uriOrPath.substringBefore('?').substringBefore('#')
        val lastSegment = clean.substringAfterLast('/').substringAfterLast('\\')
        val dot = lastSegment.lastIndexOf('.')
        return if (dot in 1 until lastSegment.lastIndex) {
            lastSegment.substring(dot + 1).uppercase(Locale.ROOT)
        } else {
            ""
        }
    }

    private fun readUpTo(input: java.io.InputStream, maxBytes: Int): ByteArray {
        val buffer = ByteArray(maxBytes)
        var offset = 0
        while (offset < maxBytes) {
            val read = input.read(buffer, offset, maxBytes - offset)
            if (read <= 0) break
            offset += read
        }
        return if (offset == maxBytes) buffer else buffer.copyOf(offset)
    }

    private fun matchesAscii(bytes: ByteArray, offset: Int, ascii: String): Boolean {
        if (offset < 0 || offset + ascii.length > bytes.size) return false
        for (i in ascii.indices) {
            if ((bytes[offset + i].toInt() and 0xFF) != ascii[i].code) return false
        }
        return true
    }

    private fun containsAscii(bytes: ByteArray, ascii: String): Boolean =
        findAsciiOffset(bytes, ascii) >= 0

    private fun findAsciiOffset(bytes: ByteArray, ascii: String): Int {
        if (ascii.isEmpty() || bytes.size < ascii.length) return -1
        val limit = bytes.size - ascii.length
        for (i in 0..limit) {
            if (matchesAscii(bytes, i, ascii)) return i
        }
        return -1
    }

    private fun syncSafeInt(bytes: ByteArray, offset: Int): Int {
        if (offset + 4 > bytes.size) return 0
        return ((bytes[offset].toInt() and 0x7F) shl 21) or
            ((bytes[offset + 1].toInt() and 0x7F) shl 14) or
            ((bytes[offset + 2].toInt() and 0x7F) shl 7) or
            (bytes[offset + 3].toInt() and 0x7F)
    }

    private fun readLittleEndianUShort(bytes: ByteArray, offset: Int): Int =
        (bytes[offset].toInt() and 0xFF) or ((bytes[offset + 1].toInt() and 0xFF) shl 8)

    private fun readLittleEndianInt(bytes: ByteArray, offset: Int): Int =
        (bytes[offset].toInt() and 0xFF) or
            ((bytes[offset + 1].toInt() and 0xFF) shl 8) or
            ((bytes[offset + 2].toInt() and 0xFF) shl 16) or
            ((bytes[offset + 3].toInt() and 0xFF) shl 24)
}

// =============================================================================
// H02: Loudness & Volume Management (ReplayGain & DeviceAudioProfile)
// =============================================================================

enum class ReplayGainMode(val label: String, val description: String) {
    OFF("关闭", "按音频原始电平输出"),
    TRACK("单曲响度", "自动平衡不同曲目间的音量落差"),
    ALBUM("专辑响度", "整张专辑统一响度，保留曲目动态对比"),
    ;

    companion object {
        fun fromStorage(raw: String): ReplayGainMode =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: OFF
    }
}

data class ReplayGainInfo(
    val trackGainDb: Float? = null,
    val trackPeak: Float? = null,
    val albumGainDb: Float? = null,
    val albumPeak: Float? = null,
) {
    val hasAnyGain: Boolean get() = trackGainDb != null || albumGainDb != null
}

enum class AudioOutputDeviceType(val label: String) {
    SPEAKER("扬声器"),
    WIRED_HEADSET("有线耳机"),
    BLUETOOTH("蓝牙设备"),
    ;

    companion object {
        fun fromStorage(raw: String): AudioOutputDeviceType =
            entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: SPEAKER
    }
}

data class DeviceAudioProfile(
    val deviceType: AudioOutputDeviceType,
    val fxEnabled: Boolean = false,
    val eqPresetName: String = "FLAT",
    val bassBoostStrength: Int = 0,
    val channelBalance: Float = 0f,
    val replayGainMode: ReplayGainMode = ReplayGainMode.OFF,
    val preampDb: Float = 0f,
    val preventClipping: Boolean = true,
) {
    fun withEffectsDisabled(): DeviceAudioProfile = copy(
        fxEnabled = false,
        replayGainMode = ReplayGainMode.OFF,
    )

    companion object {
        fun defaultFor(deviceType: AudioOutputDeviceType): DeviceAudioProfile =
            DeviceAudioProfile(deviceType = deviceType)
    }
}

object ReplayGainEngine {

    private const val MIN_GAIN_DB = -24.0f
    private const val MAX_BOOST_DB = 6.0f
    private const val MIN_PREAMP_DB = -12.0f
    private const val MAX_PREAMP_DB = 12.0f

    private val vorbisRegex = Regex(
        pattern = "(REPLAYGAIN_(?:TRACK|ALBUM)_(?:GAIN|PEAK))=([+-]?\\d+(?:\\.\\d+)?(?:\\s*dB)?)",
        option = RegexOption.IGNORE_CASE,
    )

    /**
     * Parses ReplayGain tags from raw ID3v2 (TXXX frames) and/or Vorbis Comment bytes.
     */
    fun parseReplayGainFromBytes(bytes: ByteArray): ReplayGainInfo {
        if (bytes.isEmpty()) return ReplayGainInfo()

        val found = mutableMapOf<String, String>()

        // 1. Parse ID3v2 TXXX frames when present
        parseId3v2Txxx(bytes, found)

        // 2. Scan Vorbis Comment style KEY=VALUE pairs (FLAC / OGG / Opus)
        val latin1 = String(bytes, StandardCharsets.ISO_8859_1)
        for (match in vorbisRegex.findAll(latin1)) {
            val key = match.groupValues[1].uppercase(Locale.ROOT)
            val value = match.groupValues[2].trim()
            if (key !in found) {
                found[key] = value
            }
        }

        return ReplayGainInfo(
            trackGainDb = parseDb(found["REPLAYGAIN_TRACK_GAIN"]),
            trackPeak = parsePeak(found["REPLAYGAIN_TRACK_PEAK"]),
            albumGainDb = parseDb(found["REPLAYGAIN_ALBUM_GAIN"]),
            albumPeak = parsePeak(found["REPLAYGAIN_ALBUM_PEAK"]),
        )
    }

    /**
     * Computes a safe linear gain multiplier with anti-clipping protection and boost cap
     * so volume never jumps abruptly or distorts.
     */
    fun computeLinearGain(
        info: ReplayGainInfo,
        mode: ReplayGainMode,
        preampDb: Float = 0f,
        preventClipping: Boolean = true,
    ): Float {
        if (mode == ReplayGainMode.OFF) return 1.0f

        val selectedGainDb: Float?
        val selectedPeak: Float?
        when (mode) {
            ReplayGainMode.TRACK -> {
                selectedGainDb = info.trackGainDb ?: info.albumGainDb
                selectedPeak = info.trackPeak ?: info.albumPeak
            }
            ReplayGainMode.ALBUM -> {
                selectedGainDb = info.albumGainDb ?: info.trackGainDb
                selectedPeak = info.albumPeak ?: info.trackPeak
            }
            ReplayGainMode.OFF -> return 1.0f
        }

        val safePreamp = if (preampDb.isNaN()) 0f else preampDb.coerceIn(MIN_PREAMP_DB, MAX_PREAMP_DB)

        // When track lacks ReplayGain metadata, never boost unexpectedly.
        if (selectedGainDb == null) {
            val fallbackDb = safePreamp.coerceAtMost(0f)
            return dbToLinear(fallbackDb).coerceIn(0.05f, 1.0f)
        }

        val totalDb = (selectedGainDb + safePreamp).coerceIn(MIN_GAIN_DB, MAX_BOOST_DB)
        var linear = dbToLinear(totalDb)

        if (preventClipping) {
            val peak = selectedPeak?.takeIf { !it.isNaN() && it > 0f } ?: 1.0f
            val maxSafeLinear = 1.0f / peak
            if (linear > maxSafeLinear) {
                linear = maxSafeLinear
            }
        }

        return linear.coerceIn(0.05f, 2.0f)
    }

    private fun dbToLinear(db: Float): Float = 10.0.pow(db.toDouble() / 20.0).toFloat()

    private fun parseDb(raw: String?): Float? {
        if (raw.isNullOrBlank()) return null
        val cleaned = raw.trim().replace("dB", "", ignoreCase = true).trim()
        return cleaned.toFloatOrNull()?.takeIf { !it.isNaN() && !it.isInfinite() }
    }

    private fun parsePeak(raw: String?): Float? {
        if (raw.isNullOrBlank()) return null
        return raw.trim().toFloatOrNull()?.takeIf { !it.isNaN() && !it.isInfinite() && it > 0f }
    }

    private fun parseId3v2Txxx(bytes: ByteArray, out: MutableMap<String, String>) {
        if (bytes.size < 10) return
        if (bytes[0] != 'I'.code.toByte() || bytes[1] != 'D'.code.toByte() || bytes[2] != '3'.code.toByte()) {
            return
        }
        val majorVersion = bytes[3].toInt() and 0xFF
        if (majorVersion != 3 && majorVersion != 4) return

        val tagSize = ((bytes[6].toInt() and 0x7F) shl 21) or
            ((bytes[7].toInt() and 0x7F) shl 14) or
            ((bytes[8].toInt() and 0x7F) shl 7) or
            (bytes[9].toInt() and 0x7F)
        val endOffset = minOf(bytes.size, 10 + tagSize)
        var pos = 10

        while (pos + 10 <= endOffset) {
            val frameId = String(bytes, pos, 4, StandardCharsets.ISO_8859_1)
            if (frameId.all { it == '\u0000' }) break
            val frameSize = if (majorVersion == 4) {
                ((bytes[pos + 4].toInt() and 0x7F) shl 21) or
                    ((bytes[pos + 5].toInt() and 0x7F) shl 14) or
                    ((bytes[pos + 6].toInt() and 0x7F) shl 7) or
                    (bytes[pos + 7].toInt() and 0x7F)
            } else {
                ((bytes[pos + 4].toInt() and 0xFF) shl 24) or
                    ((bytes[pos + 5].toInt() and 0xFF) shl 16) or
                    ((bytes[pos + 6].toInt() and 0xFF) shl 8) or
                    (bytes[pos + 7].toInt() and 0xFF)
            }
            pos += 10
            if (frameSize <= 0 || frameSize > endOffset - pos) break

            if (frameId == "TXXX" && frameSize > 2) {
                val encoding = bytes[pos].toInt() and 0xFF
                val payload = bytes.copyOfRange(pos + 1, pos + frameSize)
                decodeTxxxPayload(encoding, payload)?.let { (desc, value) ->
                    val normalizedKey = desc.trim().uppercase(Locale.ROOT)
                    if (normalizedKey.startsWith("REPLAYGAIN_")) {
                        out[normalizedKey] = value.trim()
                    }
                }
            }
            pos += frameSize
        }
    }

    private fun decodeTxxxPayload(encoding: Int, payload: ByteArray): Pair<String, String>? {
        return when (encoding) {
            0, 3 -> {
                val charset = if (encoding == 3) StandardCharsets.UTF_8 else StandardCharsets.ISO_8859_1
                val nullIdx = payload.indexOf(0.toByte())
                if (nullIdx <= 0 || nullIdx >= payload.lastIndex) return null
                val desc = String(payload, 0, nullIdx, charset)
                val value = String(payload, nullIdx + 1, payload.size - nullIdx - 1, charset)
                    .trimEnd('\u0000')
                desc to value
            }
            1, 2 -> {
                val charset = if (encoding == 1) StandardCharsets.UTF_16 else StandardCharsets.UTF_16BE
                var split = -1
                var i = 0
                while (i + 1 < payload.size) {
                    if (payload[i] == 0.toByte() && payload[i + 1] == 0.toByte()) {
                        split = i
                        break
                    }
                    i += 2
                }
                if (split <= 0 || split + 2 >= payload.size) return null
                val desc = String(payload, 0, split, charset)
                val value = String(payload, split + 2, payload.size - split - 2, charset)
                    .trimEnd('\u0000')
                desc to value
            }
            else -> null
        }
    }
}

// =============================================================================
// H03: Advanced Playback Experience Models
// =============================================================================

data class AdvancedPlaybackConfig(
    val crossfadeDurationMs: Int = 0,
    val albumGaplessEnabled: Boolean = true,
    val longAudioResumeEnabled: Boolean = true,
    val longAudioThresholdSec: Int = 900,
    val bluetoothPolicy: String = "pause_manual_resume",
) {
    fun sanitized(): AdvancedPlaybackConfig = copy(
        crossfadeDurationMs = crossfadeDurationMs.coerceIn(0, MAX_CROSSFADE_MS),
        longAudioThresholdSec = longAudioThresholdSec.coerceIn(60, 7200),
        bluetoothPolicy = if (bluetoothPolicy in VALID_BLUETOOTH_POLICIES) {
            bluetoothPolicy
        } else {
            POLICY_PAUSE_MANUAL_RESUME
        },
    )

    companion object {
        const val MAX_CROSSFADE_MS = 12_000
        const val POLICY_PAUSE_MANUAL_RESUME = "pause_manual_resume"
        const val POLICY_PAUSE_AUTO_RESUME = "pause_auto_resume"
        const val POLICY_KEEP_PLAYING = "keep_playing"
        val VALID_BLUETOOTH_POLICIES = setOf(
            POLICY_PAUSE_MANUAL_RESUME,
            POLICY_PAUSE_AUTO_RESUME,
            POLICY_KEEP_PLAYING,
        )
    }
}

data class AbLoopState(
    val trackKey: String = "",
    val pointAMs: Long? = null,
    val pointBMs: Long? = null,
) {
    val isValid: Boolean
        get() = trackKey.isNotBlank() &&
            pointAMs != null &&
            pointBMs != null &&
            pointAMs >= 0L &&
            pointBMs > pointAMs + MIN_LOOP_SPAN_MS

    val isActive: Boolean get() = isValid

    /**
     * Returns point A position (ms) when playback reaches or passes point B on the same track;
     * returns null otherwise.
     */
    fun resolveLoopTargetMs(currentTrackKey: String, currentPositionMs: Long): Long? {
        if (!isActive || currentTrackKey != trackKey) return null
        val a = pointAMs ?: return null
        val b = pointBMs ?: return null
        return if (currentPositionMs >= b) a else null
    }

    companion object {
        const val MIN_LOOP_SPAN_MS = 1_000L

        fun validatePoints(pointAMs: Long, pointBMs: Long): Boolean =
            pointAMs >= 0L && pointBMs > pointAMs + MIN_LOOP_SPAN_MS
    }
}

data class PlaybackBookmark(
    val id: String,
    val trackKey: String,
    val positionMs: Long,
    val note: String,
    val createdAtMs: Long,
)

data class LongAudioProgressEntry(
    val trackKey: String,
    val positionMs: Long,
    val durationMs: Long,
    val updatedAtMs: Long,
)

/**
 * Independent store for long-form audio (podcasts / audiobooks / live sets) resume positions,
 * persisted in `kv_state` without altering SQLite schema.
 */
class LongAudioProgressStore(private val store: KeyValueStore) {

    fun shouldTrack(durationMs: Long, config: AdvancedPlaybackConfig): Boolean {
        if (!config.longAudioResumeEnabled) return false
        return durationMs >= config.longAudioThresholdSec * 1_000L
    }

    fun saveProgress(
        trackKey: String,
        positionMs: Long,
        durationMs: Long,
        config: AdvancedPlaybackConfig,
        nowMs: Long = System.currentTimeMillis(),
    ): Boolean {
        if (trackKey.isBlank() || !shouldTrack(durationMs, config)) return false
        val current = loadAll().toMutableMap()
        val clampedPos = positionMs.coerceIn(0L, durationMs)
        // Clear saved breakpoint once user finishes near the end.
        if (durationMs - clampedPos <= END_CLEAR_MARGIN_MS) {
            current.remove(trackKey)
        } else if (clampedPos >= MIN_SAVE_POSITION_MS) {
            current[trackKey] = LongAudioProgressEntry(
                trackKey = trackKey,
                positionMs = clampedPos,
                durationMs = durationMs,
                updatedAtMs = nowMs,
            )
        }
        persistAll(current)
        return true
    }

    fun getResumePosition(trackKey: String, config: AdvancedPlaybackConfig): Long? {
        if (!config.longAudioResumeEnabled || trackKey.isBlank()) return null
        val entry = loadAll()[trackKey] ?: return null
        if (entry.positionMs < MIN_SAVE_POSITION_MS) return null
        if (entry.durationMs > 0L && entry.durationMs - entry.positionMs <= END_CLEAR_MARGIN_MS) {
            return null
        }
        return entry.positionMs
    }

    fun clearProgress(trackKey: String) {
        val current = loadAll().toMutableMap()
        if (current.remove(trackKey) != null) {
            persistAll(current)
        }
    }

    fun clearAll() {
        store.put(KEY_LONG_AUDIO_PROGRESS, "[]")
    }

    fun loadAll(): Map<String, LongAudioProgressEntry> {
        val raw = store.get(KEY_LONG_AUDIO_PROGRESS, "")
        if (raw.isBlank()) return emptyMap()
        return runCatching {
            val arr = JSONArray(raw)
            val result = LinkedHashMap<String, LongAudioProgressEntry>(arr.length())
            for (i in 0 until arr.length()) {
                val obj = arr.optJSONObject(i) ?: continue
                val key = obj.optString("trackKey")
                if (key.isBlank()) continue
                result[key] = LongAudioProgressEntry(
                    trackKey = key,
                    positionMs = obj.optLong("positionMs", 0L),
                    durationMs = obj.optLong("durationMs", 0L),
                    updatedAtMs = obj.optLong("updatedAtMs", 0L),
                )
            }
            result
        }.getOrDefault(emptyMap())
    }

    private fun persistAll(entries: Map<String, LongAudioProgressEntry>) {
        val trimmed = entries.values
            .sortedByDescending { it.updatedAtMs }
            .take(MAX_STORED_ENTRIES)
        val arr = JSONArray()
        for (entry in trimmed) {
            arr.put(
                JSONObject().apply {
                    put("trackKey", entry.trackKey)
                    put("positionMs", entry.positionMs)
                    put("durationMs", entry.durationMs)
                    put("updatedAtMs", entry.updatedAtMs)
                },
            )
        }
        store.put(KEY_LONG_AUDIO_PROGRESS, arr.toString())
    }

    companion object {
        const val KEY_LONG_AUDIO_PROGRESS = "pro_audio_long_progress_v1"
        private const val MIN_SAVE_POSITION_MS = 5_000L
        private const val END_CLEAR_MARGIN_MS = 10_000L
        private const val MAX_STORED_ENTRIES = 200
    }
}

// =============================================================================
// H04: Music Tag Management (TrackTagOverride & SafeTagFileWriter)
// =============================================================================

data class TrackTagOverride(
    val identityKey: String,
    val title: String = "",
    val artist: String = "",
    val album: String = "",
    val albumArtist: String = "",
    val year: String = "",
    val genre: String = "",
    val trackNumber: String = "",
    val discNumber: String = "",
    val customCoverUri: String = "",
    val customLyricsPath: String = "",
    val updatedAtMs: Long = System.currentTimeMillis(),
)

enum class TagWriteStatus {
    SAVED_INTERNAL_ONLY,
    WRITTEN_WITH_BACKUP,
    UNSUPPORTED_FORMAT,
    PERMISSION_DENIED,
    FAILED,
}

data class TagWriteResult(
    val status: TagWriteStatus,
    val message: String,
    val backupFilePath: String? = null,
)

/**
 * Safely writes ID3v2.3 metadata back to local writable MP3 files ONLY when explicitly authorized
 * by the user, always creating a `.cloudy.bak` backup first and supporting one-click restoration.
 */
object SafeTagFileWriter {

    const val BACKUP_SUFFIX = ".cloudy.bak"

    fun backupFileFor(targetFile: File): File =
        File(targetFile.parentFile, targetFile.name + BACKUP_SUFFIX)

    fun resolveLocalFile(uriOrPath: String): File? {
        val trimmed = uriOrPath.trim()
        if (trimmed.isBlank()) return null
        if (trimmed.startsWith("content://", ignoreCase = true) ||
            trimmed.startsWith("http://", ignoreCase = true) ||
            trimmed.startsWith("https://", ignoreCase = true)
        ) {
            return null
        }
        val path = if (trimmed.startsWith("file://", ignoreCase = true)) {
            trimmed.removePrefix("file://").removePrefix("FILE://")
        } else {
            trimmed
        }
        return if (path.isBlank()) null else File(path)
    }

    fun isWritableLocalFile(uriOrPath: String): Boolean {
        val file = resolveLocalFile(uriOrPath) ?: return false
        return file.exists() && file.isFile && file.canRead() && file.canWrite()
    }

    fun isFormatSupportedForWriteBack(file: File): Boolean {
        if (!file.isAbsolute || !file.isFile || Files.isSymbolicLink(file.toPath()) || !file.extension.equals("mp3", true)) return false
        val header = runCatching {
            FileInputStream(file).use { input ->
                val buf = ByteArray(64)
                val n = input.read(buf)
                if (n > 0) buf.copyOf(n) else ByteArray(0)
            }
        }.getOrDefault(ByteArray(0))
        val (_, codec) = RealAudioProbe.detectContainerAndCodecFromHeader(header)
        return codec == "MP3" && runCatching { readOriginalTag(file); true }.getOrDefault(false)
    }

    @Synchronized
    fun writeTagsSafely(
        uriOrPath: String,
        override: TrackTagOverride,
        userAuthorizedWriteBack: Boolean,
    ): TagWriteResult {
        if (!userAuthorizedWriteBack) {
            return TagWriteResult(
                status = TagWriteStatus.SAVED_INTERNAL_ONLY,
                message = "已仅保存为 Cloudy 内部自定义标签，未修改原音频文件",
            )
        }

        val targetFile = resolveLocalFile(uriOrPath)
            ?: return TagWriteResult(
                status = TagWriteStatus.UNSUPPORTED_FORMAT,
                message = "当前音频为只读内容 URI 或非本地文件，不支持直接写回，已仅保存 Cloudy 内部标签",
            )

        if (!targetFile.exists() || !targetFile.isFile || !targetFile.canRead() || !targetFile.canWrite()) {
            return TagWriteResult(
                status = TagWriteStatus.PERMISSION_DENIED,
                message = "目标文件不可写或无存储写入权限，已仅保存 Cloudy 内部标签",
            )
        }

        if (!isFormatSupportedForWriteBack(targetFile)) {
            return TagWriteResult(
                status = TagWriteStatus.UNSUPPORTED_FORMAT,
                message = "当前音频格式暂不支持安全写回原文件，已仅保存 Cloudy 内部自定义标签",
            )
        }

        val backupFile = backupFileFor(targetFile)
        return runCatching {
            val oldTag = readOriginalTag(targetFile)
            val newHeader = buildId3v23Tag(override, oldTag)
            if (!backupFile.exists()) {
                require(!Files.isSymbolicLink(backupFile.toPath()))
                replaceFile(backupFile) { out -> targetFile.inputStream().use { it.copyTo(out) } }
            }
            require(sameAudioPayload(targetFile, backupFile)) { "备份与原音频不匹配" }
            replaceFile(targetFile) { out ->
                out.write(newHeader)
                targetFile.inputStream().use { input ->
                    require(input.skip(oldTag.size.toLong()) == oldTag.size.toLong())
                    input.copyTo(out)
                }
            }

            TagWriteResult(
                status = TagWriteStatus.WRITTEN_WITH_BACKUP,
                message = "已安全写回音频标签，原文件已备份至 ${backupFile.name}",
                backupFilePath = backupFile.absolutePath,
            )
        }.getOrElse { err ->
            TagWriteResult(
                status = TagWriteStatus.FAILED,
                message = "写回音频文件失败(${err.message ?: "未知错误"})，已保留 Cloudy 内部标签",
                backupFilePath = backupFile.takeIf { it.exists() }?.absolutePath,
            )
        }
    }

    @Synchronized
    fun restoreFromBackup(uriOrPath: String): TagWriteResult {
        val targetFile = resolveLocalFile(uriOrPath)
            ?: return TagWriteResult(
                status = TagWriteStatus.FAILED,
                message = "无法定位本地原文件路径",
            )
        val backupFile = backupFileFor(targetFile)
        if (!backupFile.exists() || !backupFile.isFile) {
            return TagWriteResult(
                status = TagWriteStatus.FAILED,
                message = "未找到备份文件 ${backupFile.name}",
            )
        }
        return runCatching {
            require(isFormatSupportedForWriteBack(targetFile) && sameAudioPayload(targetFile, backupFile)) {
                "原音频已变更或备份不可用"
            }
            replaceFile(targetFile) { out -> backupFile.inputStream().use { it.copyTo(out) } }
            backupFile.delete()
            TagWriteResult(
                status = TagWriteStatus.WRITTEN_WITH_BACKUP,
                message = "已从 ${backupFile.name} 成功恢复原音频文件",
            )
        }.getOrElse { err ->
            TagWriteResult(
                status = TagWriteStatus.FAILED,
                message = "恢复备份失败: ${err.message ?: "未知错误"}",
            )
        }
    }

    private fun replaceFile(target: File, write: (FileOutputStream) -> Unit) {
        val staging = File.createTempFile("cloudy-tag-", ".tmp", target.parentFile)
        try {
            FileOutputStream(staging).use { out ->
                write(out)
                out.fd.sync()
            }
            Files.move(staging.toPath(), target.toPath(), StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING)
        } finally {
            staging.delete()
        }
    }

    // Only rewrite simple ID3v2.3 or untagged MPEG Layer III. Reject malformed tags,
    // other containers and advanced ID3 flags instead of guessing where audio starts.
    private fun readOriginalTag(file: File): ByteArray = RandomAccessFile(file, "r").use { input ->
        val header = ByteArray(10)
        val read = input.read(header)
        require(read >= 4)
        input.seek(0)
        val tag = if (String(header, 0, 3, Charsets.US_ASCII) == "ID3") {
            require(read == 10 && header[3].toInt() == 3 && header[5].toInt() == 0)
            var size = 0
            for (i in 6..9) {
                require(header[i] >= 0)
                size = (size shl 7) or header[i].toInt()
            }
            require(size <= 8 * 1024 * 1024)
            ByteArray(10 + size).also { input.readFully(it) }
        } else ByteArray(0)
        val frame = input.readInt()
        require(frame ushr 21 == 0x7ff && ((frame ushr 17) and 3) == 1)
        require(((frame ushr 12) and 15) !in listOf(0, 15) && ((frame ushr 10) and 3) != 3)
        tag
    }

    private fun sameAudioPayload(a: File, b: File): Boolean {
        if (!b.isFile || Files.isSymbolicLink(b.toPath())) return false
        val startA = readOriginalTag(a).size.toLong()
        val startB = readOriginalTag(b).size.toLong()
        if (a.length() - startA != b.length() - startB) return false
        return RandomAccessFile(a, "r").use { left ->
            RandomAccessFile(b, "r").use { right ->
                left.seek(startA)
                right.seek(startB)
                val first = ByteArray(65536)
                val second = ByteArray(65536)
                var remaining = left.length() - startA
                while (remaining > 0) {
                    val n = minOf(remaining, first.size.toLong()).toInt()
                    left.readFully(first, 0, n)
                    right.readFully(second, 0, n)
                    if (!first.contentEquals(second)) return false
                    remaining -= n
                }
                true
            }
        }
    }

    private fun buildId3v23Tag(override: TrackTagOverride, oldTag: ByteArray): ByteArray {
        val frames = mutableListOf<ByteArray>()
        fun addTextFrame(id: String, value: String) {
            val text = value.trim()
            if (text.isEmpty()) return
            // Encoding 0x01 = UTF-16 with BOM (universally supported in ID3v2.3)
            val textBytes = text.toByteArray(StandardCharsets.UTF_16)
            val payloadSize = 1 + textBytes.size
            val frame = ByteArray(10 + payloadSize)
            val idBytes = id.toByteArray(StandardCharsets.ISO_8859_1)
            System.arraycopy(idBytes, 0, frame, 0, 4)
            frame[4] = ((payloadSize ushr 24) and 0xFF).toByte()
            frame[5] = ((payloadSize ushr 16) and 0xFF).toByte()
            frame[6] = ((payloadSize ushr 8) and 0xFF).toByte()
            frame[7] = (payloadSize and 0xFF).toByte()
            frame[8] = 0
            frame[9] = 0
            frame[10] = 0x01 // UTF-16 with BOM
            System.arraycopy(textBytes, 0, frame, 11, textBytes.size)
            frames.add(frame)
        }

        addTextFrame("TIT2", override.title)
        addTextFrame("TPE1", override.artist)
        addTextFrame("TALB", override.album)
        addTextFrame("TPE2", override.albumArtist)
        addTextFrame("TYER", override.year)
        addTextFrame("TCON", override.genre)
        addTextFrame("TRCK", override.trackNumber)
        addTextFrame("TPOS", override.discNumber)

        // Preserve embedded art, ReplayGain, lyrics and unedited fields.
        val changed = frames.map { String(it, 0, 4, Charsets.US_ASCII) }.toSet()
        var offset = 10
        while (offset < oldTag.size && oldTag[offset].toInt() != 0) {
            require(offset + 10 <= oldTag.size)
            val id = String(oldTag, offset, 4, Charsets.US_ASCII)
            val size = java.nio.ByteBuffer.wrap(oldTag, offset + 4, 4).int
            require(size in 0..(oldTag.size - offset - 10))
            val end = offset + 10 + size
            if (id !in changed) frames.add(oldTag.copyOfRange(offset, end))
            offset = end
        }
        val bodySize = frames.sumOf { it.size }
        require(bodySize <= 8 * 1024 * 1024)
        val result = ByteArray(10 + bodySize)
        result[0] = 'I'.code.toByte()
        result[1] = 'D'.code.toByte()
        result[2] = '3'.code.toByte()
        result[3] = 3 // ID3v2.3
        result[4] = 0
        result[5] = 0
        // Sync-safe 28-bit size
        result[6] = ((bodySize ushr 21) and 0x7F).toByte()
        result[7] = ((bodySize ushr 14) and 0x7F).toByte()
        result[8] = ((bodySize ushr 7) and 0x7F).toByte()
        result[9] = (bodySize and 0x7F).toByte()

        var pos = 10
        for (frame in frames) {
            System.arraycopy(frame, 0, result, pos, frame.size)
            pos += frame.size
        }
        return result
    }
}

// =============================================================================
// H05: Smart Duplicate Song Analysis (6 Categories, Zero Auto-Delete)
// =============================================================================

enum class DuplicateCategory(val label: String, val description: String) {
    EXACT_FILE("完全相同文件", "路径一致或同源同音质完全重复的条目"),
    SAME_RECORDING_DIFF_SOURCE("同曲不同来源", "同一首录音同时存在于不同来源或导入渠道"),
    DIFF_QUALITY_VERSION("不同音质版本", "同一首歌曲存在无损/有损或不同码率采样率版本"),
    SAME_TITLE_DIFF_ARTIST("同名不同歌手", "歌名相同但演唱歌手不同，可能为翻唱或同名异曲"),
    SAME_TITLE_DIFF_ALBUM("同名不同专辑", "同歌手同歌名但收录于不同专辑或精选集"),
    VERSION_VARIANT_LIVE_COVER("现场/翻唱/伴奏变体", "同曲目包含 Live、Acoustic、Remix、翻唱或伴奏变体"),
}

data class SmartDuplicateGroup(
    val id: String,
    val category: DuplicateCategory,
    val reason: String,
    val tracks: List<TrackItem>,
)

/**
 * Classifies duplicate / easily-confused tracks into 6 clear categories.
 * Strictly read-only analysis — NEVER deletes any user files automatically.
 */
object SmartDuplicateAnalyzer {

    private const val DURATION_TOLERANCE_MS = 4_000L
    private const val EXACT_DURATION_TOLERANCE_MS = 1_500L

    private val variantMarkerRegex = Regex(
        pattern = "(?:[\\(\\[【（]\\s*(live|现场|现场版|acoustic|unplugged|remix|cover|翻唱|伴奏|instrumental|demo|dj版|dj|remastered|remaster|纯音乐|piano\\s*ver\\.?|版)\\s*[\\)\\]】）])|(?:\\b(live|acoustic|unplugged|remix|cover|instrumental|demo|remastered)\\b)",
        option = RegexOption.IGNORE_CASE,
    )


    fun analyze(tracks: List<TrackItem>): List<SmartDuplicateGroup> {
        if (tracks.size < 2) return emptyList()

        val groups = mutableListOf<SmartDuplicateGroup>()
        val exactConsumedIds = mutableSetOf<String>()
        var seq = 0

        // 1. EXACT_FILE: identical normalized URI OR identical (title, artist, album, source, format, bitrate, sampleRate, duration)
        val byUri = tracks
            .filter { it.uri.isNotBlank() }
            .groupBy { normalizeUri(it.uri) }
            .values
            .filter { it.size >= 2 }

        for (cluster in byUri) {
            val ordered = orderBestFirst(cluster)
            groups.add(
                SmartDuplicateGroup(
                    id = "dup-exact-${++seq}",
                    category = DuplicateCategory.EXACT_FILE,
                    reason = "指向完全相同的音频路径 (${ordered.size} 项)",
                    tracks = ordered,
                ),
            )
            exactConsumedIds.addAll(ordered.map { it.identityKey })
        }

        val remainingAfterUri = tracks.filterNot { it.identityKey in exactConsumedIds }
        val byExactSignature = remainingAfterUri.groupBy { t ->
            listOf(
                normalizeText(t.title),
                normalizeText(t.artist),
                normalizeText(t.album),
                resolveSourceBucket(t),
                t.format.uppercase(Locale.ROOT),
                t.bitrateKbps.toString(),
                t.sampleRateHz.toString(),
            ).joinToString("|")
        }
        for ((_, bucket) in byExactSignature) {
            if (bucket.size < 2) continue
            val subClusters = clusterByDuration(bucket, EXACT_DURATION_TOLERANCE_MS)
            for (cluster in subClusters) {
                if (cluster.size < 2) continue
                val ordered = orderBestFirst(cluster)
                groups.add(
                    SmartDuplicateGroup(
                        id = "dup-exact-${++seq}",
                        category = DuplicateCategory.EXACT_FILE,
                        reason = "标题、歌手、专辑、来源与音频规格完全一致 (${ordered.size} 项)",
                        tracks = ordered,
                    ),
                )
                exactConsumedIds.addAll(ordered.map { it.identityKey })
            }
        }

        // Keep one representative per exact-file group + all non-exact tracks for semantic classification
        val semanticPool = mutableListOf<TrackItem>()
        for (g in groups) {
            semanticPool.add(g.tracks.first())
        }
        semanticPool.addAll(tracks.filterNot { it.identityKey in exactConsumedIds })

        // 2. VERSION_VARIANT_LIVE_COVER: same baseTitle + same artist, with variant markers (Live / Cover / Remix / Instrumental)
        val byBaseTitleArtist = semanticPool
            .filter { extractBaseTitle(it.title).isNotBlank() && normalizeText(it.artist).isNotBlank() }
            .groupBy { extractBaseTitle(it.title) to normalizeText(it.artist) }

        for ((_, bucket) in byBaseTitleArtist) {
            if (bucket.size < 2) continue
            val markers = bucket.map { extractVariantMarker(it.title) }
            val hasAnyVariant = markers.any { it.isNotEmpty() }
            val distinctMarkers = markers.toSet()
            if (hasAnyVariant && distinctMarkers.size >= 2) {
                val ordered = orderBestFirst(bucket)
                val markerDesc = distinctMarkers
                    .map { if (it.isEmpty()) "原版" else it }
                    .sorted()
                    .joinToString(" / ")
                groups.add(
                    SmartDuplicateGroup(
                        id = "dup-variant-${++seq}",
                        category = DuplicateCategory.VERSION_VARIANT_LIVE_COVER,
                        reason = "同曲不同演出版别: $markerDesc",
                        tracks = ordered,
                    ),
                )
            }
        }

        // 3, 4, 5: Same exact normalized title + same normalized artist
        val byTitleArtist = semanticPool
            .filter { normalizeText(it.title).isNotBlank() && normalizeText(it.artist).isNotBlank() }
            .groupBy { normalizeText(it.title) to normalizeText(it.artist) }

        for ((_, bucket) in byTitleArtist) {
            if (bucket.size < 2) continue
            val ordered = orderBestFirst(bucket)
            val distinctSources = ordered.map { resolveSourceBucket(it) }.toSet()
            val distinctQuality = hasQualityDifference(ordered)
            val distinctAlbums = ordered.map { normalizeText(it.album) }.filter { it.isNotBlank() }.toSet()
            val closeDuration = areDurationsCompatible(ordered, DURATION_TOLERANCE_MS)

            when {
                distinctSources.size >= 2 && closeDuration -> {
                    groups.add(
                        SmartDuplicateGroup(
                            id = "dup-source-${++seq}",
                            category = DuplicateCategory.SAME_RECORDING_DIFF_SOURCE,
                            reason = "同一录音来自不同来源: ${distinctSources.joinToString(" / ")}",
                            tracks = ordered,
                        ),
                    )
                }
                distinctQuality && closeDuration -> {
                    val specs = ordered.map { formatSpecLabel(it) }.distinct().joinToString(" vs ")
                    groups.add(
                        SmartDuplicateGroup(
                            id = "dup-quality-${++seq}",
                            category = DuplicateCategory.DIFF_QUALITY_VERSION,
                            reason = "同曲存在不同音质版本: $specs",
                            tracks = ordered,
                        ),
                    )
                }
                distinctAlbums.size >= 2 -> {
                    val albumNames = ordered.map { it.album.ifBlank { "未知专辑" } }.distinct().joinToString(" / ")
                    groups.add(
                        SmartDuplicateGroup(
                            id = "dup-album-${++seq}",
                            category = DuplicateCategory.SAME_TITLE_DIFF_ALBUM,
                            reason = "收录于不同专辑: $albumNames",
                            tracks = ordered,
                        ),
                    )
                }
            }
        }

        // 6. SAME_TITLE_DIFF_ARTIST: same normalized title, distinct non-blank artists
        val byTitleOnly = semanticPool
            .filter { normalizeText(it.title).isNotBlank() && normalizeText(it.artist).isNotBlank() }
            .groupBy { normalizeText(it.title) }

        for ((_, bucket) in byTitleOnly) {
            val byArtist = bucket.groupBy { normalizeText(it.artist) }
            if (byArtist.size < 2) continue
            val reps = byArtist.values.map { orderBestFirst(it).first() }
            val artistsLabel = reps.map { it.artist }.distinct().joinToString(" / ")
            groups.add(
                SmartDuplicateGroup(
                    id = "dup-artist-${++seq}",
                    category = DuplicateCategory.SAME_TITLE_DIFF_ARTIST,
                    reason = "同名不同歌手: $artistsLabel",
                    tracks = orderBestFirst(reps),
                ),
            )
        }

        return groups.sortedBy { it.category.ordinal }
    }

    fun suggestBestTrackToKeep(group: SmartDuplicateGroup): TrackItem? =
        orderBestFirst(group.tracks).firstOrNull()

    private fun orderBestFirst(tracks: List<TrackItem>): List<TrackItem> =
        tracks.sortedWith(
            compareByDescending<TrackItem> { qualityRank(it) }
                .thenByDescending { it.sampleRateHz }
                .thenByDescending { it.bitrateKbps }
                .thenByDescending { it.isLocal }
                .thenByDescending { it.coverUri.isNotBlank() }
                .thenBy { it.addedAt }
                .thenBy { it.identityKey },
        )

    private fun qualityRank(track: TrackItem): Int {
        return when {
            track.isHiRes -> 4
            track.isLossless -> 3
            track.bitrateKbps >= 256 -> 2
            track.playable -> 1
            else -> 0
        }
    }

    private fun hasQualityDifference(tracks: List<TrackItem>): Boolean {
        val ranks = tracks.map { qualityRank(it) }.toSet()
        if (ranks.size >= 2) return true
        val formats = tracks.map { it.format.uppercase(Locale.ROOT) }.filter { it.isNotBlank() }.toSet()
        if (formats.size >= 2) return true
        val rates = tracks.map { it.sampleRateHz }.filter { it > 0 }
        if (rates.size >= 2 && (rates.max() - rates.min()) >= 4_000) return true
        val bitrates = tracks.map { it.bitrateKbps }.filter { it > 0 }
        if (bitrates.size >= 2 && (bitrates.max() - bitrates.min()) >= 64) return true
        return false
    }

    private fun areDurationsCompatible(tracks: List<TrackItem>, toleranceMs: Long): Boolean {
        val valid = tracks.map { it.durationMs }.filter { it > 0L }
        if (valid.size < 2) return true
        return (valid.max() - valid.min()) <= toleranceMs
    }

    private fun clusterByDuration(tracks: List<TrackItem>, toleranceMs: Long): List<List<TrackItem>> {
        val clusters = mutableListOf<MutableList<TrackItem>>()
        for (track in tracks) {
            val match = clusters.firstOrNull { cluster ->
                val ref = cluster.first().durationMs
                ref <= 0L || track.durationMs <= 0L || abs(ref - track.durationMs) <= toleranceMs
            }
            if (match != null) {
                match.add(track)
            } else {
                clusters.add(mutableListOf(track))
            }
        }
        return clusters
    }

    private fun resolveSourceBucket(track: TrackItem): String = when {
        track.sourceId != "local" && track.sourceId.isNotBlank() -> track.sourceId
        track.identityKey.startsWith("local:ms:") -> "本机扫描"
        track.identityKey.startsWith("local:saf:") -> "手动导入"
        track.identityKey.startsWith("cloud:") -> "私人云"
        else -> "local"
    }

    private fun formatSpecLabel(track: TrackItem): String = buildString {
        append(track.format.ifBlank { track.qualityBadge })
        if (track.sampleRateHz > 0) append(" ${track.sampleRateHz / 1000}kHz")
        if (track.bitrateKbps > 0) append(" ${track.bitrateKbps}kbps")
    }

    private fun extractBaseTitle(title: String): String {
        val stripped = variantMarkerRegex.replace(title, " ")
        return normalizeText(stripped)
    }

    private fun extractVariantMarker(title: String): String {
        val match = variantMarkerRegex.find(title) ?: return ""
        val raw = (match.groupValues[1].ifBlank { match.groupValues[2] }).lowercase(Locale.ROOT)
        return when {
            raw.contains("live") || raw.contains("现场") -> "Live"
            raw.contains("cover") || raw.contains("翻唱") -> "翻唱"
            raw.contains("acoustic") || raw.contains("unplugged") -> "不插电"
            raw.contains("remix") || raw.contains("dj") -> "Remix"
            raw.contains("instrumental") || raw.contains("伴奏") || raw.contains("纯音乐") -> "伴奏"
            raw.contains("demo") -> "Demo"
            raw.contains("remaster") -> "Remaster"
            else -> raw
        }
    }

    private fun normalizeText(raw: String): String = raw
        .lowercase(Locale.ROOT)
        .replace(Regex("[\\s\\p{Punct}·—–]+"), "")
        .trim()

    private fun normalizeUri(uri: String): String = uri.trim().lowercase(Locale.ROOT)
}

// =============================================================================
// Unified Coordinator: ProAudioManager (kv_state persistence for H01 ~ H05)
// =============================================================================

class ProAudioManager(private val store: KeyValueStore) {

    constructor(
        getState: (key: String, default: String) -> String,
        putState: (key: String, value: String) -> Unit,
    ) : this(
        object : KeyValueStore {
            override fun get(key: String, default: String): String = getState(key, default)
            override fun put(key: String, value: String) = putState(key, value)
        },
    )

    val longAudioProgressStore = LongAudioProgressStore(store)

    private val _activeDeviceType = MutableStateFlow(AudioOutputDeviceType.SPEAKER)
    val activeDeviceType: StateFlow<AudioOutputDeviceType> = _activeDeviceType.asStateFlow()

    private val _deviceProfiles = MutableStateFlow(loadDeviceProfiles())
    val deviceProfiles: StateFlow<Map<AudioOutputDeviceType, DeviceAudioProfile>> = _deviceProfiles.asStateFlow()

    private val _playbackConfig = MutableStateFlow(loadPlaybackConfig())
    val playbackConfig: StateFlow<AdvancedPlaybackConfig> = _playbackConfig.asStateFlow()

    private val _abLoopState = MutableStateFlow(AbLoopState())
    val abLoopState: StateFlow<AbLoopState> = _abLoopState.asStateFlow()

    private val _bookmarks = MutableStateFlow(loadBookmarks())
    val bookmarks: StateFlow<List<PlaybackBookmark>> = _bookmarks.asStateFlow()

    private val _tagOverrides = MutableStateFlow(loadTagOverrides())
    val tagOverrides: StateFlow<Map<String, TrackTagOverride>> = _tagOverrides.asStateFlow()

    // --- H02: Device Profiles & ReplayGain ---

    fun setActiveDevice(deviceType: AudioOutputDeviceType) {
        _activeDeviceType.value = deviceType
    }

    fun getDeviceProfile(deviceType: AudioOutputDeviceType = _activeDeviceType.value): DeviceAudioProfile =
        _deviceProfiles.value[deviceType] ?: DeviceAudioProfile.defaultFor(deviceType)

    fun updateDeviceProfile(profile: DeviceAudioProfile) {
        val sanitized = profile.copy(
            bassBoostStrength = profile.bassBoostStrength.coerceIn(0, 1000),
            channelBalance = if (profile.channelBalance.isNaN()) 0f else profile.channelBalance.coerceIn(-1f, 1f),
            preampDb = if (profile.preampDb.isNaN()) 0f else profile.preampDb.coerceIn(-12f, 12f),
        )
        _deviceProfiles.update { it + (sanitized.deviceType to sanitized) }
        persistDeviceProfiles(_deviceProfiles.value)
    }

    fun disableProfileEffects(deviceType: AudioOutputDeviceType = _activeDeviceType.value) {
        updateDeviceProfile(getDeviceProfile(deviceType).withEffectsDisabled())
    }

    fun resetProfileToDefault(deviceType: AudioOutputDeviceType = _activeDeviceType.value) {
        updateDeviceProfile(DeviceAudioProfile.defaultFor(deviceType))
    }

    fun computeEffectiveLinearGain(
        replayGainInfo: ReplayGainInfo,
        deviceType: AudioOutputDeviceType = _activeDeviceType.value,
    ): Float {
        val profile = getDeviceProfile(deviceType)
        return ReplayGainEngine.computeLinearGain(
            info = replayGainInfo,
            mode = profile.replayGainMode,
            preampDb = profile.preampDb,
            preventClipping = profile.preventClipping,
        )
    }

    // --- H03: Advanced Playback, A-B Loop & Bookmarks ---

    fun updatePlaybackConfig(config: AdvancedPlaybackConfig) {
        val sanitized = config.sanitized()
        _playbackConfig.value = sanitized
        persistPlaybackConfig(sanitized)
    }

    fun setAbLoopPointA(trackKey: String, positionMs: Long): AbLoopState {
        if (trackKey.isBlank()) return _abLoopState.value
        val safeA = positionMs.coerceAtLeast(0L)
        val current = _abLoopState.value
        val keptB = if (current.trackKey == trackKey &&
            current.pointBMs != null &&
            AbLoopState.validatePoints(safeA, current.pointBMs)
        ) {
            current.pointBMs
        } else {
            null
        }
        val next = AbLoopState(trackKey = trackKey, pointAMs = safeA, pointBMs = keptB)
        _abLoopState.value = next
        return next
    }

    /**
     * Sets point B if and only if point A is set on the same track and `B > A + 1000ms`.
     * Returns true when point B was accepted.
     */
    fun setAbLoopPointB(trackKey: String, positionMs: Long): Boolean {
        val current = _abLoopState.value
        val a = current.pointAMs ?: return false
        if (current.trackKey != trackKey) return false
        if (!AbLoopState.validatePoints(a, positionMs)) return false
        _abLoopState.value = current.copy(pointBMs = positionMs)
        return true
    }

    fun clearAbLoop() {
        _abLoopState.value = AbLoopState()
    }

    fun evaluateAbLoopJump(currentTrackKey: String, currentPositionMs: Long): Long? =
        _abLoopState.value.resolveLoopTargetMs(currentTrackKey, currentPositionMs)

    fun addBookmark(
        trackKey: String,
        positionMs: Long,
        note: String,
        nowMs: Long = System.currentTimeMillis(),
    ): PlaybackBookmark {
        val bookmark = PlaybackBookmark(
            id = "bm-${UUID.randomUUID().toString().take(8)}",
            trackKey = trackKey,
            positionMs = positionMs.coerceAtLeast(0L),
            note = note.trim().ifBlank { "书签" },
            createdAtMs = nowMs,
        )
        _bookmarks.update { listOf(bookmark) + it }
        persistBookmarks(_bookmarks.value)
        return bookmark
    }

    fun updateBookmarkNote(id: String, newNote: String): Boolean {
        val list = _bookmarks.value
        if (list.none { it.id == id }) return false
        val updated = list.map { bm ->
            if (bm.id == id) bm.copy(note = newNote.trim().ifBlank { "书签" }) else bm
        }
        _bookmarks.value = updated
        persistBookmarks(updated)
        return true
    }

    fun deleteBookmark(id: String): Boolean {
        val before = _bookmarks.value
        val after = before.filterNot { it.id == id }
        if (after.size == before.size) return false
        _bookmarks.value = after
        persistBookmarks(after)
        return true
    }

    fun bookmarksForTrack(trackKey: String): List<PlaybackBookmark> =
        _bookmarks.value.filter { it.trackKey == trackKey }.sortedBy { it.positionMs }

    // --- H04: Track Tag Overrides ---

    fun saveTagOverride(override: TrackTagOverride) {
        if (override.identityKey.isBlank()) return
        _tagOverrides.update { it + (override.identityKey to override) }
        persistTagOverrides(_tagOverrides.value)
    }

    fun removeTagOverride(identityKey: String) {
        if (identityKey !in _tagOverrides.value) return
        _tagOverrides.update { it - identityKey }
        persistTagOverrides(_tagOverrides.value)
    }

    fun getTagOverride(identityKey: String): TrackTagOverride? =
        _tagOverrides.value[identityKey]

    fun applyTagOverrides(tracks: List<TrackItem>): List<TrackItem> =
        applyOverrides(tracks, _tagOverrides.value)

    fun saveTagAndOptionallyWriteFile(
        override: TrackTagOverride,
        trackUri: String,
        userAuthorizedWriteBack: Boolean,
    ): TagWriteResult {
        saveTagOverride(override)
        return SafeTagFileWriter.writeTagsSafely(
            uriOrPath = trackUri,
            override = override,
            userAuthorizedWriteBack = userAuthorizedWriteBack,
        )
    }

    // --- H05: Duplicate Analysis ---

    fun analyzeDuplicates(tracks: List<TrackItem>): List<SmartDuplicateGroup> =
        SmartDuplicateAnalyzer.analyze(tracks)

    // --- JSON Persistence in kv_state ---

    private fun loadDeviceProfiles(): Map<AudioOutputDeviceType, DeviceAudioProfile> {
        val defaults = AudioOutputDeviceType.entries.associateWith { DeviceAudioProfile.defaultFor(it) }
        val raw = store.get(KEY_DEVICE_PROFILES, "")
        if (raw.isBlank()) return defaults
        return runCatching {
            val obj = JSONObject(raw)
            val result = defaults.toMutableMap()
            for (type in AudioOutputDeviceType.entries) {
                val p = obj.optJSONObject(type.name) ?: continue
                result[type] = DeviceAudioProfile(
                    deviceType = type,
                    fxEnabled = p.optBoolean("fxEnabled", false),
                    eqPresetName = p.optString("eqPresetName", "FLAT"),
                    bassBoostStrength = p.optInt("bassBoostStrength", 0).coerceIn(0, 1000),
                    channelBalance = p.optDouble("channelBalance", 0.0).toFloat().coerceIn(-1f, 1f),
                    replayGainMode = ReplayGainMode.fromStorage(p.optString("replayGainMode", "OFF")),
                    preampDb = p.optDouble("preampDb", 0.0).toFloat().coerceIn(-12f, 12f),
                    preventClipping = p.optBoolean("preventClipping", true),
                )
            }
            result
        }.getOrDefault(defaults)
    }

    private fun persistDeviceProfiles(profiles: Map<AudioOutputDeviceType, DeviceAudioProfile>) {
        val root = JSONObject()
        for ((type, p) in profiles) {
            root.put(
                type.name,
                JSONObject().apply {
                    put("fxEnabled", p.fxEnabled)
                    put("eqPresetName", p.eqPresetName)
                    put("bassBoostStrength", p.bassBoostStrength)
                    put("channelBalance", p.channelBalance.toDouble())
                    put("replayGainMode", p.replayGainMode.name)
                    put("preampDb", p.preampDb.toDouble())
                    put("preventClipping", p.preventClipping)
                },
            )
        }
        store.put(KEY_DEVICE_PROFILES, root.toString())
    }

    private fun loadPlaybackConfig(): AdvancedPlaybackConfig {
        val raw = store.get(KEY_PLAYBACK_CONFIG, "")
        if (raw.isBlank()) return AdvancedPlaybackConfig()
        return runCatching {
            val obj = JSONObject(raw)
            AdvancedPlaybackConfig(
                crossfadeDurationMs = obj.optInt("crossfadeDurationMs", 0),
                albumGaplessEnabled = obj.optBoolean("albumGaplessEnabled", true),
                longAudioResumeEnabled = obj.optBoolean("longAudioResumeEnabled", true),
                longAudioThresholdSec = obj.optInt("longAudioThresholdSec", 900),
                bluetoothPolicy = obj.optString(
                    "bluetoothPolicy",
                    AdvancedPlaybackConfig.POLICY_PAUSE_MANUAL_RESUME,
                ),
            ).sanitized()
        }.getOrDefault(AdvancedPlaybackConfig())
    }

    private fun persistPlaybackConfig(config: AdvancedPlaybackConfig) {
        val obj = JSONObject().apply {
            put("crossfadeDurationMs", config.crossfadeDurationMs)
            put("albumGaplessEnabled", config.albumGaplessEnabled)
            put("longAudioResumeEnabled", config.longAudioResumeEnabled)
            put("longAudioThresholdSec", config.longAudioThresholdSec)
            put("bluetoothPolicy", config.bluetoothPolicy)
        }
        store.put(KEY_PLAYBACK_CONFIG, obj.toString())
    }

    private fun loadBookmarks(): List<PlaybackBookmark> {
        val raw = store.get(KEY_BOOKMARKS, "")
        if (raw.isBlank()) return emptyList()
        return runCatching {
            val arr = JSONArray(raw)
            buildList(arr.length()) {
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    val id = obj.optString("id")
                    val trackKey = obj.optString("trackKey")
                    if (id.isBlank() || trackKey.isBlank()) continue
                    add(
                        PlaybackBookmark(
                            id = id,
                            trackKey = trackKey,
                            positionMs = obj.optLong("positionMs", 0L),
                            note = obj.optString("note", "书签"),
                            createdAtMs = obj.optLong("createdAtMs", 0L),
                        ),
                    )
                }
            }
        }.getOrDefault(emptyList())
    }

    private fun persistBookmarks(bookmarks: List<PlaybackBookmark>) {
        val arr = JSONArray()
        for (bm in bookmarks) {
            arr.put(
                JSONObject().apply {
                    put("id", bm.id)
                    put("trackKey", bm.trackKey)
                    put("positionMs", bm.positionMs)
                    put("note", bm.note)
                    put("createdAtMs", bm.createdAtMs)
                },
            )
        }
        store.put(KEY_BOOKMARKS, arr.toString())
    }

    private fun loadTagOverrides(): Map<String, TrackTagOverride> {
        val raw = store.get(KEY_TRACK_TAG_OVERRIDES, "")
        if (raw.isBlank()) return emptyMap()
        return runCatching {
            val arr = JSONArray(raw)
            val result = LinkedHashMap<String, TrackTagOverride>(arr.length())
            for (i in 0 until arr.length()) {
                val obj = arr.optJSONObject(i) ?: continue
                val key = obj.optString("identityKey")
                if (key.isBlank()) continue
                result[key] = TrackTagOverride(
                    identityKey = key,
                    title = obj.optString("title", ""),
                    artist = obj.optString("artist", ""),
                    album = obj.optString("album", ""),
                    albumArtist = obj.optString("albumArtist", ""),
                    year = obj.optString("year", ""),
                    genre = obj.optString("genre", ""),
                    trackNumber = obj.optString("trackNumber", ""),
                    discNumber = obj.optString("discNumber", ""),
                    customCoverUri = obj.optString("customCoverUri", ""),
                    customLyricsPath = obj.optString("customLyricsPath", ""),
                    updatedAtMs = obj.optLong("updatedAtMs", 0L),
                )
            }
            result
        }.getOrDefault(emptyMap())
    }

    private fun persistTagOverrides(overrides: Map<String, TrackTagOverride>) {
        val arr = JSONArray()
        for (ov in overrides.values) {
            arr.put(
                JSONObject().apply {
                    put("identityKey", ov.identityKey)
                    put("title", ov.title)
                    put("artist", ov.artist)
                    put("album", ov.album)
                    put("albumArtist", ov.albumArtist)
                    put("year", ov.year)
                    put("genre", ov.genre)
                    put("trackNumber", ov.trackNumber)
                    put("discNumber", ov.discNumber)
                    put("customCoverUri", ov.customCoverUri)
                    put("customLyricsPath", ov.customLyricsPath)
                    put("updatedAtMs", ov.updatedAtMs)
                },
            )
        }
        store.put(KEY_TRACK_TAG_OVERRIDES, arr.toString())
    }

    companion object {
        const val KEY_DEVICE_PROFILES = "pro_audio_device_profiles_v1"
        const val KEY_PLAYBACK_CONFIG = "pro_audio_playback_config_v1"
        const val KEY_BOOKMARKS = "pro_audio_bookmarks_v1"
        const val KEY_TRACK_TAG_OVERRIDES = "track_tag_overrides_v1"

        /**
         * Applies internal Cloudy tag overrides to a list of tracks without mutating original items.
         */
        fun applyOverrides(
            tracks: List<TrackItem>,
            overrides: Map<String, TrackTagOverride>,
        ): List<TrackItem> {
            if (overrides.isEmpty()) return tracks
            return tracks.map { track ->
                val ov = overrides[track.identityKey] ?: return@map track
                track.copy(
                    title = ov.title.ifBlank { track.title },
                    artist = ov.artist.ifBlank { track.artist },
                    album = ov.album.ifBlank { track.album },
                    coverUri = ov.customCoverUri.ifBlank { track.coverUri },
                )
            }
        }
    }
}
