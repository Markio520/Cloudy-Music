package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.SceneBackground
import com.markio520.cloudymusic.ui.components.SceneMode
import java.io.File
import kotlin.math.abs
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Follow the composited pixel under the lyrics as the white picture leaves. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w320dp-h640dp-port-mdpi")
class PolishPlayerShadeTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose

    private fun source(name: String, color: Int?): SceneSource {
        val file = File(ui.activity.cacheDir, "shade-$name.png")
        if (color == null) {
            file.writeBytes(byteArrayOf(1, 2, 3))
        } else {
            val picture = Bitmap.createBitmap(160, 320, Bitmap.Config.ARGB_8888)
            picture.eraseColor(color)
            file.outputStream().use { check(picture.compress(Bitmap.CompressFormat.PNG, 100, it)) }
            picture.recycle()
        }
        return SceneSource.User(file)
    }

    private fun transition(name: String, damaged: Boolean = false, reduced: Boolean = false) {
        var target by mutableStateOf(source("bright", Color.WHITE))
        val next = source(name, if (damaged) null else Color.BLACK)
        ui.setContent {
            CompositionLocalProvider(LocalReduceMotion provides reduced) {
                SceneBackground(target, SceneMode.PLAYER, dark = true)
            }
        }
        screen.settle()
        val page = ui.activity.window.decorView
        val image = Bitmap.createBitmap(page.width, page.height, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(image)
        fun sample() = ui.runOnIdle {
            page.draw(canvas)
            Color.red(image.getPixel(image.width / 2, image.height / 4))
        }
        try {
            ui.waitUntil(10_000) { sample() > 80 }
            screen.settle()
            ui.mainClock.autoAdvance = false
            val initial = sample()
            assertTrue("Expected shaded white, got $initial", initial in 85..121)
            screen.shot("B-shade-$name-0")
            ui.runOnIdle { target = next }
            val frames = mutableListOf<Int>()
            // Decode is asynchronous. Start capturing on the first changed frame, not
            // a fixed interval after sending the request. Only the test clock moves.
            ui.waitUntil(10_000) {
                screen.settle()
                ui.mainClock.advanceTimeByFrame()
                screen.settle()
                val value = sample()
                if (frames.isNotEmpty() || abs(value - initial) > 2) {
                    frames += value
                    if (frames.size == 1) screen.shot("B-shade-$name-1")
                    if (frames.size == 8) screen.shot("B-shade-$name-mid")
                }
                frames.size >= 28
            }
            screen.shot("B-shade-$name-2")
            println("shade $name initial=$initial frames=$frames")
            assertTrue("Did not reach the dark destination: $frames", frames.last() < 25)
            assertTrue("Outgoing scene lost its shade: $frames", frames.all { it <= initial + 2 })
            if (reduced) assertTrue("Unexpected intermediate frames: $frames", frames.all { it < 25 })
            else assertTrue("Expected a gradual fade: $frames", frames.any { it in 30..80 })
        } finally {
            image.recycle()
            ui.mainClock.autoAdvance = true
        }
    }

    @Test fun whiteToBlackKeepsOutgoingShade() = transition("black")
    @Test fun whiteToDecodeFailureKeepsOutgoingShade() = transition("failed", damaged = true)
    @Test fun reducedMotionGoesDirectlyToDark() = transition("reduced", reduced = true)
}
