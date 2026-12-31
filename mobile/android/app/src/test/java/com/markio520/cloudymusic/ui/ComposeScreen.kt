package com.markio520.cloudymusic.ui

import android.app.Application
import android.content.ComponentName
import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Looper
import android.view.View
import androidx.activity.ComponentActivity
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.test.core.app.ApplicationProvider
import org.junit.rules.RuleChain
import org.junit.rules.TestRule
import org.junit.rules.TestWatcher
import org.junit.runner.Description
import org.robolectric.Shadows.shadowOf
import java.io.File

/**
 * Compose tests on the JVM: `@RunWith(RobolectricTestRunner::class) @Config(sdk = [35], application = Application::class)`
 * plus `val screen = ComposeScreen(); @get:Rule val rules = screen.rules`.
 */
class ComposeScreen {
    val compose = createAndroidComposeRule<ComponentActivity>()

    val rules: TestRule = RuleChain.outerRule(object : TestWatcher() {
        override fun starting(description: Description) {
            val app = ApplicationProvider.getApplicationContext<Application>()
            shadowOf(app.packageManager).addActivityIfNotPresent(ComponentName(app, ComponentActivity::class.java))
        }
    }).around(compose)

    fun settle() {
        repeat(3) {
            shadowOf(Looper.getMainLooper()).idle()
            compose.waitForIdle()
        }
    }

    /** Writes what is on screen (page, then the windows above it) to $CLOUDY_SHOTS/[name].png; no-op without it. */
    fun shot(name: String, vararg above: View) {
        val dir = System.getProperty("cloudy.shots").orEmpty().ifEmpty { return }
        settle()
        compose.runOnUiThread {
            val page = compose.activity.window.decorView
            val bitmap = Bitmap.createBitmap(page.width, page.height, Bitmap.Config.ARGB_8888)
            val canvas = Canvas(bitmap)
            page.draw(canvas)
            above.forEach { view ->
                val at = IntArray(2).also(view::getLocationOnScreen)
                canvas.save()
                canvas.translate(at[0].toFloat(), at[1].toFloat())
                view.draw(canvas)
                canvas.restore()
            }
            File(dir).mkdirs()
            File(dir, "$name.png").outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
        }
    }
}

/**
 * For the generators of the "before" pictures: they write only into $CLOUDY_NOW (nothing without it),
 * and put cloudy.shots back afterwards, so a full test run cannot overwrite them or the current shots.
 */
class BeforeShotsDir : org.junit.rules.ExternalResource() {
    private var previous: String? = null
    override fun before() {
        previous = System.getProperty("cloudy.shots")
        System.setProperty("cloudy.shots", System.getenv("CLOUDY_NOW").orEmpty())
    }
    override fun after() {
        previous?.let { System.setProperty("cloudy.shots", it) } ?: System.clearProperty("cloudy.shots")
    }
}
