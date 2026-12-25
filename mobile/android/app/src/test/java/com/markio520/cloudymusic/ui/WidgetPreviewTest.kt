package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.view.LayoutInflater
import android.view.View
import android.widget.FrameLayout
import androidx.test.core.app.ApplicationProvider
import com.markio520.cloudymusic.R
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.xmlpull.v1.XmlPullParser
import java.io.File

/**
 * Android 11 and older show `previewImage` in the widget picker. The pictures in res/drawable-nodpi are what this
 * test draws from the real layouts into $CLOUDY_SHOTS; draw and copy them again when a layout changes.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "xxhdpi")
class WidgetPreviewTest {
    private val app = ApplicationProvider.getApplicationContext<Application>()

    @Test
    fun everySizeHasAPreviewPicture() {
        draw("widget_preview_small", R.layout.widget_cloudy_small, 160, 60)
        draw("widget_preview_medium", R.layout.widget_cloudy_medium, 320, 72)
        draw("widget_preview_large", R.layout.widget_cloudy_large, 320, 146)
        listOf(R.xml.widget_cloudy_small_info, R.xml.widget_cloudy_medium_info, R.xml.widget_cloudy_large_info).forEach { info ->
            app.resources.getXml(info).use { xml ->
                while (xml.eventType != XmlPullParser.START_TAG) xml.next()
                val picture = xml.getAttributeResourceValue("http://schemas.android.com/apk/res/android", "previewImage", 0)
                assertTrue(app.resources.getResourceEntryName(info), picture != 0 && app.getDrawable(picture) != null)
            }
        }
    }

    private fun draw(name: String, layout: Int, widthDp: Int, heightDp: Int) {
        val dir = System.getProperty("cloudy.shots").orEmpty().ifEmpty { return }
        val density = app.resources.displayMetrics.density
        val width = (widthDp * density).toInt()
        val height = (heightDp * density).toInt()
        val view = LayoutInflater.from(app).inflate(layout, FrameLayout(app), false)
        view.measure(
            View.MeasureSpec.makeMeasureSpec(width, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(height, View.MeasureSpec.EXACTLY),
        )
        view.layout(0, 0, width, height)
        val bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        view.draw(Canvas(bitmap))
        File(dir).mkdirs()
        File(dir, "$name.png").outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }
}
