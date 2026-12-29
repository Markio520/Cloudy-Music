package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.view.LayoutInflater
import android.view.View
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.ProgressBar
import androidx.test.core.app.ApplicationProvider
import com.markio520.cloudymusic.R
import org.junit.Assert.assertTrue
import org.junit.Assert.assertEquals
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
    fun shortcutsHaveFourDistinctVectorIcons() {
        val icons = mutableSetOf<Int>()
        app.resources.getXml(R.xml.shortcuts).use { xml ->
            while (xml.next() != XmlPullParser.END_DOCUMENT) {
                if (xml.eventType != XmlPullParser.START_TAG || xml.name != "shortcut") continue
                val icon = xml.getAttributeResourceValue("http://schemas.android.com/apk/res/android", "icon", 0)
                assertTrue(app.getDrawable(icon) is android.graphics.drawable.VectorDrawable)
                icons += icon
            }
        }
        assertEquals(4, icons.size)
    }

    @Test
    fun widgetLayoutsUseDayNightProgressAndVectorHeart() {
        for (layout in listOf(R.layout.widget_cloudy_small, R.layout.widget_cloudy_medium, R.layout.widget_cloudy_large)) {
            val view = LayoutInflater.from(app).inflate(layout, FrameLayout(app), false)
            val progress = view.findViewById<ProgressBar>(R.id.widget_progress)
            assertEquals(app.getColor(R.color.widget_accent), progress.progressTintList?.defaultColor)
            if (layout == R.layout.widget_cloudy_large) {
                val heart = view.findViewById<ImageButton>(R.id.widget_btn_fav)
                assertTrue(heart.drawable is android.graphics.drawable.VectorDrawable)
                assertTrue(app.getDrawable(R.drawable.widget_heart_filled) is android.graphics.drawable.VectorDrawable)
            }
        }
    }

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
