package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.text.TextLayoutResult
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Widths, text sizes, writing and covers the lyric styles have to stay readable on. CLOUDY_LOOK keeps the pictures. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class LyricMotionMatrixTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val stage = LyricStage(screen)
    private val out = System.getenv("CLOUDY_LOOK").orEmpty()

    private fun line(at: Long, sub: String, vararg words: String) = LyricLine(
        at, at + words.size * 300L, words.joinToString("").trim(), translation = sub, timed = true,
        words = words.mapIndexed { i, w -> LyricWord(w, at + i * 300L, at + (i + 1) * 300L) },
    )

    private val tongues = listOf(
        line(0, "", "风", "停", "了", "，", "灯", "还", "亮", "着", "。"),
        line(4_000, "夜风里慢慢走回家", "夜", "風", "の", "中", "を", "ゆっ", "くり", "歩", "いて", "帰", "ろう"),
        line(8_000, "천천히", "천", "천", "히 ", "집", "으로 ", "걸", "어", "가"),
        line(12_000, "أمشي ببطء · 慢慢走回家", "أمشي ", "ببطء ", "إلى ", "البيت"),
        line(16_000, "", "Cafe\u0301 ", "au ", "lait ", "👩‍👧 ", "on a ", "👍🏽 ", "mor", "ning"),
        line(20_000, "混排", "Say ", "مرحبا ", "to ", "me"),
        line(24_000, "Fin", "终", "点"),
    )

    private fun look(name: String) {
        if (out.isNotEmpty()) stage.save(File(out, "$name.png"))
    }

    /** The line is all in sight, none of its letters cut off. */
    private fun readable(text: String, note: String) {
        val node = screen.compose.onNodeWithText(text).assertIsDisplayed()
        val laid = mutableListOf<TextLayoutResult>()
        node.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(laid) }
        val layout = laid.first()
        val last = layout.lineCount - 1
        assertTrue("$note: ${layout.lineCount} rows", layout.lineCount <= 4)
        for (row in 0..last) {
            assertTrue(note, layout.getLineLeft(row) >= -1 && layout.getLineRight(row) <= layout.size.width + 1)
        }
        val box = node.fetchSemanticsNode().boundsInRoot
        val page = screen.compose.activity.window.decorView
        assertTrue("$note: $box", box.top >= 0 && box.top + layout.size.height <= page.height)
        assertTrue("$note: $box", box.left >= 0 && box.right <= page.width)
    }

    private fun matrix(name: String, kind: PlayerStageStyle = PlayerStageStyle.LYRICS) {
        stage.stage = kind
        stage.open("soft-band", 10_500)
        val long = "把没有说完的话慢慢写进明天清晨的第一束光里"
        for (style in LyricMotionStyle.entries - LyricMotionStyle.CLASSIC) {
            stage.prefs = stage.prefs.copy(motionStyle = style.id)
            stage.lines = previewLines
            stage.seek(10_500)
            repeat(30) { stage.frame(16) }
            readable(long, "$name ${style.id}")
            look("$name-long-${style.ordinal}-${style.id}")
            stage.lines = tongues
            for (at in longArrayOf(6_000, 12_900, 17_200)) {
                stage.seek(at)
                repeat(30) { stage.frame(16) }
                val now = tongues.last { it.startMs <= at }
                readable(now.text, "$name ${style.id} at $at")
                look("$name-$at-${style.ordinal}-${style.id}")
            }
        }
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-xhdpi", fontScale = 1.0f) fun w320() = matrix("320-100")
    @Test @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-xhdpi", fontScale = 1.4f) fun w320Large() = matrix("320-140")
    @Test @Config(qualifiers = "zh-rCN-w360dp-h720dp-port-xhdpi", fontScale = 1.3f) fun w360Large() = matrix("360-130")
    @Test @Config(qualifiers = "zh-rCN-w412dp-h892dp-port-xhdpi", fontScale = 1.0f) fun w412() = matrix("412-100")
    @Test @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-xhdpi", fontScale = 1.0f) fun landscape() = matrix("land-100")
    @Test @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-xhdpi", fontScale = 1.4f) fun landscapeLarge() = matrix("land-140")
    @Test @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-xhdpi", fontScale = 1.4f) fun openStage320() = matrix("scene-320-140", PlayerStageStyle.SCENE)
    @Test @Config(qualifiers = "zh-rCN-w640dp-h320dp-land-xhdpi", fontScale = 1.0f) fun openStageLandscape() = matrix("scene-land", PlayerStageStyle.SCENE)

    private fun covers(name: String, color: Int, theme: ThemePreference) {
        val file = File(screen.compose.activity.cacheDir, "$name.png")
        val picture = Bitmap.createBitmap(200, 400, Bitmap.Config.ARGB_8888).apply { eraseColor(color) }
        file.outputStream().use { picture.compress(Bitmap.CompressFormat.PNG, 100, it) }
        stage.scene = SceneSource.User(file)
        stage.theme = theme
        stage.stage = PlayerStageStyle.SCENE
        stage.open("soft-band", 10_500)
        // The picture is decoded off the main thread.
        repeat(30) { Thread.sleep(10); stage.frame(16) }
        for (list in listOf(false, true)) {
            if (list) {
                screen.compose.onNodeWithText("把没有说完的话慢慢写进明天清晨的第一束光里").performSemanticsAction(SemanticsActions.OnClick)
                repeat(40) { stage.frame(16) }
            }
            for (style in LyricMotionStyle.entries - LyricMotionStyle.CLASSIC) {
                stage.prefs = stage.prefs.copy(motionStyle = style.id)
                stage.seek(10_500)
                repeat(30) { stage.frame(16) }
                look("cover-$name-${if (list) "list" else "open"}-${style.ordinal}-${style.id}")
                val at = screen.compose.onNodeWithText("把没有说完的话慢慢写进明天清晨的第一束光里").fetchSemanticsNode().boundsInRoot
                val shot = stage.picture()
                var most = 0
                var least = 255
                for (y in at.top.toInt() until at.bottom.toInt() step 2) for (x in at.left.toInt() until at.right.toInt() step 2) {
                    val v = android.graphics.Color.green(shot.getPixel(x, y))
                    most = maxOf(most, v)
                    least = minOf(least, v)
                }
                // Sung letters against what is behind them: 3:1 for large text.
                fun light(v: Int) = Math.pow(v / 255.0, 2.2)
                val ratio = (light(most) + 0.05) / (light(least) + 0.05)
                assertTrue("$name ${style.id} list=$list $ratio", ratio >= 3)
            }
        }
    }

    @Test @Config(qualifiers = "zh-rCN-w360dp-h640dp-port-xhdpi") fun brightCover() = covers("bright", 0xFFF4F1EA.toInt(), ThemePreference.LIGHT)
    @Test @Config(qualifiers = "zh-rCN-w360dp-h640dp-port-xhdpi") fun darkCover() = covers("dark", 0xFF101418.toInt(), ThemePreference.DARK)
}
