package com.markio520.cloudymusic.ui.player

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.MutableLongState
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Constraints
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.ui.displayCharacter
import kotlinx.coroutines.flow.collectLatest

/** One animated unit of a karaoke line: a CJK character, a Latin word, or a space. */
data class KaraokeUnit(
    val text: String,
    val startMs: Long,
    val endMs: Long,
    val isSpace: Boolean = false,
)

/**
 * Pure timing math for the per-character lyric animation (设计说明 13 / 待定项):
 * - with a word timeline (YRC), each word's span is split evenly over the characters in it;
 * - with plain line LRC, the line's duration is divided evenly by its character count
 *   (capped per character so long interludes do not stretch the last syllables).
 * Each character pops in over [APPEAR_MS] with a cubic ease-out (scale 1.6→1.0 + fade-in);
 * sizes vary 0.75–1.4× and tilt ±7° from a deterministic per-character pseudo-random value;
 * a fully sung line fades out over [LINE_FADE_MS] when there is a gap before the next line.
 */
object KaraokeTiming {
    const val APPEAR_MS = 200L
    const val LINE_FADE_MS = 500L
    const val MAX_PER_UNIT_MS = 600L
    const val FALLBACK_PER_UNIT_MS = 300L
    const val MIN_SIZE_FACTOR = 0.75f
    const val MAX_SIZE_FACTOR = 1.4f
    const val MAX_TILT_DEG = 7f
    const val POP_START_SCALE = 1.6f

    // Keep the three preference levels proportional. Even 大 stays within −5%/+8% and ±1.4°.
    internal fun classicIntensity(intensity: Float): Float = intensity.coerceIn(0f, 1f) * 0.2f

    /** Splits text into animation units: runs of Latin letters/digits stay whole, spaces collapse. */
    fun splitUnits(text: String): List<String> {
        val out = ArrayList<String>()
        val latin = StringBuilder()
        fun flushLatin() {
            if (latin.isNotEmpty()) {
                out += latin.toString()
                latin.setLength(0)
            }
        }
        val characters = displayCharacter.matcher(text)
        while (characters.find()) {
            val cp = text.codePointAt(characters.start())
            when {
                Character.isWhitespace(cp) -> {
                    flushLatin()
                    if (out.lastOrNull() != " ") out += " "
                }
                isLatinWordChar(cp) || (latin.isNotEmpty() && (cp == '\''.code || cp == '’'.code)) ->
                    latin.append(text, characters.start(), characters.end())
                else -> {
                    flushLatin()
                    out += characters.group()
                }
            }
        }
        flushLatin()
        while (out.firstOrNull() == " ") out.removeAt(0)
        while (out.lastOrNull() == " ") out.removeAt(out.lastIndex)
        return out
    }

    private fun isLatinWordChar(cp: Int): Boolean =
        (Character.isLetterOrDigit(cp) && Character.UnicodeScript.of(cp) == Character.UnicodeScript.LATIN) ||
            cp in '0'.code..'9'.code

    /** End of the line used for estimation when only line-level timing exists. */
    fun estimatedLineEndMs(line: LyricLine, nextStartMs: Long?, unitCount: Int): Long {
        val next = nextStartMs?.takeIf { it > line.startMs }
        val own = line.endMs.takeIf { it > line.startMs }
        return when {
            own != null && next != null -> minOf(own, next)
            own != null -> own
            next != null -> next
            else -> line.startMs + FALLBACK_PER_UNIT_MS * unitCount.coerceAtLeast(1)
        }
    }

    /** Per-unit timings for [line]. Spaces carry the time of the next sung unit and no duration. */
    fun units(line: LyricLine, nextStartMs: Long? = null): List<KaraokeUnit> {
        val words = line.words.filter { it.text.isNotEmpty() }
        if (words.isNotEmpty()) {
            val out = ArrayList<KaraokeUnit>()
            for (word in words) {
                val parts = splitUnitsKeepingEdgeSpaces(word.text)
                val sung = parts.count { it != " " }
                val start = word.startMs
                val span = (word.endMs - word.startMs).coerceAtLeast(0L)
                var k = 0
                for (part in parts) {
                    if (part == " ") {
                        val t = start + if (sung == 0) 0L else span * k / sung
                        if (out.lastOrNull()?.isSpace != true && out.isNotEmpty()) out += KaraokeUnit(" ", t, t, isSpace = true)
                        continue
                    }
                    val s = start + span * k / sung
                    val e = start + span * (k + 1) / sung
                    out += KaraokeUnit(part, s, e)
                    k++
                }
            }
            while (out.lastOrNull()?.isSpace == true) out.removeAt(out.lastIndex)
            return out
        }
        val parts = splitUnits(line.text)
        val sung = parts.count { it != " " }
        if (sung == 0) return emptyList()
        val end = estimatedLineEndMs(line, nextStartMs, sung)
        val per = ((end - line.startMs) / sung).coerceIn(1L, MAX_PER_UNIT_MS)
        val out = ArrayList<KaraokeUnit>(parts.size)
        var k = 0
        for (part in parts) {
            val s = line.startMs + per * k
            if (part == " ") {
                out += KaraokeUnit(" ", s, s, isSpace = true)
            } else {
                out += KaraokeUnit(part, s, s + per)
                k++
            }
        }
        return out
    }

    /** Like [splitUnits] but keeps a leading / trailing space so word boundaries survive in YRC. */
    private fun splitUnitsKeepingEdgeSpaces(text: String): List<String> {
        val core = splitUnits(text)
        val lead = text.isNotEmpty() && Character.isWhitespace(text.codePointAt(0))
        val trail = text.isNotEmpty() && Character.isWhitespace(text.codePointBefore(text.length))
        if (!lead && !trail) return core
        return buildList {
            if (lead) add(" ")
            addAll(core)
            if (trail && (core.isNotEmpty() || !lead)) add(" ")
        }
    }

    /** Linear 0..1 progress of a unit's pop-in at [positionMs]. */
    fun appearProgress(unit: KaraokeUnit, positionMs: Long): Float {
        if (positionMs < unit.startMs) return 0f
        return ((positionMs - unit.startMs).toFloat() / APPEAR_MS.toFloat()).coerceIn(0f, 1f)
    }

    fun easeOutCubic(t: Float): Float {
        val u = 1f - t.coerceIn(0f, 1f)
        return 1f - u * u * u
    }

    /**
     * Line opacity: 1 while singing; fades to 0 over [LINE_FADE_MS] once the line is sung, but only
     * when there is a real gap before the next line (otherwise the next line simply replaces it).
     */
    fun lineAlpha(line: LyricLine, units: List<KaraokeUnit>, nextStartMs: Long?, positionMs: Long): Float {
        val sungEnd = units.lastOrNull { !it.isSpace }?.endMs ?: return 1f
        val fadeStart = if (line.words.isNotEmpty()) {
            maxOf(sungEnd, line.endMs.takeIf { it > line.startMs } ?: sungEnd)
        } else {
            maxOf(sungEnd, estimatedLineEndMs(line, nextStartMs, units.count { !it.isSpace }))
        }
        if (nextStartMs != null && nextStartMs <= fadeStart) return 1f
        if (positionMs <= fadeStart) return 1f
        return (1f - (positionMs - fadeStart).toFloat() / LINE_FADE_MS.toFloat()).coerceIn(0f, 1f)
    }

    /** Deterministic pseudo-random value in [0, 1) for a (line seed, unit index, stream) triple. */
    fun pseudoRandom(seed: Long, index: Int, stream: Int = 0): Float {
        var z = seed * 0x9E3779B97F4A7C15uL.toLong() + index * 0xBF58476D1CE4E5B9uL.toLong() + stream * 0x94D049BB133111EBuL.toLong()
        z = (z xor (z ushr 30)) * 0xBF58476D1CE4E5B9uL.toLong()
        z = (z xor (z ushr 27)) * 0x94D049BB133111EBuL.toLong()
        z = z xor (z ushr 31)
        return ((z ushr 40).toFloat() / (1L shl 24).toFloat()).coerceIn(0f, 0.99999994f)
    }

    /** Font-size factor: [MIN_SIZE_FACTOR]..[MAX_SIZE_FACTOR] at full intensity, 1 when off. */
    fun sizeFactor(seed: Long, index: Int, intensity: Float): Float {
        val k = intensity.coerceIn(0f, 1f)
        val r = pseudoRandom(seed, index, 0)
        val full = MIN_SIZE_FACTOR + (MAX_SIZE_FACTOR - MIN_SIZE_FACTOR) * r
        return 1f + (full - 1f) * k
    }

    /** Tilt in degrees: ±[MAX_TILT_DEG] at full intensity. */
    fun tiltDegrees(seed: Long, index: Int, intensity: Float): Float {
        val k = intensity.coerceIn(0f, 1f)
        return (pseudoRandom(seed, index, 1) * 2f - 1f) * MAX_TILT_DEG * k
    }

    /** Scale a unit pops in from: 1.6 at full intensity. */
    fun popStartScale(intensity: Float): Float = 1f + (POP_START_SCALE - 1f) * intensity.coerceIn(0f, 1f)
}

/**
 * Lyric position interpolated between the ~60 ms playback ticks so 200 ms pop-ins stay smooth.
 * Never runs more than 400 ms ahead of the last reported position (stalls, buffering).
 */
@Composable
fun rememberSmoothLyricPosition(position: () -> Long, isPlaying: Boolean, speed: Float): State<Long> {
    val now by rememberUpdatedState(position)
    val state = remember { mutableLongStateOf(position()) }
    LaunchedEffect(isPlaying, speed) {
        snapshotFlow { now() }.collectLatest { positionMs ->
            if (isPlaying) interpolateLyricPosition(state, positionMs, speed) else state.longValue = positionMs
        }
    }
    return state
}

internal suspend fun interpolateLyricPosition(state: MutableLongState, positionMs: Long, speed: Float) {
    // Absorb small corrections without adding the old lead to the next 400 ms.
    val delta = state.longValue - positionMs
    val lead = if (delta in 1L..149L) delta else 0L
    val base = positionMs + lead
    state.longValue = base
    val remaining = minOf(400L - lead, Long.MAX_VALUE - base)
    if (remaining <= 0L) return
    val rate = if (speed.isFinite()) speed.coerceIn(0.25f, 4f) else 1f
    val startNanos = withFrameNanos { it }
    var advanced = 0L
    // Return to snapshotFlow when stalled. A fresh report starts a new interpolation.
    while (advanced < remaining) {
        val frame = withFrameNanos { it }
        advanced = ((frame - startNanos) / 1_000_000L * rate).toLong().coerceAtMost(remaining)
        state.longValue = base + advanced
    }
}

/** How much of [word] is sung at [positionMs], 0..1. */
internal fun wordProgress(word: LyricWord, positionMs: Long): Float =
    ((positionMs - word.startMs).toFloat() / (word.endMs - word.startMs).coerceAtLeast(1L)).coerceIn(0f, 1f)

/** 流光 with the animation off: the words light up one after the other. Only the drawing reads [position]. */
@Composable
internal fun SweptLine(line: LyricLine, position: State<Long>, style: TextStyle, accent: Color, lit: Color = Color.White) {
    var layout by remember(line) { mutableStateOf<TextLayoutResult?>(null) }
    val ends = remember(line) { line.words.runningFold(0) { end, word -> end + word.text.length }.drop(1) }
    Text(
        text = remember(line) { line.words.joinToString("") { it.text } },
        style = style,
        color = Color.White.copy(alpha = 0.34f),
        onTextLayout = { layout = it },
        modifier = Modifier.drawWithCache {
            val shown = layout
            // Ranges are relative to the current layout. Keep word order for overlapping
            // timings and use shaped paths, including for wrapped or bidirectional text.
            val paths = arrayOfNulls<Path>(line.words.size)
            onDrawWithContent {
                drawContent()
                if (shown == null) return@onDrawWithContent
                val now = position.value
                line.words.forEachIndexed { i, word ->
                    val sung = wordProgress(word, now)
                    if (sung <= 0f || word.text.isEmpty()) return@forEachIndexed
                    val path = paths[i] ?: shown.getPathForRange(ends[i] - word.text.length, ends[i]).also { paths[i] = it }
                    clipPath(path) { drawText(shown, color = lerp(accent, lit, sung)) }
                }
            }
        },
    )
}

/** Lines a karaoke lyric may take before it is shrunk (same limit as plain lyrics). */
private const val KARAOKE_MAX_LINES = 3

/** Largest of a few text scales at which the lyric stays within [KARAOKE_MAX_LINES]; the smallest if none does. */
internal fun karaokeFitScale(lineCount: (scale: Float) -> Int): Float {
    val scales = floatArrayOf(1f, 0.9f, 0.8f, 0.7f, 0.6f)
    return scales.firstOrNull { lineCount(it) <= KARAOKE_MAX_LINES } ?: scales.last()
}

/**
 * Per-character karaoke line: each unit pops in (scale + fade from [dimAlpha]) at its time.
 * Only the draw layer reads [position], so the frame-by-frame animation does not recompose.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun KaraokeLine(
    line: LyricLine,
    nextStartMs: Long?,
    position: State<Long>,
    style: TextStyle,
    intensity: Float,
    modifier: Modifier = Modifier,
    dimAlpha: Float = 0.28f,
    fadeOutWhenSung: Boolean = true,
    centered: Boolean = false,
    uniform: Boolean = false,
) {
    val units = remember(line, nextStartMs) { KaraokeTiming.units(line, nextStartMs) }
    val seed = line.startMs
    val classic = KaraokeTiming.classicIntensity(intensity)
    val popStart = KaraokeTiming.popStartScale(classic)
    val variation = if (uniform) 0f else classic
    val measurer = rememberTextMeasurer()
    BoxWithConstraints(modifier) {
    // Long lines shrink instead of pushing the next line off the screen.
    val fit = remember(units, style, variation, constraints.maxWidth, measurer) {
        karaokeFitScale { scale ->
            measurer.measure(
                text = buildAnnotatedString {
                    units.forEachIndexed { index, unit ->
                        val factor = if (unit.isSpace) 1f else KaraokeTiming.sizeFactor(seed, index, variation)
                        withStyle(SpanStyle(fontSize = style.fontSize * (scale * factor))) { append(if (unit.isSpace) " " else unit.text) }
                    }
                },
                style = style.copy(fontSize = style.fontSize * scale),
                constraints = Constraints(maxWidth = constraints.maxWidth),
            ).lineCount
        }
    }
    FlowRow(
        horizontalArrangement = if (centered) Arrangement.Center else Arrangement.Start,
        modifier = (if (centered) Modifier.fillMaxWidth() else Modifier).graphicsLayer {
            alpha = if (fadeOutWhenSung) KaraokeTiming.lineAlpha(line, units, nextStartMs, position.value) else 1f
        },
    ) {
        val fitted = if (fit == 1f) style else style.copy(fontSize = style.fontSize * fit, lineHeight = style.lineHeight * fit)
        units.forEachIndexed { index, unit ->
            if (unit.isSpace) {
                Text(" ", style = fitted, modifier = Modifier.alignByBaseline())
                return@forEachIndexed
            }
            val factor = KaraokeTiming.sizeFactor(seed, index, variation)
            val tilt = KaraokeTiming.tiltDegrees(seed, index, variation)
            Text(
                text = unit.text,
                style = fitted.copy(fontSize = fitted.fontSize * factor),
                softWrap = false,
                modifier = Modifier
                    .alignByBaseline()
                    .graphicsLayer {
                        val t = KaraokeTiming.easeOutCubic(KaraokeTiming.appearProgress(unit, position.value))
                        val sung = position.value >= unit.startMs
                        val scale = if (sung) popStart + (1f - popStart) * t else 1f
                        scaleX = scale
                        scaleY = scale
                        alpha = if (sung) dimAlpha + (1f - dimAlpha) * t else dimAlpha
                        rotationZ = tilt
                        transformOrigin = TransformOrigin(0.5f, 0.7f)
                    },
            )
        }
    }
    }
}
