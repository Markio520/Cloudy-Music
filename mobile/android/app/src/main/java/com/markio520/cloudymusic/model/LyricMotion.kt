package com.markio520.cloudymusic.model

import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import kotlin.math.abs
import kotlin.math.pow
import kotlin.math.roundToLong

/*
 * The timing contract of the player's lyric styles: for lyrics, a media time, a style and a level, what each
 * line and word shows in that frame, as shares and ems, without pixels, colours or glyphs. The same functions as
 * internal/lyrics/motion in Go, which the desktop uses, kept here so that no frame crosses JNI; both are checked
 * against internal/lyrics/motion/testdata. Change them together. docs/architecture/lyric-motion.md tells what
 * the values mean and how to draw them.
 *
 * Everything is a function of the media time alone: a frame reached by playing and by seeking is the same.
 */

/** A lyric style, by the [id] both ends keep it under. */
enum class LyricMotionStyle(val id: String, val label: String, val hint: String) {
    CLASSIC("classic", "经典", "沿用原来的歌词效果"),
    SOFT_BAND("soft-band", "柔光跟唱", "一条柔光在字里随歌声走过"),
    LIFT("lift", "轻抬", "唱到的词轻轻抬起再落回"),
    AFTERGLOW("afterglow", "余韵", "长音在字里慢慢亮开再收拢"),
    LINE_WAVE("line-wave", "行间波浪", "换句时各行依次跟上"),
    PAIR("pair", "双行接唱", "只看这一句和下一句"),
    FOCUS("focus", "聚焦", "当前句最清晰，远处渐淡"),
    ;

    companion object {
        /** [CLASSIC] for none or one not known, as one from a later version. */
        fun fromStorage(raw: String?): LyricMotionStyle = entries.firstOrNull { it.id == raw } ?: CLASSIC
    }
}

/** How much moves: [LITE] has short, plain changes of line and the words still fill; [STILL] goes from state to state. */
enum class LyricMotionMode { FULL, LITE, STILL }

/** What the listener's choices and the system's come to. The choices themselves are never changed by it. */
data class LyricMotionConfig(
    val style: LyricMotionStyle,
    val level: KaraokeStyle,
    val mode: LyricMotionMode,
    val wholeLine: Boolean = false,
) {
    /** How far between a style's least and most its level is. */
    internal val amount: Double
        get() = if (mode != LyricMotionMode.FULL) 0.0 else when (level) {
            KaraokeStyle.LARGE -> 1.0
            KaraokeStyle.MEDIUM -> 0.5
            else -> 0.0
        }

    /** How long, in ms, a change of line takes where the next leaves it the time. */
    internal val changeMs: Double
        get() = when {
            style == LyricMotionStyle.CLASSIC || mode == LyricMotionMode.STILL -> 0.0
            mode == LyricMotionMode.LITE -> 160.0
            else -> when (style) {
                LyricMotionStyle.AFTERGLOW -> 300.0
                LyricMotionStyle.LINE_WAVE, LyricMotionStyle.PAIR -> 360.0
                LyricMotionStyle.FOCUS -> 480.0
                else -> 240.0
            }
        }

    /** How much later each line farther off sets out. */
    internal val stepMs: Double
        get() = if (style == LyricMotionStyle.LINE_WAVE && mode == LyricMotionMode.FULL) 12 + 16 * amount else 0.0

    /**
     * How much is left, [elapsedMs] of the frame clock after a jump in the media time, of how far off what showed
     * was from where the contract puts it. A jump during another starts it again from what shows.
     */
    fun redirect(elapsedMs: Double): Double = when {
        mode == LyricMotionMode.STILL || style == LyricMotionStyle.CLASSIC -> 0.0
        else -> 1 - smooth(elapsedMs / if (mode == LyricMotionMode.LITE) 120.0 else 240.0)
    }

    companion object {
        /**
         * [reduceMotion] (the system's, or 界面动画「关闭」) comes first, then [calm] (「精简」) and the level off,
         * which both leave the plain fill; [wholeLine] takes the words' effects away in any.
         */
        fun resolve(
            style: String?,
            level: KaraokeStyle,
            wholeLine: Boolean,
            reduceMotion: Boolean,
            calm: Boolean,
        ): LyricMotionConfig = LyricMotionConfig(
            LyricMotionStyle.fromStorage(style),
            level,
            when {
                reduceMotion -> LyricMotionMode.STILL
                calm || level == KaraokeStyle.OFF -> LyricMotionMode.LITE
                else -> LyricMotionMode.FULL
            },
            wholeLine,
        )
    }
}

/** Why words do not light one by one; [BY_WORD]: they do. */
enum class LyricMotionReason(val id: String) {
    BY_WORD(""), EMPTY("empty"), PLAIN("plain"), LINE_TIMING("line-timing"), WHOLE_LINE("whole-line")
}

/**
 * Where the reading is. [line] is the line sung, or last sung: -1 before the first, and for lyrics without times.
 * [anchor] is the line at the reading place, [line] or the first to come; [from] the one there before, which it
 * travels from ([LinePose.lag]); [next] the line to come, or -1. [quietFromMs] until [quietToMs] is the long break
 * that shows, both -1 for none.
 */
data class LyricFrame(
    val line: Int = -1,
    val anchor: Int = -1,
    val from: Int = -1,
    val next: Int = -1,
    val reason: LyricMotionReason = LyricMotionReason.EMPTY,
    val quietFromMs: Long = -1,
    val quietToMs: Long = -1,
) {
    val quiet: Boolean get() = quietToMs >= 0
}

/**
 * When the lyrics have to be drawn again while they play. [moving]: something changes from this moment on, the next
 * frame too. [wakeMs]: something changes then at the latest, a media time; -1 for never. Not [moving], nothing
 * changes before it.
 */
data class LyricSchedule(val moving: Boolean, val wakeMs: Long) {
    val wakes: Boolean get() = wakeMs >= 0
}

/**
 * How a line shows, filled by [LyricMotionTrack.line]. [alpha] is its light as a whole and [focus] how much of it
 * comes from being sung: ink sung as far as fill has `alpha * mix(1, mix(unsung, sung, fill), focus)`.
 */
class LinePose {
    var focus = 0.0
    var alpha = 1.0
    var unsung = 1.0
    var sung = 1.0

    /** How much of the way from [LyricFrame.from]'s place to [LyricFrame.anchor]'s the line has still to go, 1 to 0. */
    var lag = 0.0

    /** Its size, of the size all lines are laid out at. */
    var scale = 1.0

    /** How far down it stands off its place, in ems. */
    var shift = 0.0

    /** Its place in 双行接唱: 0 the main line's, 1 the next's under it, -1 and 2 where lines leave to and come from. */
    var slot = 0.0

    /** How far out of focus it may be, 0 to 1, where the listener has blur on. */
    var blur = 0.0

    internal fun reset(alpha: Double) {
        focus = 0.0; this.alpha = alpha; unsung = 1.0; sung = 1.0; lag = 0.0; scale = 1.0; shift = 0.0; slot = 0.0; blur = 0.0
    }
}

/** How the words of a line show, filled by [LyricMotionTrack.words]. Keep one and use it again: it only grows. */
class WordPoses {
    var size = 0
        private set

    /** How much of a word's ink is sung, along the way it is read. */
    var fill = DoubleArray(0)
        private set

    /** 柔光跟唱: how strong the band is about [fill], within the word's ink. */
    var band = DoubleArray(0)
        private set

    /** 轻抬: how far it is raised, in ems, and its size, about the middle of its baseline ([LyricMotionTrack.fitScale]). */
    var lift = DoubleArray(0)
        private set
    var scale = DoubleArray(0)
        private set

    /** 余韵: how strong the light within its sung ink is, and how far it goes, of half the ink sung, from its middle. */
    var glow = DoubleArray(0)
        private set
    var reach = DoubleArray(0)
        private set

    internal fun reset(count: Int) {
        if (fill.size < count) {
            fill = DoubleArray(count); band = DoubleArray(count); lift = DoubleArray(count)
            scale = DoubleArray(count); glow = DoubleArray(count); reach = DoubleArray(count)
        }
        size = count
        for (i in 0 until count) {
            fill[i] = 0.0; band[i] = 0.0; lift[i] = 0.0; scale[i] = 1.0; glow[i] = 0.0; reach[i] = 0.0
        }
    }
}

/**
 * A song's lyrics made ready to ask of. It depends on the lyrics alone, not on the style: keep one for as long as
 * the lyrics are the same. [lines] are sorted by time, as the core leaves them. Use it from one thread.
 */
class LyricMotionTrack(lines: List<LyricLine>, private val plain: Boolean) {
    /**
     * When a word is sung: [from] until [to], until starting the next at the latest. [start] and [end] are its own
     * times, which its fill goes by. [after] is the next word that takes any time, or -1.
     */
    private class Word(val from: Double, val start: Double, val end: Double) {
        var to = 0.0
        var after = -1
        var first = 0
        var last = 0
        var groupFrom = 0.0
        var groupTo = 0.0

        /** The soft band as the word begins, of the most it gets. */
        var band = 0.0

        /**
         * The soft band after the word's first [since]: on its way from what the word before left of it to its own
         * here, hardly any in the shortest, then going, past the end. It takes as long to get there in any word, so
         * that one short word among long ones is no blink.
         */
        fun bandAt(since: Double): Double {
            val d = to - from
            val on = mix(band, smooth(d / 160), smooth(minOf(since, d) / BAND_RISE))
            return if (since > d) on * (1 - eased(since - d, BAND_TAIL)) else on
        }
    }

    private class Line(val at: Double, var end: Double, val timed: Boolean, val words: Array<Word>)

    private val lines: Array<Line>

    /** The lines the reading goes to: those with text, the last of those starting at once. */
    private val stops: IntArray

    init {
        var at = Double.NEGATIVE_INFINITY
        val found = ArrayList<Int>(lines.size)
        val blanks = ArrayList<Int>()
        this.lines = Array(lines.size) { i ->
            val l = lines[i]
            at = maxOf(at, l.startMs.toDouble())
            Line(at, maxOf(l.endMs.toDouble(), at), l.timed && l.words.isNotEmpty(), prepareWords(l.words))
        }
        for (i in lines.indices) {
            when {
                lines[i].text.isBlank() -> blanks += i
                found.isNotEmpty() && this.lines[found.last()].at == this.lines[i].at -> found[found.lastIndex] = i
                else -> found += i
            }
        }
        stops = found.toIntArray()
        // A line of no text ends the one before it.
        for (b in blanks) {
            val k = stopAt(this.lines[b].at)
            if (k >= 0 && stops[k] < b) {
                val line = this.lines[stops[k]]
                line.end = minOf(line.end, this.lines[b].at)
            }
        }
    }

    private fun prepareWords(words: List<LyricWord>): Array<Word> {
        var from = Double.NEGATIVE_INFINITY
        val out = Array(words.size) { i ->
            val w = words[i]
            from = maxOf(from, w.startMs.toDouble())
            // As lyrics.SungEnd: a word running past the start of the next ends there.
            val next = words.getOrNull(i + 1)?.startMs
            val end = if (next != null && next < w.endMs && next >= w.startMs) next else w.endMs
            Word(from, w.startMs.toDouble(), end.toDouble())
        }
        var first = 0
        var last = -1
        for (i in out.indices) {
            val w = out[i]
            w.to = maxOf(w.end, w.from)
            if (i + 1 < out.size) w.to = minOf(w.to, out[i + 1].from)
            if (w.to > w.from) {
                if (last >= 0) {
                    out[last].after = i
                    w.band = out[last].bandAt(w.from - out[last].from)
                }
                last = i
            }
            if (i > 0 && !joined(words[i - 1].text, words[i].text)) first = i
            for (j in first..i) {
                out[j].first = first
                out[j].last = i
                out[j].groupFrom = out[first].from
                out[j].groupTo = w.to
            }
        }
        return out
    }

    /** The words of line [i] that [word] moves as one with: itself, mostly. */
    fun group(i: Int, word: Int): IntRange = lines[i].words[word].let { it.first..it.last }

    /** Which of the stops the reading is at, -1 before the first. */
    private fun stopAt(pos: Double): Int {
        var lo = 0
        var hi = stops.size
        while (lo < hi) {
            val mid = (lo + hi) ushr 1
            if (lines[stops[mid]].at > pos) hi = mid else lo = mid + 1
        }
        return lo - 1
    }

    /** When the break after stop [k] (-1: the intro) begins to show, or NaN with none. It ends with the next stop. */
    private fun quietFrom(k: Int): Double {
        if (plain || k + 1 >= stops.size) return Double.NaN
        val to = lines[stops[k + 1]].at
        if (k < 0) return if (to >= BREAK_LEAST) 0.0 else Double.NaN
        val end = lines[stops[k]].end
        return if (to - end > BREAK_LEAST) end + BREAK_AFTER else Double.NaN
    }

    private fun reason(c: LyricMotionConfig, i: Int): LyricMotionReason = when {
        i < 0 -> LyricMotionReason.EMPTY
        plain -> LyricMotionReason.PLAIN
        c.wholeLine -> LyricMotionReason.WHOLE_LINE
        !lines[i].timed -> LyricMotionReason.LINE_TIMING
        else -> LyricMotionReason.BY_WORD
    }

    /** Where the reading is at [posMs]: the player's position with the listener's offset added, below 0 if it comes to that. */
    fun at(c: LyricMotionConfig, posMs: Long): LyricFrame {
        if (stops.isEmpty() || plain) {
            return LyricFrame(reason = if (stops.isEmpty()) LyricMotionReason.EMPTY else LyricMotionReason.PLAIN)
        }
        val k = stopAt(posMs.toDouble())
        val anchor = stops[maxOf(k, 0)]
        val from = quietFrom(k)
        val quiet = posMs >= from // never of NaN
        return LyricFrame(
            line = if (k >= 0) stops[k] else -1,
            anchor = anchor,
            from = stops[maxOf(k - 1, 0)],
            next = if (k + 1 < stops.size) stops[k + 1] else -1,
            reason = reason(c, anchor),
            quietFromMs = if (quiet) from.roundToLong() else -1,
            quietToMs = if (quiet) lines[stops[k + 1]].at.roundToLong() else -1,
        )
    }

    /** A change of line at a time: the stop it goes to, for how long it has, and how lit it and the one before are. */
    private inner class Turn {
        var k = -1
        var since = 0.0
        var length = 0.0
        var step = 0.0
        var before = 0.0
        var lit = 0.0

        /** How far the light has passed from the stop before to this. */
        val hand: Double get() = eased(since, HAND_SHARE * length)

        fun set(c: LyricMotionConfig, pos: Double): Turn {
            k = stopAt(pos)
            since = 0.0; length = 0.0; step = 0.0; before = 0.0; lit = 0.0
            if (k < 0) return this
            val at = lines[stops[k]].at
            since = pos - at
            length = c.changeMs
            step = c.stepMs
            if (k + 1 < stops.size) {
                // Over well before the next begins, however soon that is.
                val room = 0.6 * (lines[stops[k + 1]].at - at)
                val whole = length + WAVE_REACH * step
                if (whole > room) {
                    length = length * room / whole
                    step = step * room / whole
                }
            }
            before = if (k > 0 && quietFrom(k - 1).isNaN()) 1.0 else 0.0
            val quiet = quietFrom(k)
            lit = if (pos >= quiet) 1 - eased(pos - quiet, c.changeMs) else 1.0
            return this
        }
    }

    private val turn = Turn()
    private val was = LinePose()

    /** How line [i] shows with the reading at stop [k] for good, lit as far as [lit]. */
    private fun rest(p: LinePose, c: LyricMotionConfig, i: Int, k: Int, lit: Double) {
        val a = stops[k]
        p.reset(0.0)
        if (i == a) {
            p.alpha = mix(0.62, 1.0, lit)
            return
        }
        val next = k + 1 < stops.size && stops[k + 1] == i
        val d = if (next || k > 0 && stops[k - 1] == i) 1 else abs(i - a)
        val n = c.amount
        when (c.style) {
            LyricMotionStyle.LINE_WAVE -> p.alpha = when (d) { 1 -> 0.5; 2 -> 0.42; else -> 0.34 }
            LyricMotionStyle.PAIR -> {
                p.scale = 0.92 - 0.08 * n
                p.slot = if (next) 1.0 else if (i < a) -1.0 else 2.0
            }
            LyricMotionStyle.FOCUS -> {
                p.alpha = when (d) { 1 -> 0.62; 2 -> 0.46; 3 -> 0.34; else -> 0.26 }
                p.scale = 0.94 - 0.06 * n - if (d > 1) 0.04 else 0.0
                p.shift = (if (i < a) -1 else 1) * (0.12 + 0.13 * n)
                p.blur = when (d) { 1 -> 0.0; 2 -> 0.4; 3 -> 0.7; else -> 1.0 }
            }
            else -> p.alpha = 0.5
        }
        if (next) p.alpha = 0.62
    }

    /** Sets [out] to how line [i] shows at [posMs]. */
    fun line(c: LyricMotionConfig, posMs: Long, i: Int, out: LinePose) {
        if (stops.isEmpty() || plain) return out.reset(1.0)
        val u = turn.set(c, posMs.toDouble())
        rest(out, c, i, maxOf(u.k, 0), u.lit)
        if (u.k >= 0) {
            rest(was, c, i, maxOf(u.k - 1, 0), u.before)
            val hand = u.hand
            val e = travel(c, u, i)
            var ink = e
            if (i == stops[u.k]) {
                ink = hand
                out.focus = hand * u.lit
            } else if (u.k > 0 && i == stops[u.k - 1]) {
                ink = hand
                out.focus = (1 - hand) * u.before
            } else if (c.style == LyricMotionStyle.PAIR) {
                // The next comes in once its place is free.
                ink = eased(u.since - 0.4 * u.length, 0.6 * u.length)
            }
            out.alpha = mix(was.alpha, out.alpha, ink)
            out.scale = mix(was.scale, out.scale, e)
            out.shift = mix(was.shift, out.shift, e)
            out.slot = mix(was.slot, out.slot, e)
            out.blur = mix(was.blur, out.blur, e)
            if (u.k > 0) out.lag = 1 - e
        }
        if (reason(c, i) == LyricMotionReason.BY_WORD) {
            // Where a highlight goes over the ink sung, it leaves room for it.
            val full = c.mode == LyricMotionMode.FULL
            out.unsung = if (full && c.style == LyricMotionStyle.AFTERGLOW) 0.44 else 0.46
            out.sung = when {
                full && c.style == LyricMotionStyle.SOFT_BAND -> 0.72
                full && c.style == LyricMotionStyle.AFTERGLOW -> 0.70
                else -> 1.0
            }
        }
    }

    /** How far line [i] is on its way in a change of line. */
    private fun travel(c: LyricMotionConfig, u: Turn, i: Int): Double {
        if (c.style != LyricMotionStyle.LINE_WAVE || c.mode != LyricMotionMode.FULL) return eased(u.since, u.length)
        // Off at once and slowing: the lines arrive, one after another.
        val x = u.since - u.step * minOf(abs(i - stops[u.k]), WAVE_REACH)
        return if (x >= u.length) 1.0 else 1 - (1 - (x / u.length).coerceIn(0.0, 1.0)).pow(3)
    }

    /** Sets [out] to how the words of line [i] show at [posMs]. They matter only while the line's focus is above 0. */
    fun words(c: LyricMotionConfig, posMs: Long, i: Int, out: WordPoses) {
        val ws = lines[i].words
        out.reset(ws.size)
        if (stops.isEmpty() || plain) return
        val at = posMs.toDouble()
        val u = turn.set(c, at)
        val line = if (u.k >= 0) stops[u.k] else -1
        var live = false
        var light = 0.0
        if (u.k >= 0 && reason(c, i) == LyricMotionReason.BY_WORD) {
            if (i == line) {
                live = true
                light = u.lit
            } else if (u.k > 0 && i == stops[u.k - 1] && u.hand < 1) {
                live = true
                light = (1 - u.hand) * u.before
            }
        }
        for (w in ws.indices) {
            if (live) {
                out.fill[w] = fill(c, ws, w, at)
                if (c.mode == LyricMotionMode.FULL) decorate(out, c, ws, w, at, light)
            } else if (i <= line) {
                out.fill[w] = 1.0
            }
        }
    }

    /** lyrics.SungAt, asked of a word. */
    private fun fill(c: LyricMotionConfig, ws: Array<Word>, i: Int, at: Double): Double {
        val w = ws[i]
        return when {
            at < w.from -> 0.0
            c.mode == LyricMotionMode.STILL || i + 1 < ws.size && at >= ws[i + 1].from || at >= w.end || w.end <= w.start -> 1.0
            else -> (at - w.start) / (w.end - w.start)
        }
    }

    /** Adds what the style does to word [i]. */
    private fun decorate(out: WordPoses, c: LyricMotionConfig, ws: Array<Word>, i: Int, at: Double, light: Double) {
        val w = ws[i]
        when (c.style) {
            LyricMotionStyle.SOFT_BAND -> {
                if (w.to <= w.from || at < w.from || w.after >= 0 && at >= ws[w.after].from) return
                out.band[i] = light * (0.6 + 0.4 * c.amount) * w.bandAt(at - w.from)
            }
            LyricMotionStyle.LIFT -> {
                val d = w.groupTo - w.groupFrom
                if (d <= 0 || at < w.groupFrom) return
                val on = light * smooth(d / 240) *
                    if (at < w.groupTo) eased(at - w.groupFrom, liftUp(d)) else 1 - eased(at - w.groupTo, liftDown(d))
                out.lift[i] = on * (0.03 + 0.03 * c.amount)
                out.scale[i] = 1 + on * (0.02 + 0.03 * c.amount)
            }
            LyricMotionStyle.AFTERGLOW -> {
                val d = w.to - w.from
                if (d <= 0 || at < w.from) return
                val held = minOf(d, GLOW_HELD)
                val open = minOf(0.4 * held, 800.0)
                val after = glowAfter(held)
                // A light touch on any word; the whole of it on notes held.
                val most = light * (0.5 + 0.5 * c.amount) * (0.2 * smooth(d / 300) + 0.8 * smooth((d - 400) / 1000))
                val x = at - w.from
                if (x < open) {
                    val e = smooth(x / open)
                    out.glow[i] = most * e
                    out.reach[i] = e
                } else if (x < held) {
                    val e = smooth((x - open) / (held - open))
                    out.glow[i] = most * mix(1.0, 0.25, e)
                    out.reach[i] = mix(1.0, 0.4, e)
                } else if (x < held + after) {
                    out.glow[i] = most * 0.25 * (1 - smooth((x - held) / after))
                    out.reach[i] = 0.4
                }
            }
            else -> Unit
        }
    }

    /**
     * When, playing on from [posMs], there is something new to draw. Paused there never is. The dots of a break are
     * not in it, but for their coming and going.
     */
    fun next(c: LyricMotionConfig, posMs: Long): LyricSchedule {
        if (stops.isEmpty() || plain) return LyricSchedule(false, -1)
        val at = posMs.toDouble()
        var moving = false
        var wake = Double.POSITIVE_INFINITY
        fun during(from: Double, to: Double) {
            if (at < from && to >= from) wake = minOf(wake, from) else if (at < to) moving = true
        }
        val u = turn.set(c, at)
        if (u.k >= 0) {
            val from = lines[stops[u.k]].at
            during(from, from + u.length + WAVE_REACH * u.step)
        }
        if (u.k + 1 < stops.size) during(lines[stops[u.k + 1]].at, Double.POSITIVE_INFINITY)
        val quiet = quietFrom(u.k)
        if (!quiet.isNaN()) during(quiet, quiet + if (u.k < 0) 0.0 else c.changeMs)
        if (u.k >= 0 && reason(c, stops[u.k]) == LyricMotionReason.BY_WORD) {
            val ws = lines[stops[u.k]].words
            for (i in ws.indices) {
                val w = ws[i]
                if (c.mode == LyricMotionMode.STILL) {
                    during(w.from, w.from)
                    continue
                }
                during(w.from, w.to)
                if (c.mode != LyricMotionMode.FULL) continue
                if (c.style == LyricMotionStyle.LIFT && i == w.last && w.groupTo > w.groupFrom) {
                    val d = w.groupTo - w.groupFrom
                    during(w.groupFrom, w.groupFrom + liftUp(d))
                    during(w.groupTo, w.groupTo + liftDown(d))
                }
                if (w.to <= w.from) continue
                if (c.style == LyricMotionStyle.SOFT_BAND) {
                    during(w.to, if (w.after >= 0) minOf(w.to + BAND_TAIL, ws[w.after].from) else w.to + BAND_TAIL)
                } else if (c.style == LyricMotionStyle.AFTERGLOW) {
                    val held = minOf(w.to - w.from, GLOW_HELD)
                    during(w.from + held, w.from + held + glowAfter(held))
                }
            }
        }
        return LyricSchedule(moving, if (wake.isInfinite()) -1 else wake.roundToLong())
    }

    companion object {
        /** How the soft band lies about where the singing is, in ems: a short front, a longer back. */
        const val BAND_FRONT = 0.18
        const val BAND_BACK = 0.55

        private const val BREAK_LEAST = 4000.0
        private const val BREAK_AFTER = 1000.0
        private const val WAVE_REACH = 4
        private const val HAND_SHARE = 0.45
        private const val BAND_RISE = 80.0
        private const val BAND_TAIL = 180.0
        private const val GLOW_HELD = 6000.0

        private fun liftUp(d: Double) = minOf(120.0, 0.4 * d)
        private fun liftDown(d: Double) = (0.5 * d).coerceIn(80.0, 180.0)
        private fun glowAfter(held: Double) = (0.35 * held).coerceIn(160.0, 700.0)

        /** The scale to draw words [widthEm] ems wide at, for one of [scale]: no more than 0.06 em past either end. */
        fun fitScale(scale: Double, widthEm: Double): Double = if (widthEm <= 0) 1.0 else minOf(scale, 1 + 0.12 / widthEm)
    }
}

private fun smooth(x: Double): Double = x.coerceIn(0.0, 1.0).let { it * it * (3 - 2 * it) }

private fun eased(t: Double, length: Double): Double = if (t >= length) 1.0 else smooth(t / length)

private fun mix(a: Double, b: Double, t: Double): Double = a + (b - a) * t

/** The scripts whose characters stand on their own, or are written without spaces between words. */
private val apart = setOf(
    Character.UnicodeScript.HAN, Character.UnicodeScript.HIRAGANA, Character.UnicodeScript.KATAKANA,
    Character.UnicodeScript.HANGUL, Character.UnicodeScript.BOPOMOFO, Character.UnicodeScript.THAI,
    Character.UnicodeScript.LAO, Character.UnicodeScript.KHMER, Character.UnicodeScript.MYANMAR,
)

private fun isMark(cp: Int): Boolean = when (Character.getType(cp).toByte()) {
    Character.NON_SPACING_MARK, Character.ENCLOSING_MARK, Character.COMBINING_SPACING_MARK -> true
    else -> false
}

private fun isPunctuation(cp: Int): Boolean = when (Character.getType(cp).toByte()) {
    Character.CONNECTOR_PUNCTUATION, Character.DASH_PUNCTUATION, Character.START_PUNCTUATION, Character.END_PUNCTUATION,
    Character.INITIAL_QUOTE_PUNCTUATION, Character.FINAL_QUOTE_PUNCTUATION, Character.OTHER_PUNCTUATION,
    -> true
    else -> false
}

/**
 * Whether [b], sung after [a], cannot move without it: the rest of a word, of joined-up writing, of a character or
 * an emoji, or the punctuation after it.
 */
internal fun joined(a: String, b: String): Boolean {
    if (a.isEmpty() || b.isEmpty()) return false
    val x = a.codePointBefore(a.length)
    val y = b.codePointAt(0)
    fun inWord(cp: Int) = Character.isLetter(cp) || Character.isDigit(cp) || isMark(cp)
    fun space(cp: Int) = Character.isWhitespace(cp) || Character.isSpaceChar(cp)
    return when {
        x == 0x200d || y == 0x200d || isMark(y) || y in 0x1f3fb..0x1f3ff -> true
        space(x) || space(y) -> false
        b.trim().codePoints().allMatch(::isPunctuation) -> true
        Character.UnicodeScript.of(x) in apart || Character.UnicodeScript.of(y) in apart -> false
        else -> (inWord(x) || x == '\''.code || x == '’'.code) && inWord(y)
    }
}
