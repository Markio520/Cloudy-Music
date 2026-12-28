package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.text.TextLayoutResult
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.ui.components.SceneBackground
import com.markio520.cloudymusic.ui.components.SceneLightness
import com.markio520.cloudymusic.ui.components.SceneMode
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The translation on a light cover, in every style, on the open stage and in the list. Where its letters lie is read
 * off the same page over a dark cover. It is to read better without looking outlined: the letters no dimmer than they
 * were, the shadow about them bounded. CLOUDY_LOOK keeps pictures and numbers.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h640dp-port-xhdpi")
class LyricCoverContrastTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val stage = LyricStage(screen)
    private val compose = screen.compose
    private val out = System.getenv("CLOUDY_LOOK").orEmpty()

    private class Box(val left: Int, val top: Int, val right: Int, val bottom: Int) {
        val w = right - left
        val h = bottom - top
    }

    private fun cover(name: String, color: Int): SceneSource {
        val file = File(compose.activity.cacheDir, "$name.png")
        val picture = Bitmap.createBitmap(200, 400, Bitmap.Config.ARGB_8888).apply { eraseColor(color) }
        file.outputStream().use { picture.compress(Bitmap.CompressFormat.PNG, 100, it) }
        return SceneSource.User(file)
    }

    private fun show(scene: SceneSource, light: Boolean) {
        compose.runOnIdle { stage.scene = scene }
        // The picture is decoded off the main thread, then fades over the one before: waited for at a bare spot.
        fun there() = android.graphics.Color.green(stage.picture().getPixel(10, 900)).let { if (light) it > 80 else it < 30 }
        // A dark picture looks much like none at all: time for it to be decoded and faded in either way.
        repeat(60) { Thread.sleep(10); stage.frame(16) }
        var tries = 0
        while (!there()) {
            // The page takes a new picture up when something else on it changes too.
            stage.prefs = stage.prefs.copy(centered = tries % 2 == 0)
            check(tries++ < 500) { "the scene did not come: ${android.graphics.Color.green(stage.picture().getPixel(10, 900))}" }
            Thread.sleep(10)
            stage.frame(16)
        }
        stage.prefs = stage.prefs.copy(centered = false)
        repeat(80) { stage.frame(16) }
    }

    /** Where the translation of the line reading [main] is drawn. */
    private fun translation(style: LyricMotionStyle, main: String, sub: String, list: Boolean): Box {
        if (style == LyricMotionStyle.CLASSIC) {
            val b = compose.onNodeWithText(sub, useUnmergedTree = true).fetchSemanticsNode().boundsInRoot
            return Box(b.left.toInt(), b.top.toInt(), b.right.toInt(), b.bottom.toInt())
        }
        val node = compose.onNodeWithText(main, useUnmergedTree = true)
        val laid = mutableListOf<TextLayoutResult>()
        node.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(laid) }
        val b = node.fetchSemanticsNode().boundsInRoot
        val dp = compose.activity.resources.displayMetrics.density
        val pad = if (list) 9 * dp else 0f
        val side = if (list) 6 * dp else 0f
        return Box(
            (b.left + side).toInt(), (b.top + pad + laid.first().size.height + 4 * dp).toInt(),
            (b.right - side).toInt(), (b.bottom - pad).toInt(),
        )
    }

    private fun light(p: Int) = SceneLightness.luminance(p).toDouble()
    private fun ratio(a: Double, b: Double) = (maxOf(a, b) + 0.05) / (minOf(a, b) + 0.05)
    private fun List<Double>.at(share: Double) = sorted()[((size - 1) * share).toInt()]

    /**
     * [core] is the sRGB value at the heart of the letters; [ring] and [wide] those right about them (within 1.5 dp)
     * and 6 dp out, [far] that of the page in the same rows further than 8 dp from any letter. All of green.
     */
    private class Reading(
        val core: Double, val ring: Double, val wide: Double, val far: Double,
        val byRing: Double, val byWide: Double, val byFar: Double,
    )

    private fun read(dark: Bitmap, bright: Bitmap, box: Box): Reading {
        fun green(x: Int, y: Int) = android.graphics.Color.green(dark.getPixel(box.left + x, box.top + y)).toDouble()
        val all = ArrayList<Double>(box.w * box.h)
        for (y in 0 until box.h) for (x in 0 until box.w) all += green(x, y)
        val ground = all.at(0.5)
        val peak = all.at(0.995)
        check(peak - ground > 40) { "no letters in the box: $ground..$peak" }
        fun cover(x: Int, y: Int) = (green(x, y) - ground) / (peak - ground)
        val ink = Array(box.h) { y -> BooleanArray(box.w) { x -> cover(x, y) > 0.15 } }
        // How many pixels off the nearest letter, along the longer side; 17 stands for further than 16.
        val off = Array(box.h) { IntArray(bright.width) { 17 } }
        for (y in 0 until box.h) for (x in 0 until box.w) {
            if (!ink[y][x]) continue
            for (j in maxOf(0, y - 16)..minOf(box.h - 1, y + 16)) {
                for (i in maxOf(0, box.left + x - 16)..minOf(bright.width - 1, box.left + x + 16)) {
                    val d = maxOf(kotlin.math.abs(j - y), kotlin.math.abs(i - box.left - x))
                    if (d < off[j][i]) off[j][i] = d
                }
            }
        }
        val core = ArrayList<Int>()
        val ring = ArrayList<Int>()
        val wide = ArrayList<Int>()
        val far = ArrayList<Int>()
        for (y in 0 until box.h) for (x in 0 until bright.width) {
            val p = bright.getPixel(x, box.top + y)
            val inBox = x >= box.left && x < box.right
            if (inBox && cover(x - box.left, y) >= 0.75) core += p
            when (off[y][x]) {
                in 1..3 -> ring += p
                in 11..13 -> wide += p
                17 -> far += p
            }
        }
        fun value(of: List<Int>) = of.map { android.graphics.Color.green(it).toDouble() }.at(0.5)
        val letters = core.map(::light).at(0.5)
        // Against the lighter of what lies there.
        fun by(of: List<Int>) = ratio(letters, of.map(::light).at(0.9))
        return Reading(value(core), value(ring), value(wide), value(far), by(ring), by(wide), by(far))
    }

    private fun beforeReadings(): Map<String, List<Double>> = mapOf(
        "open classic current" to listOf(238.0, 217.0, 228.0, 1.15),
        "open soft-band current" to listOf(210.0, 153.0, 144.0, 1.55),
        "open lift current" to listOf(231.0, 153.0, 144.0, 1.89),
        "open afterglow current" to listOf(208.0, 153.0, 144.0, 1.52),
        "open line-wave current" to listOf(231.0, 153.0, 144.0, 1.89),
        "open pair current" to listOf(222.0, 96.0, 89.0, 4.08),
        "open focus current" to listOf(231.0, 153.0, 144.0, 1.89),
        "list classic current" to listOf(233.0, 135.0, 140.0, 2.84),
        "list classic next" to listOf(204.0, 141.0, 146.0, 2.01),
        "list soft-band current" to listOf(212.0, 134.0, 139.0, 2.37),
        "list soft-band next" to listOf(212.0, 143.0, 145.0, 2.15),
        "list lift current" to listOf(233.0, 134.0, 139.0, 2.89),
        "list lift next" to listOf(212.0, 143.0, 145.0, 2.15),
        "list afterglow current" to listOf(210.0, 134.0, 139.0, 2.32),
        "list afterglow next" to listOf(212.0, 143.0, 145.0, 2.15),
        "list line-wave current" to listOf(233.0, 134.0, 139.0, 2.89),
        "list line-wave next" to listOf(212.0, 143.0, 145.0, 2.15),
        "list pair current" to listOf(233.0, 134.0, 139.0, 2.89),
        "list pair next" to listOf(212.0, 142.0, 146.0, 2.15),
        "list focus current" to listOf(233.0, 134.0, 139.0, 2.89),
        "list focus next" to listOf(212.0, 142.0, 146.0, 2.15),
    )

    @Test
    fun aPictureThatFailsToLoadIsNotTakenForLight() {
        var source by mutableStateOf(cover("light", 0xFFF4F1EA.toInt()))
        var light = false
        compose.setContent {
            SceneBackground(source, SceneMode.PLAYER, dark = true, onLightScene = { light = it })
        }
        fun until(wanted: Boolean) {
            var tries = 0
            while (light != wanted && tries++ < 300) {
                Thread.sleep(10)
                compose.waitForIdle()
            }
            assertEquals(wanted, light)
        }
        until(true)
        source = SceneSource.User(File(compose.activity.cacheDir, "gone.png"))
        until(false)
    }

    @Test
    fun onlyATranslationIsMadeStrongerNotARomanisation() {
        val word = LyricWord("灯火", 1_000, 9_000)
        fun lines(translation: String, roman: String) =
            listOf(LyricLine(1_000, 9_000, "灯火", translation = translation, roman = roman, timed = true, words = listOf(word)))
        val text = "evening wind blows"
        stage.lines = lines(text, "")
        stage.scene = cover("dark", 0xFF101418.toInt())
        stage.stage = PlayerStageStyle.SCENE
        stage.open("classic", 5_000)
        show(cover("light", 0xFFF4F1EA.toInt()), true)
        val same = mutableListOf<String>()
        for (list in listOf(false, true)) {
            if (list) {
                stage.prefs = stage.prefs.copy(motionStyle = "classic")
                repeat(30) { stage.frame(16) }
                compose.onNodeWithText(text).performSemanticsAction(SemanticsActions.OnClick)
                repeat(60) { stage.frame(16) }
            }
            for (style in listOf(LyricMotionStyle.CLASSIC, LyricMotionStyle.SOFT_BAND)) {
                stage.prefs = stage.prefs.copy(motionStyle = style.id)
                fun drawn(of: List<LyricLine>): IntArray {
                    stage.lines = of
                    stage.seek(5_000)
                    repeat(60) { stage.frame(16) }
                    val box = translation(style, "灯火", text, list)
                    val out = IntArray(box.w * box.h)
                    stage.picture().getPixels(out, 0, box.w, box.left, box.top, box.w, box.h)
                    return out
                }
                if (drawn(lines(text, "")).contentEquals(drawn(lines("", text)))) same += "list=$list ${style.id}"
            }
        }
        assertEquals(emptyList<String>(), same)
    }

    private fun keep(bitmap: Bitmap, name: String) {
        if (out.isEmpty()) return
        File(out).mkdirs()
        File(out, "$name.png").outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    @Test
    fun theTranslationReadsOnALightCover() {
        val long = previewLines.first { it.startMs <= 10_500 && it.endMs > 10_500 }
        val next = previewLines[previewLines.indexOf(long) + 1]
        val dark = cover("dark", 0xFF101418.toInt())
        val bright = cover("bright", 0xFFF4F1EA.toInt())
        stage.scene = dark
        stage.stage = PlayerStageStyle.SCENE
        stage.open("classic", 10_500)
        val report = StringBuilder("place style line core ring wide far | contrast:ring wide far\n")
        val low = mutableListOf<String>()
        // As this test read them before there was anything for light scenes: letters, ring, 6 dp out, contrast by the ring.
        val BEFORE: Map<String, List<Double>> = beforeReadings()
        for (list in listOf(false, true)) {
            val place = if (list) "list" else "open"
            if (list) {
                stage.prefs = stage.prefs.copy(motionStyle = "classic")
                repeat(30) { stage.frame(16) }
                compose.onNodeWithText(long.translation, useUnmergedTree = false)
                    .performSemanticsAction(SemanticsActions.OnClick)
                repeat(60) { stage.frame(16) }
            }
            val lines = if (list) listOf("current" to long, "next" to next) else listOf("current" to long)
            val shots = HashMap<String, Bitmap>()
            for ((which, scene) in listOf("dark" to dark, "bright" to bright)) {
                show(scene, which == "bright")
                for (style in LyricMotionStyle.entries) {
                    stage.prefs = stage.prefs.copy(motionStyle = style.id)
                    stage.seek(10_500)
                    repeat(60) { stage.frame(16) }
                    val shot = stage.picture().copy(Bitmap.Config.ARGB_8888, false)
                    keep(shot, "$which-$place-${style.ordinal}-${style.id}")
                    if (which == "dark") {
                        shots[style.id] = shot
                        // A second of it played, for a light-scene change to be seen not to have touched it.
                        if (out.isNotEmpty()) repeat(30) { n ->
                            stage.play(32)
                            keep(stage.picture(), "dark-$place-${style.ordinal}-${style.id}-play%02d".format(n))
                        }
                        stage.playing = false
                        continue
                    }
                    for ((name, line) in lines) {
                        // 双行接唱 keeps only the line to come beside the one sung.
                        val box = translation(style, line.text, line.translation, list)
                        val r = read(shots.getValue(style.id), shot, box)
                        val key = "$place ${style.id} $name"
                        report.append(
                            "%s %.0f %.0f %.0f %.0f | %.2f %.2f %.2f\n".format(
                                key, r.core, r.ring, r.wide, r.far, r.byRing, r.byWide, r.byFar,
                            ),
                        )
                        if (out.isNotEmpty()) File(out, "boxes.txt").appendText("$key ${box.left} ${box.top} ${box.right} ${box.bottom}\n")
                        val before = BEFORE[key]
                        if (before == null) {
                            low += "$key: nothing to compare with"
                            continue
                        }
                        val (core, ring, wide, byRing) = before
                        // Never dimmer than it was.
                        if (r.core < core - 1) low += "$key: letters ${r.core} from $core"
                        // A very light shadow: a quarter off right about the letters at most, next to nothing 6 dp out.
                        if (r.ring < ring * 0.75) low += "$key: ring ${r.ring} from $ring"
                        if (r.wide < wide * 0.93) low += "$key: 6 dp out ${r.wide} from $wide"
                        // And the line being sung reads better than it did.
                        if (name == "current" && r.byRing < byRing * 1.1) low += "$key: contrast %.2f from %.2f".format(r.byRing, byRing)
                    }
                }
            }
        }
        println(report)
        if (out.isNotEmpty()) File(out, "contrast.txt").writeText(report.toString())
        assertTrue(low.joinToString("\n"), low.isEmpty())
    }
}
