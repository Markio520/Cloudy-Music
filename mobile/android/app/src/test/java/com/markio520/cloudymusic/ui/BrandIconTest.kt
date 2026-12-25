package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Path
import android.graphics.drawable.AdaptiveIconDrawable
import android.graphics.drawable.Drawable
import androidx.test.core.app.ApplicationProvider
import com.markio520.cloudymusic.R
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import java.io.File
import kotlin.math.abs
import kotlin.math.hypot

/** The Android icon is Cloudy's own logo: compared with the images of the repository. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class BrandIconTest {
    private val app = ApplicationProvider.getApplicationContext<Application>()
    private val repo = generateSequence(File("").absoluteFile) { it.parentFile }.first { File(it, "icon/main.go").exists() }

    private fun draw(size: Int, vararg layers: Drawable): Bitmap =
        Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888).also { bitmap ->
            val canvas = Canvas(bitmap)
            layers.forEach { it.setBounds(0, 0, size, size); it.draw(canvas) }
        }

    private fun official(path: String, size: Int) =
        Bitmap.createScaledBitmap(BitmapFactory.decodeFile(File(repo, path).path), size, size, true)

    /** Average difference per channel, 0..255, inside the middle [part] of the square. */
    private fun difference(a: Bitmap, b: Bitmap, part: Float): Double {
        val from = (a.width * (1 - part) / 2).toInt()
        val range = from until a.width - from
        var sum = 0L
        for (y in range) for (x in range) {
            val p = a.getPixel(x, y)
            val q = b.getPixel(x, y)
            sum += abs(Color.red(p) - Color.red(q)) + abs(Color.green(p) - Color.green(q)) + abs(Color.blue(p) - Color.blue(q))
        }
        return sum / 3.0 / (range.count().toDouble() * range.count())
    }

    @Test
    fun inAppArtIsTheOfficialLogo() {
        val light = draw(256, app.getDrawable(R.drawable.ic_cloudy_brand_light)!!)
        assertTrue(difference(light, official("icon/AppIcon.icon/Assets/cloudy.png", 256), 1f) < 2)
        // The dark brand image has rounded corners and a margin, the in-app art is full bleed: same scale first.
        val dark = draw(236, app.getDrawable(R.drawable.ic_cloudy_brand_dark)!!)
        val brand = Bitmap.createBitmap(official("internal/app/brand/icon-gradient-dark.png", 256), 10, 10, 236, 236)
        assertTrue(difference(dark, brand, 0.8f) < 2)
    }

    @Test
    fun launcherIconIsAdaptiveWithTheLogoInsideTheSafeZone() {
        val icon = app.getDrawable(R.mipmap.ic_launcher) as AdaptiveIconDrawable
        assertNotNull("主题图标需要单色层", icon.monochrome)
        val size = 432
        val mark = draw(size, icon.foreground)
        for (y in 0 until size) for (x in 0 until size) if (Color.alpha(mark.getPixel(x, y)) > 8) {
            assertTrue("($x,$y) 超出安全区", hypot(x - size / 2.0, y - size / 2.0) <= size * 33 / 108.0)
        }
        assertTrue("C 的缺口透出底色", Color.alpha(mark.getPixel((size * 0.62).toInt(), size / 2)) == 0)
        val shown = Bitmap.createBitmap(draw(size, icon.background, icon.foreground), size / 6, size / 6, size * 2 / 3, size * 2 / 3)
        assertTrue(difference(shown, official("icon/AppIcon.icon/Assets/cloudy.png", size * 2 / 3), 1f) < 2)
        preview(shown, icon.monochrome!!)
    }

    private fun preview(shown: Bitmap, monochrome: Drawable) {
        val dir = System.getProperty("cloudy.shots").orEmpty().ifEmpty { return }
        val s = shown.width.toFloat()
        val circle = Path().apply { addCircle(s / 2, s / 2, s / 2, Path.Direction.CW) }
        val square = Path().apply { addRoundRect(0f, 0f, s, s, s * 0.22f, s * 0.22f, Path.Direction.CW) }
        fun save(name: String, mask: Path, layer: Bitmap) {
            val out = Bitmap.createBitmap(shown.width + 40, shown.height + 40, Bitmap.Config.ARGB_8888)
            Canvas(out).run {
                drawColor(Color.rgb(120, 140, 160))
                translate(20f, 20f)
                clipPath(mask)
                drawBitmap(layer, 0f, 0f, null)
            }
            File(dir).mkdirs()
            File(dir, "$name.png").outputStream().use { out.compress(Bitmap.CompressFormat.PNG, 100, it) }
        }
        save("图标-圆形遮罩", circle, shown)
        save("图标-方形遮罩", square, shown)
        val themed = Bitmap.createBitmap(shown.width, shown.height, Bitmap.Config.ARGB_8888)
        Canvas(themed).run {
            drawColor(Color.rgb(214, 227, 255))
            translate(-s / 4, -s / 4)
            monochrome.setTint(Color.rgb(16, 48, 96))
            monochrome.setBounds(0, 0, (s * 1.5f).toInt(), (s * 1.5f).toInt())
            monochrome.draw(this)
        }
        save("图标-主题图标", circle, themed)
    }
}
