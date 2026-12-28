package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import com.markio520.cloudymusic.ui.components.SceneGradients
import com.markio520.cloudymusic.ui.components.sceneMask
import com.markio520.cloudymusic.ui.components.toBrush
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w320dp-h640dp-mdpi")
class SceneMaskTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules

    @Test
    fun transparentMaskPreservesTheSharpLayerOnASoftwareCanvas() {
        val compose = screen.compose
        compose.setContent {
            Box(Modifier.fillMaxSize().background(Color.Green)) {
                Box(Modifier.fillMaxSize().sceneMask(SceneGradients.homeBlurMaskNear.toBrush()).background(Color.Red))
                Box(Modifier.fillMaxSize().sceneMask(SceneGradients.homeBlurMaskFar.toBrush()).background(Color.Blue))
            }
        }
        screen.settle()
        compose.runOnUiThread {
            val page = compose.activity.window.decorView
            val image = Bitmap.createBitmap(page.width, page.height, Bitmap.Config.ARGB_8888)
            page.draw(Canvas(image))
            val top = image.getPixel(image.width / 2, image.height / 5)
            val bottom = image.getPixel(image.width / 2, image.height * 4 / 5)
            println("software scene mask top=${top.toUInt().toString(16)} bottom=${bottom.toUInt().toString(16)}")
            assertEquals(Color.Green.toArgb(), top)
            assertEquals(Color.Blue.toArgb(), bottom)
        }
    }
}
