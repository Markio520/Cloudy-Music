package com.markio520.cloudymusic.ui.player

import android.graphics.LinearGradient
import android.graphics.Matrix
import android.graphics.Shader
import android.text.TextDirectionHeuristics
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.neverEqualPolicy
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.ClipOp
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.drawscope.ContentDrawScope
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getTextLayoutResult
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.ResolvedTextDirection
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDirection
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.LinePose
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricMotionTrack
import com.markio520.cloudymusic.model.WordPoses
import java.text.BreakIterator

/** What a line shows. [starts] and [ends] are where its words lie in [main]; null: they are not to light one by one. */
internal class LyricText(
    val main: String,
    val sub: String,
    val starts: IntArray?,
    val ends: IntArray?,
    /** [sub] is a translation, not a romanisation. */
    val translated: Boolean,
) {
    /** Read from the right, and so set at the right. */
    val rtl = TextDirectionHeuristics.FIRSTSTRONG_LTR.isRtl(main, 0, main.length)

    /** May hold emoji. */
    val coloured = main.codePoints().anyMatch { it >= 0x1f000 || it in 0x2600..0x27bf || it == 0xfe0f }
}

/** The words' own text where it lights by word, so that the letters are laid out as one either way. */
internal fun lyricText(line: LyricLine, mode: LyricDisplayMode): LyricText {
    val shown = primaryLyricText(line, mode)
    val sub = if (mode == LyricDisplayMode.BILINGUAL) line.translation.ifBlank { line.roman } else ""
    val translated = mode == LyricDisplayMode.BILINGUAL && line.translation.isNotBlank()
    if (shown != line.text || line.words.isEmpty() || !line.timed) return LyricText(shown, sub, null, null, translated)
    val joined = line.words.joinToString("") { it.text }
    val lead = joined.length - joined.trimStart().length
    val main = joined.trim()
    if (main.isEmpty()) return LyricText(shown, sub, null, null, translated)
    val starts = IntArray(line.words.size)
    val ends = IntArray(line.words.size)
    var at = -lead
    line.words.forEachIndexed { i, word ->
        starts[i] = at.coerceIn(0, main.length)
        at += word.text.length
        ends[i] = at.coerceIn(0, main.length)
    }
    return LyricText(main, sub, starts, ends, translated)
}

/**
 * A line laid out for a width, and where its words' ink lies: for each, [firstPart] until the next one's, stretches
 * of one row in reading order. A character that a word's end would split goes to the first word whole.
 */
internal class LyricGlyphs(val text: LyricText, val main: TextLayoutResult, val sub: TextLayoutResult?, val subTop: Float) {
    val rows = main.lineCount
    val rtl = main.getParagraphDirection(0) == ResolvedTextDirection.Rtl
    val height = subTop + (sub?.size?.height ?: 0)
    val words = text.starts?.size ?: 0

    /** Written both ways within the line: where the singing is cannot be one place, so words only fill. */
    var mixed = false
        private set
    val firstPart = IntArray(words + 1)
    private var parts = 0
    var row = IntArray(words + 2)
        private set
    var left = FloatArray(words + 2)
        private set
    var right = FloatArray(words + 2)
        private set

    init {
        if (words > 0) findParts()
    }

    fun width(word: Int): Float {
        var sum = 0f
        for (p in firstPart[word] until firstPart[word + 1]) sum += right[p] - left[p]
        return sum
    }

    private fun findParts() {
        val s = text.main
        val breaks = BreakIterator.getCharacterInstance().apply { setText(s) }
        val backwards = BooleanArray(s.length)
        for (i in s.indices) backwards[i] = !s[i].isWhitespace() && main.getBidiRunDirection(i) == ResolvedTextDirection.Rtl
        mixed = s.indices.any { !s[it].isWhitespace() && backwards[it] != rtl }
        var from = breaks.first()
        for (w in 0 until words) {
            firstPart[w] = parts
            val end = text.ends!![w]
            while (from < end) {
                val to = breaks.next()
                if (to == BreakIterator.DONE) break
                if (!s[from].isWhitespace()) add(w, from, to)
                from = to
            }
        }
        firstPart[words] = parts
    }

    private fun add(word: Int, from: Int, to: Int) {
        var a = Float.POSITIVE_INFINITY
        var b = Float.NEGATIVE_INFINITY
        for (i in from until to) {
            val box = main.getBoundingBox(i)
            a = minOf(a, box.left, box.right)
            b = maxOf(b, box.left, box.right)
        }
        if (b <= a) return
        val r = main.getLineForOffset(from)
        val last = parts - 1
        if (parts > firstPart[word] && row[last] == r && !mixed) {
            left[last] = minOf(left[last], a)
            right[last] = maxOf(right[last], b)
            return
        }
        if (parts == row.size) {
            row = row.copyOf(parts * 2)
            left = left.copyOf(parts * 2)
            right = right.copyOf(parts * 2)
        }
        row[parts] = r
        left[parts] = a
        right[parts] = b
        parts++
    }
}

/** The largest of a few sizes [main] stays within three rows at, as the classic style's; laid out once with it. */
private fun layOut(
    measurer: TextMeasurer, text: LyricText, main: TextStyle, sub: TextStyle, width: Int, gap: Float,
): LyricGlyphs {
    val room = Constraints(minWidth = width, maxWidth = width)
    fun own(style: TextStyle) = style.copy(
        textDirection = TextDirection.Content,
        // Rows of a length, rather than one last letter alone.
        lineBreak = LineBreak.Heading,
        textAlign = if (text.rtl && style.textAlign != TextAlign.Center) TextAlign.Right else style.textAlign,
    )
    var shown: TextLayoutResult? = null
    karaokeFitScale { scale ->
        val style = if (scale == 1f) own(main) else own(main).copy(fontSize = main.fontSize * scale, lineHeight = main.lineHeight * scale)
        measurer.measure(text.main, style, constraints = room).also { shown = it }.lineCount
    }
    val under = if (text.sub.isBlank()) null else measurer.measure(text.sub, own(sub), constraints = room)
    val top = shown!!.size.height.toFloat()
    return LyricGlyphs(text, shown!!, under, if (under == null) top else top + gap)
}

// A paint keeps the shadow it last drew with unless told otherwise, and [LyricMotionLine] draws that apart.
private fun DrawScope.letters(of: TextLayoutResult, color: Color, at: Offset = Offset.Zero, alpha: Float = Float.NaN) =
    drawText(of, color, at, alpha, shadow = Shadow.None)

private fun DrawScope.letters(of: TextLayoutResult, brush: Brush, alpha: Float) =
    drawText(of, brush, alpha = alpha, shadow = Shadow.None)

/** What draws the lines of one list: the poses and shaders are used again for every line and frame. */
@Stable
internal class LyricInk(
    val state: LyricMotionState,
    private val ink: Color,
    val shadow: Shadow?,
    val lightScene: Boolean = false,
) {
    private val pose = LinePose()
    private val words = WordPoses()
    private val path = Path()
    private val matrix = Matrix()

    // The step from sung to unsung about where the singing is.
    private var edge: Edge? = null
    private var frontRow = -1
    private var frontX = 0f
    private var sungColor = Color.White
    private var unsungColor = Color.White

    private class Edge(val sung: Color, val unsung: Color, val half: Float) {
        val shader = LinearGradient(-half, 0f, half, 0f, sung.toArgb(), unsung.toArgb(), Shader.TileMode.CLAMP)
        val brush = ShaderBrush(shader)
    }

    private val light = lerp(ink, Color.White, 0.6f)
    private val bandShader: LinearGradient
    private val bandBrush: Brush
    private val glowShader: LinearGradient
    private val glowBrush: Brush

    init {
        fun at(share: Float) = light.copy(alpha = share).toArgb()
        val back = LyricMotionTrack.BAND_BACK.toFloat()
        val front = LyricMotionTrack.BAND_FRONT.toFloat()
        // In ems about where the singing is, brightest just behind it.
        bandShader = LinearGradient(
            -back, 0f, front, 0f,
            intArrayOf(at(0f), at(0.16f), at(0.62f), at(1f), at(0.7f), at(0f)),
            floatArrayOf(0f, 0.25f, 0.5f, 0.72f, 0.86f, 1f), Shader.TileMode.CLAMP,
        )
        bandBrush = ShaderBrush(bandShader)
        glowShader = LinearGradient(
            -1f, 0f, 1f, 0f,
            intArrayOf(at(0f), at(0.5f), at(1f), at(1f), at(0.5f), at(0f)),
            floatArrayOf(0f, 0.18f, 0.4f, 0.6f, 0.82f, 1f), Shader.TileMode.CLAMP,
        )
        glowBrush = ShaderBrush(glowShader)
    }

    /** Whether the line at [index] has any of the light of being sung, which only the drawing then has to follow. */
    fun lit(index: Int): Boolean {
        val frame = state.frame
        if (index != frame.line && index != frame.from) return false
        state.track.line(state.config, state.pos, index, pose)
        return pose.focus > 0
    }

    fun DrawScope.draw(g: LyricGlyphs, index: Int, lit: Boolean) {
        if (!lit) {
            letters(g.main, Color.White)
            g.sub?.let { letters(it, Color.White, Offset(0f, g.subTop)) }
            return
        }
        val config = state.config.copyFor(g)
        state.track.line(config, state.pos, index, pose)
        val focus = pose.focus.toFloat()
        val color = lerp(Color.White, ink, focus)
        // On light artwork keep translations legible through the dim phases of word effects.
        // The line layer still handles the shared fade between lyrics.
        val under = if (lightScene && g.text.translated) 1f else minOf(0.82, pose.sung * 0.9).toFloat()
        g.sub?.let { letters(it, color, Offset(0f, g.subTop), alpha = 1f - (1f - under) * focus) }
        if (g.words == 0 || config.wholeLine) return letters(g.main, color)

        state.track.words(config, state.pos, index, words)
        fun share(of: Double) = (1 - pose.focus + pose.focus * of).toFloat()
        sungColor = color.copy(alpha = share(pose.sung))
        unsungColor = color.copy(alpha = share(pose.unsung))
        val em = g.main.layoutInput.style.fontSize.toPx()
        if (g.mixed) return drawMixed(g)
        findFront(g, em)
        drawWords(g, index, em)
        drawLight(g, em)
    }

    /** Words fill box by box over the unsung line. */
    private fun DrawScope.drawMixed(g: LyricGlyphs) {
        letters(g.main, unsungColor)
        path.rewind()
        for (w in 0 until g.words) {
            var rest = (g.width(w) * words.fill[w]).toFloat()
            for (p in g.firstPart[w] until g.firstPart[w + 1]) {
                if (rest <= 0f) break
                val width = g.right[p] - g.left[p]
                val shown = minOf(rest, width)
                rest -= width
                path.addRect(
                    androidx.compose.ui.geometry.Rect(g.left[p], g.main.getLineTop(g.row[p]), g.left[p] + shown, g.main.getLineBottom(g.row[p])),
                )
            }
        }
        // As much over it as comes to the sung ink.
        val over = (sungColor.alpha - unsungColor.alpha) / (1f - unsungColor.alpha).coerceAtLeast(0.01f)
        if (over > 0f) clipPath(path) { letters(g.main, sungColor.copy(alpha = over.coerceIn(0f, 1f))) }
    }

    /** Words fill in reading order, so sung and unsung part at one place. */
    private fun findFront(g: LyricGlyphs, em: Float) {
        frontRow = -1
        var word = g.words - 1
        while (word >= 0 && (words.fill[word] <= 0.0 || g.firstPart[word] == g.firstPart[word + 1])) word--
        if (word < 0) return
        val half = em * 0.07f
        if (edge?.let { it.sung == sungColor && it.unsung == unsungColor && it.half == half } != true) {
            edge = Edge(sungColor, unsungColor, half)
        }
        val fill = words.fill[word].toFloat()
        if (fill >= 1f && (word + 1 until g.words).all { g.firstPart[it] == g.firstPart[it + 1] }) {
            frontRow = g.rows
            return
        }
        var rest = g.width(word) * fill
        for (p in g.firstPart[word] until g.firstPart[word + 1]) {
            val width = g.right[p] - g.left[p]
            frontRow = g.row[p]
            frontX = if (g.rtl) g.right[p] - minOf(rest, width) else g.left[p] + minOf(rest, width)
            if (rest <= width) break
            rest -= width
        }
        place(edge!!.shader, frontX, if (g.rtl) -1f else 1f)
    }

    private fun place(shader: Shader, x: Float, scale: Float) {
        matrix.setScale(scale, 1f)
        matrix.postTranslate(x, 0f)
        shader.setLocalMatrix(matrix)
    }

    private fun top(g: LyricGlyphs, row: Int, em: Float) = if (row == 0) -em else g.main.getLineTop(row)
    private fun bottom(g: LyricGlyphs, row: Int, em: Float) =
        if (row == g.rows - 1) g.main.size.height + em else g.main.getLineBottom(row)

    /** The line's letters, or one [row] of them, sung as far as they are. */
    private fun DrawScope.fillText(g: LyricGlyphs, em: Float, row: Int = -1) {
        val brush = edge?.brush
        when {
            frontRow < 0 || row > frontRow -> letters(g.main, unsungColor)
            frontRow >= g.rows || row in 0 until frontRow -> letters(g.main, sungColor)
            g.rows == 1 || row >= 0 -> frontRowText(g, em, brush!!)
            else -> {
                val wide = size.width + em
                if (frontRow > 0) clipRect(-em, -em, wide, top(g, frontRow, em)) { letters(g.main, sungColor) }
                clipRect(-em, top(g, frontRow, em), wide, bottom(g, frontRow, em)) { frontRowText(g, em, brush!!) }
                if (frontRow < g.rows - 1) {
                    clipRect(-em, bottom(g, frontRow, em), wide, g.main.size.height + em) { letters(g.main, unsungColor) }
                }
            }
        }
    }

    private fun DrawScope.frontRowText(g: LyricGlyphs, em: Float, brush: Brush) {
        if (!g.text.coloured) return letters(g.main, brush, 1f)
        // Emoji keep their own colours under a shader, light and all: only a sliver of them goes through it.
        val half = em * 0.07f
        val before = if (g.rtl) unsungColor else sungColor
        val after = if (g.rtl) sungColor else unsungColor
        val high = -em
        val low = g.main.size.height + em
        clipRect(-em, high, frontX - half, low) { letters(g.main, before) }
        clipRect(frontX - half, high, frontX + half, low) { letters(g.main, brush, 1f) }
        clipRect(frontX + half, high, size.width + em, low) { letters(g.main, after) }
    }

    private fun raised(word: Int) = words.lift[word] > 0.0 || words.scale[word] > 1.0

    /** The line, with the words in the air drawn apart from it at their place. */
    private fun DrawScope.drawWords(g: LyricGlyphs, index: Int, em: Float) {
        var any = false
        for (w in 0 until g.words) if (raised(w)) any = true
        if (!any) return fillText(g, em)
        val canvas = drawContext.canvas
        canvas.save()
        eachRaised(g, index) { _, row, l, r, _ -> canvas.clipRect(l, top(g, row, em), r, bottom(g, row, em), ClipOp.Difference) }
        fillText(g, em)
        canvas.restore()
        eachRaised(g, index) { w, row, l, r, width ->
            val scale = LyricMotionTrack.fitScale(words.scale[w], (width / em).toDouble()).toFloat()
            withTransform({
                translate(0f, -words.lift[w].toFloat() * em)
                scale(scale, scale, Offset((l + r) / 2, g.main.getLineBaseline(row)))
            }) {
                clipRect(l, top(g, row, em), r, bottom(g, row, em)) { fillText(g, em, row) }
            }
        }
    }

    /** Each stretch of a row that moves as one: a word, or the words that cannot part. */
    private inline fun eachRaised(g: LyricGlyphs, index: Int, block: (word: Int, row: Int, l: Float, r: Float, width: Float) -> Unit) {
        var w = 0
        while (w < g.words) {
            val last = state.track.group(index, w).last
            if (raised(w)) {
                val end = g.firstPart[last + 1]
                var width = 0f
                for (p in g.firstPart[w] until end) width += g.right[p] - g.left[p]
                var p = g.firstPart[w]
                while (p < end) {
                    val row = g.row[p]
                    var l = g.left[p]
                    var r = g.right[p]
                    while (++p < end && g.row[p] == row) {
                        l = minOf(l, g.left[p])
                        r = maxOf(r, g.right[p])
                    }
                    block(w, row, l, r, width)
                }
            }
            w = last + 1
        }
    }

    /** 柔光跟唱's band and 余韵's light, within the letters of their word. */
    private fun DrawScope.drawLight(g: LyricGlyphs, em: Float) {
        for (w in 0 until g.words) {
            val band = words.band[w].toFloat()
            val glow = words.glow[w].toFloat()
            if (band <= 0f && glow <= 0f) continue
            val sung = g.width(w) * words.fill[w].toFloat()
            var before = 0f
            for (p in g.firstPart[w] until g.firstPart[w + 1]) {
                val l = g.left[p]
                val r = g.right[p]
                // Where, along the row, [along] of the word is.
                fun x(along: Float) = if (g.rtl) r - (along - before) else l + (along - before)
                val row = g.row[p]
                if (band > 0f) {
                    place(bandShader, x(sung), if (g.rtl) -em else em)
                    clipRect(l, top(g, row, em), r, bottom(g, row, em)) { letters(g.main, bandBrush, alpha = band.coerceAtMost(1f)) }
                } else if (sung > before) {
                    place(glowShader, x(sung / 2), (words.reach[w].toFloat() * sung / 2).coerceAtLeast(0.01f))
                    val end = x(minOf(sung, before + r - l))
                    clipRect(if (g.rtl) end else l, top(g, row, em), if (g.rtl) r else end, bottom(g, row, em)) {
                        letters(g.main, glowBrush, alpha = glow.coerceAtMost(1f))
                    }
                }
                before += r - l
            }
        }
    }
}

/** A line whose shown text has no words of its own lights whole, whatever the song has. */
private fun com.markio520.cloudymusic.model.LyricMotionConfig.copyFor(g: LyricGlyphs) =
    if (g.words > 0 || wholeLine) this else copy(wholeLine = true)

/**
 * One line of lyrics with its translation: laid out once for its width, then only drawn again. Where it lies, its
 * size and its light as a whole are its layer's, set by [modifier].
 */
@Composable
internal fun LyricMotionLine(
    index: Int,
    text: LyricText,
    ink: LyricInk,
    main: TextStyle,
    sub: TextStyle,
    modifier: Modifier = Modifier,
) {
    val measurer = rememberTextMeasurer(0)
    val holder = remember(text, main, sub, measurer) { GlyphHolder() }
    val lit = remember(ink, index) { derivedStateOf { ink.lit(index) } }
    Layout(
        content = {},
        modifier = modifier
            .drawWithCache {
                val glyphs = holder.glyphs
                val shadow = ink.shadow
                fun DrawScope.shade() {
                    val none = Color.White.copy(alpha = 1f / 255)
                    drawText(glyphs!!.main, none, shadow = shadow)
                    glyphs.sub?.let {
                        drawText(it, none, Offset(0f, glyphs.subTop), shadow = shadow)
                    }
                }
                // Kept apart, under letters that move, so that it is made once.
                val shade = if (shadow == null || glyphs == null) null else obtainGraphicsLayer().apply { record { shade() } }
                // A translation's own on a light scene. As one picture, so that a line shown faintly fades it whole:
                // fading draw by draw would leave some of it under the letters.
                val under = glyphs?.sub?.takeIf { ink.lightScene && glyphs.text.translated }
                fun DrawScope.soften() = softShadow(under!!, Offset(0f, glyphs!!.subTop), compact = true)
                val soft = if (under == null) null else obtainGraphicsLayer().apply {
                    compositingStrategy = androidx.compose.ui.graphics.layer.CompositingStrategy.Offscreen
                    record { soften() }
                }
                onDrawBehind {
                    if (glyphs == null) return@onDrawBehind
                    if (shade != null) {
                        if (drawContext.canvas.nativeCanvas.isHardwareAccelerated) drawLayer(shade) else shade()
                    }
                    // Only the line being sung: others show faintly and scaled, where a shadow would muddy them.
                    if (soft != null && lit.value) {
                        if (drawContext.canvas.nativeCanvas.isHardwareAccelerated) drawLayer(soft) else soften()
                    }
                    with(ink) { draw(glyphs, index, lit.value) }
                }
            }
            .semantics {
                this[SemanticsProperties.Text] = listOfNotNull(text.main, text.sub.ifBlank { null }).map(::AnnotatedString)
                getTextLayoutResult { out -> holder.glyphs?.let { out += it.main } != null }
            },
    ) { _, room ->
        val width = room.maxWidth
        if (holder.glyphs == null || holder.width != width) {
            ink.state.layouts++
            holder.width = width
            holder.glyphs = layOut(measurer, text, main, sub, width, 4.dp.toPx())
        }
        layout(width, kotlin.math.ceil(holder.glyphs!!.height).toInt()) {}
    }
}

private class GlyphHolder {
    var width = -1
    var glyphs by mutableStateOf<LyricGlyphs?>(null, neverEqualPolicy())
}
