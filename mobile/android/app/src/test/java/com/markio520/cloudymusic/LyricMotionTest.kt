package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LinePose
import com.markio520.cloudymusic.model.LyricMotionConfig
import com.markio520.cloudymusic.model.LyricMotionMode
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.LyricMotionTrack
import com.markio520.cloudymusic.model.WordPoses
import com.markio520.cloudymusic.model.joined
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.io.File
import kotlin.math.abs
import kotlin.random.Random

/** The Kotlin end of the lyric motion contract, held to the same files as the Go one (internal/lyrics/motion). */
class LyricMotionTest {
    private val data = JSONObject(shared("contract.json"))
    private val tolerance = data.getDouble("tolerance")

    /** The one copy of the samples, in the Go package: found from wherever the tests run. */
    private fun shared(name: String): String =
        generateSequence(File("").absoluteFile) { it.parentFile }
            .map { File(it, "internal/lyrics/motion/testdata/$name") }
            .first { it.isFile }.readText()

    private fun JSONArray.objects() = (0 until length()).map(::getJSONObject)
    private fun JSONArray.arrays() = (0 until length()).map(::getJSONArray)

    private class Song(val lines: List<LyricLine>, val plain: Boolean) {
        val track = LyricMotionTrack(lines, plain)
        val end = lines.maxOfOrNull { if (plain) 0 else it.endMs } ?: 0
    }

    private fun song(name: String): Song {
        val d = data.getJSONObject("tracks").getJSONObject(name)
        val plain = d.optBoolean("plain")
        return Song(
            d.getJSONArray("lines").objects().map { l ->
                val words = l.optJSONArray("words")?.arrays().orEmpty()
                    .map { LyricWord(it.getString(0), it.getLong(1), it.getLong(2)) }
                LyricLine(
                    startMs = if (plain) 3_600_000_000 else l.getLong("at"),
                    endMs = if (plain) 3_600_000_000 else l.getLong("end"),
                    text = l.optString("text") + words.joinToString("") { it.text },
                    timed = l.optBoolean("timed"),
                    words = words,
                )
            },
            plain,
        )
    }

    private val songs = data.getJSONObject("tracks").keys().asSequence().associateWith(::song)

    private fun mode(raw: String) = if (raw.isEmpty()) LyricMotionMode.FULL else LyricMotionMode.valueOf(raw.uppercase())

    private fun config(style: String, level: String, mode: String, wholeLine: Boolean) = LyricMotionConfig(
        LyricMotionStyle.entries.first { it.id == style }, KaraokeStyle.valueOf(level.uppercase()), mode(mode), wholeLine,
    )

    private fun values(p: LinePose) = mapOf(
        "focus" to p.focus, "alpha" to p.alpha, "unsung" to p.unsung, "sung" to p.sung, "lag" to p.lag,
        "scale" to p.scale, "shift" to p.shift, "slot" to p.slot, "blur" to p.blur,
    )

    private fun values(p: WordPoses, w: Int) = mapOf(
        "fill" to p.fill[w], "band" to p.band[w], "lift" to p.lift[w], "scale" to p.scale[w], "glow" to p.glow[w], "reach" to p.reach[w],
    )

    @Test
    fun givesTheValuesWorkedOutByHand() {
        val line = LinePose()
        val words = WordPoses()
        var checked = 0
        for (case in data.getJSONArray("cases").objects()) {
            val track = songs.getValue(case.getString("track")).track
            val c = config(case.getString("style"), case.getString("level"), case.optString("mode"), case.optBoolean("wholeLine"))
            for (p in case.getJSONArray("points").objects()) {
                val at = p.getLong("at")
                fun same(what: String, want: JSONObject, got: Map<String, Any?>) {
                    for (k in want.keys()) {
                        checked++
                        val w = want.get(k)
                        val message = "${case.getString("name")} @$at $what.$k (${p.getString("why")})"
                        when (val g = got.getValue(k)) {
                            is Double -> assertEquals(message, want.getDouble(k), g, tolerance)
                            is Number -> assertEquals(message, want.getLong(k), g.toLong())
                            null -> assertTrue(message, want.isNull(k))
                            else -> assertEquals(message, w.toString(), g.toString())
                        }
                    }
                }
                val f = track.at(c, at)
                p.optJSONObject("frame")?.let {
                    same("frame", it, mapOf(
                        "line" to f.line, "anchor" to f.anchor, "from" to f.from, "next" to f.next, "reason" to f.reason.id,
                        "quiet" to if (f.quiet) "[${f.quietFromMs},${f.quietToMs}]" else null,
                    ))
                }
                val n = track.next(c, at)
                p.optJSONObject("next")?.let { same("next", it, mapOf("moving" to n.moving, "wake" to if (n.wakes) n.wakeMs else null)) }
                p.optJSONObject("lines")?.let { all ->
                    for (i in all.keys()) {
                        track.line(c, at, i.toInt(), line)
                        same("line $i", all.getJSONObject(i), values(line))
                    }
                }
                p.optJSONObject("words")?.let { all ->
                    for (key in all.keys()) {
                        val (i, w) = key.split(":").map(String::toInt)
                        track.words(c, at, i, words)
                        same("word $key", all.getJSONObject(key), values(words, w))
                    }
                }
            }
        }
        assertTrue("only $checked values", checked > 200)
    }

    @Test
    fun settlesPreferencesAsTheDesktopDoes() {
        val styles = data.getJSONArray("styles").arrays().map { listOf(it.getString(0), it.getString(1), it.getString(2)) }
        assertEquals(styles, LyricMotionStyle.entries.map { listOf(it.id, it.label, it.hint) })
        for (r in data.getJSONArray("resolve").objects()) {
            val p = r.getJSONObject("prefs")
            val c = LyricMotionConfig.resolve(
                style = if (p.has("style")) p.getString("style") else null,
                level = KaraokeStyle.fromStorage(p.optString("level")),
                wholeLine = p.optBoolean("wholeLine"),
                reduceMotion = p.optBoolean("reduceMotion") || p.optString("global") == "still",
                calm = p.optString("global") == "lite",
            )
            val got = mapOf("style" to c.style.id, "level" to c.level.name.lowercase(), "mode" to c.mode.name.lowercase(), "wholeLine" to c.wholeLine)
            val want = r.getJSONObject("want")
            for (k in want.keys()) assertEquals("${r.getString("why")}: $k", want.get(k), got[k])
        }
        for (r in data.getJSONArray("redirect").objects()) {
            val c = config("lift", "large", r.getString("mode"), false)
            assertEquals(r.toString(), r.getDouble("want"), c.redirect(r.getDouble("elapsed")), tolerance)
        }
        for (f in data.getJSONArray("fit").arrays()) {
            assertEquals(f.toString(), f.getDouble(2), LyricMotionTrack.fitScale(f.getDouble(0), f.getDouble(1)), tolerance)
        }
    }

    @Test
    fun movesTheSameWordsTogether() {
        for (j in data.getJSONArray("joined").arrays()) {
            assertEquals(j.toString(), j.getBoolean(2), joined(j.getString(0), j.getString(1)))
        }
        val track = songs.getValue("syllables").track
        assertEquals(listOf(0..3, 0..3, 0..3, 0..3, 4..4), (0..4).map { track.group(0, it) })
    }

    private fun configs(): List<LyricMotionConfig> = LyricMotionStyle.entries.flatMap { s ->
        listOf(
            LyricMotionConfig(s, KaraokeStyle.LARGE, LyricMotionMode.FULL), LyricMotionConfig(s, KaraokeStyle.SMALL, LyricMotionMode.FULL),
            LyricMotionConfig(s, KaraokeStyle.LARGE, LyricMotionMode.LITE), LyricMotionConfig(s, KaraokeStyle.LARGE, LyricMotionMode.STILL),
            LyricMotionConfig(s, KaraokeStyle.LARGE, LyricMotionMode.FULL, wholeLine = true),
        )
    }

    /** All that shows at a time, in one row. */
    private class Shown {
        private val line = LinePose()
        private val words = WordPoses()
        var row = DoubleArray(0)
        var size = 0

        fun take(song: Song, c: LyricMotionConfig, at: Long): Shown {
            size = 0
            fun add(v: Double) {
                if (size == row.size) row = row.copyOf(size * 2 + 64)
                row[size++] = v
            }
            val f = song.track.at(c, at)
            add(f.line.toDouble()); add(f.anchor.toDouble()); add(f.from.toDouble()); add(f.next.toDouble())
            add(f.quietFromMs.toDouble()); add(f.quietToMs.toDouble())
            for (i in song.lines.indices) {
                song.track.line(c, at, i, line)
                add(line.focus); add(line.alpha); add(line.lag); add(line.scale); add(line.shift); add(line.slot); add(line.blur)
                song.track.words(c, at, i, words)
                for (w in 0 until words.size) {
                    add(words.fill[w]); add(words.band[w]); add(words.lift[w]); add(words.scale[w]); add(words.glow[w]); add(words.reach[w])
                }
            }
            return this
        }

        fun same(o: Shown) = size == o.size && (0 until size).all { row[it] == o.row[it] }
    }

    @Test
    fun saysWhenSomethingChangesAndStopsAskingWhenOver() {
        for ((name, song) in songs) for (c in configs()) {
            var was = Shown().take(song, c, -10)
            var now = Shown()
            for (at in -10L until song.end + 1500) {
                val n = song.track.next(c, at)
                if (n.wakes && n.wakeMs <= at) fail("$name $c @$at: wakes at ${n.wakeMs}, not after")
                now.take(song, c, at + 1)
                if (!n.moving && (!n.wakes || n.wakeMs > at + 1) && !was.same(now)) fail("$name $c @$at: changes unannounced, $n")
                if (now.row.take(now.size).any { !it.isFinite() }) fail("$name $c @$at: not a number")
                was = now.also { now = was }
            }
            val n = song.track.next(c, song.end + 1500)
            assertTrue("$name $c: still asks for frames when over", !n.moving && !n.wakes)
        }
    }

    @Test
    fun playingAtAnySpeedShowsWhatASeekShows() {
        val random = Random(1)
        val steps = listOf<(Int) -> Long>({ 8L + it % 2 }, { 16L + it % 2 }, { 33L + it % 2 }, { random.nextLong(-20, 160) })
        for ((name, song) in songs) for (c in configs()) for (step in steps) {
            val played = Shown()
            var at = 0L
            var k = 0
            while (at < song.end + 800) {
                played.take(song, c, at)
                if (k % 7 == 0 && !played.same(Shown().take(Song(song.lines, song.plain), c, at))) fail("$name $c @$at: not as a seek there shows")
                at += step(k++)
            }
        }
    }

    /** What Go gives, in places no one worked out by hand: the two ends agree. */
    @Test
    fun agreesWithTheDesktopEverywhere() {
        val rows = JSONObject(shared("parity.json"))
        val line = LinePose()
        val words = WordPoses()
        var compared = 0
        for (key in rows.keys()) {
            val (name, style, level, mode, whole) = key.split("/")
            val song = songs.getValue(name)
            val c = config(style, level, mode, whole.toBoolean())
            val row = rows.getJSONArray(key)
            for (r in 0 until row.length()) {
                val at = -137L + 311 * r
                var sum = 0.0
                var k = 0
                fun add(v: Double) {
                    k++
                    sum += v * (k * 37 % 101 + 1)
                }
                fun add(v: Boolean) = add(if (v) 1.0 else 0.0)
                val f = song.track.at(c, at)
                val n = song.track.next(c, at)
                add(f.line.toDouble()); add(f.anchor.toDouble()); add(f.from.toDouble()); add(f.next.toDouble())
                add(f.quiet); add(maxOf(f.quietFromMs, 0).toDouble()); add(maxOf(f.quietToMs, 0).toDouble())
                add(n.moving); add(n.wakes); add(maxOf(n.wakeMs, 0).toDouble())
                for (i in song.lines.indices) {
                    song.track.line(c, at, i, line)
                    values(line).values.forEach(::add)
                    song.track.words(c, at, i, words)
                    for (w in 0 until words.size) values(words, w).values.forEach(::add)
                }
                compared++
                if (abs(sum - row.getDouble(r)) > 1e-3) fail("$key @$at: $sum, Go has ${row.getDouble(r)}")
            }
        }
        assertTrue("only $compared moments", compared > 5000)
    }
}
