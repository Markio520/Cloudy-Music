package com.markio520.cloudymusic.ui

import android.app.Application
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.PlayerStageStyle
import java.io.File
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.ParameterizedRobolectricTestRunner
import org.robolectric.annotation.Config

/** The moments that tell the styles apart. With CLOUDY_LOOK the pictures are kept. */
@RunWith(ParameterizedRobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h560dp-port-xhdpi")
class LyricMotionLookTest(private val style: LyricMotionStyle) {
    companion object {
        @JvmStatic
        @ParameterizedRobolectricTestRunner.Parameters(name = "{0}")
        fun styles() = lyricStyles()
    }

    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val stage = LyricStage(screen)
    private val out = System.getenv("CLOUDY_LOOK").orEmpty()

    private fun keep(name: String) {
        if (out.isNotEmpty()) stage.save(File(out, "$name-${style.ordinal}-${style.id}.png"))
    }

    private fun moments(kind: String, vararg at: Long) {
        stage.open(style.id, at.first() - 300)
        for (ms in at) {
            // Played up to, as it is seen.
            stage.playing = false
            stage.seek(maxOf(0, ms - 300))
            repeat(40) { stage.frame(16) }
            stage.play(300)
            keep("$kind-$ms")
        }
    }

    @Test
    fun list() = moments("list", 1_000, 3_400, 4_920)

    @Test
    fun headline() {
        stage.stage = PlayerStageStyle.SCENE
        moments("scene", 1_000, 3_400, 4_920)
    }
}
