package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performTouchInput
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.PlayerStageStyle
import java.io.File
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.ParameterizedRobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The sample of preview.json played on the player page, frame by frame. With CLOUDY_FRAMES the frames are kept,
 * as docs/architecture/lyric-motion.md's comparison wants them; without it only that each scene plays through.
 */
@RunWith(ParameterizedRobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h560dp-port-xhdpi")
class LyricMotionFramesTest(private val style: LyricMotionStyle) {
    companion object {
        @JvmStatic
        @ParameterizedRobolectricTestRunner.Parameters(name = "{0}")
        fun styles() = lyricStyles()
    }

    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val stage = LyricStage(screen)
    private val out = System.getenv("CLOUDY_FRAMES").orEmpty()
    private val frames = JSONArray()
    private var seen = 0
    private var began = 0L

    private fun keep(scene: String) {
        seen++
        if (out.isEmpty()) return
        val name = "%04d.webp".format(seen)
        stage.save(File(out, "${style.id}/$scene/$name"), width = 640)
        frames.put(JSONObject().put("file", name).put("wall_ms", stage.wall - began).put("media_ms", stage.media.toLong()))
    }

    private fun finish(scene: String) {
        if (out.isEmpty()) return
        val dir = File(out, "${style.id}/$scene")
        val size = android.graphics.BitmapFactory.Options().apply { inJustDecodeBounds = true }
        android.graphics.BitmapFactory.decodeFile(File(dir, "0001.webp").path, size)
        File(dir, "manifest.json").writeText(
            JSONObject().put("platform", "android").put("style", style.id).put("scene", scene).put("fps", 30)
                .put("width", size.outWidth).put("height", size.outHeight).put("frames", frames).toString(1),
        )
    }

    /** 30 a second, without drifting: 33, 33, 34 ms. */
    private var carried = 0
    private fun tick(scene: String) {
        val ms = if (carried++ % 3 == 2) 34L else 33L
        // As a phone draws it: two frames of the clock for one kept.
        stage.frame(ms / 2)
        stage.frame(ms - ms / 2)
        keep(scene)
    }

    @Test
    fun flow() {
        val scene = lyricPreview.getJSONObject("scenes").getJSONObject("flow")
        stage.prefs = LyricsUserPrefs()
        stage.stage = PlayerStageStyle.LYRICS
        stage.open(style.id, scene.getLong("from"))
        began = stage.wall
        keep("flow")
        stage.playing = true
        val count = if (out.isEmpty()) 30 else ((scene.getLong("to") - scene.getLong("from")) * 30 / 1000).toInt()
        repeat(count) { tick("flow") }
        finish("flow")
        assertTrue(seen > count)
    }

    @Test
    fun events() {
        val scene = lyricPreview.getJSONObject("scenes").getJSONObject("events")
        stage.open(style.id, scene.getLong("start"))
        began = stage.wall
        keep("events")
        val steps = scene.getJSONArray("steps")
        val bar = screen.compose.onNodeWithContentDescription("播放进度")
        for (i in 0 until steps.length()) {
            val step = steps.getJSONObject(i)
            val count = (step.optLong("ms") * 30 / 1000).toInt().let { if (out.isEmpty()) minOf(it, 4) else it }
            when (step.getString("do")) {
                "play" -> stage.playing = true
                "pause" -> stage.playing = false
                "seek" -> stage.seek(step.getLong("to"))
                "drag" -> {
                    val to = step.getLong("to") / 20_000f
                    bar.performTouchInput {
                        down(centerLeft.copy(x = width * 0.3f))
                        moveTo(center.copy(x = width * to))
                    }
                }
                "cancel" -> bar.performTouchInput { cancel() }
            }
            repeat(count) { tick("events") }
        }
        finish("events")
        assertTrue(stage.seeks.toString(), stage.seeks.isEmpty())
    }
}
