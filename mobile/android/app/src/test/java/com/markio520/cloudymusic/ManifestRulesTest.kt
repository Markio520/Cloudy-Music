package com.markio520.cloudymusic

import android.app.Application
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.net.Uri
import android.provider.MediaStore
import androidx.test.core.app.ApplicationProvider
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.xmlpull.v1.XmlPullParser

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ManifestRulesTest {
    private val app = ApplicationProvider.getApplicationContext<Application>()

    @Test
    fun nothingMovesToAnotherPhone() {
        assertEquals(0, app.applicationInfo.flags and ApplicationInfo.FLAG_ALLOW_BACKUP)
        val all = setOf(
            "root", "file", "database", "sharedpref", "external",
            "device_root", "device_file", "device_database", "device_sharedpref",
        )
        val excluded = mutableMapOf<String, MutableSet<String>>()
        app.resources.getXml(R.xml.data_extraction_rules).use { xml ->
            var section = ""
            while (xml.next() != XmlPullParser.END_DOCUMENT) {
                if (xml.eventType != XmlPullParser.START_TAG) continue
                if (xml.name == "exclude") {
                    assertEquals(".", xml.getAttributeValue(null, "path"))
                    excluded.getOrPut(section) { mutableSetOf() } += xml.getAttributeValue(null, "domain")
                } else section = xml.name
            }
        }
        assertEquals(mapOf("cloud-backup" to all, "device-transfer" to all), excluded)
    }

    @Test
    fun localVoiceSearchResolvesToTheMainActivity() {
        val intent = Intent(MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH)
            .addCategory(Intent.CATEGORY_DEFAULT)
            .setPackage(app.packageName)
        val activity = app.packageManager.resolveActivity(intent, 0)?.activityInfo
        assertEquals(MainActivity::class.java.name, activity?.name)
    }

    @Test
    fun playlistsOpenUnderTheTypesOtherAppsUse() {
        fun opens(action: String, type: String, name: String = "1") = app.packageManager.resolveActivity(
            Intent(action).setPackage(app.packageName).apply {
                if (action == Intent.ACTION_VIEW) setDataAndType(Uri.parse("content://files/$name"), type) else setType(type)
            }, 0,
        )
        listOf("audio/x-mpegurl", "text/csv", "application/json", com.markio520.cloudymusic.data.XLSX_MIME).forEach {
            assertNotNull(it, opens(Intent.ACTION_VIEW, it))
        }
        for (type in listOf("text/plain", "application/octet-stream")) {
            for (file in listOf("1", "notes.txt", "archive.bin", "file.csv.txt")) {
                assertNull("$type $file", opens(Intent.ACTION_VIEW, type, file))
            }
            for (file in listOf("list.m3u8", "list.m3u", "list.csv", "list.json", "list.xlsx")) {
                assertNotNull("$type $file", opens(Intent.ACTION_VIEW, type, file))
            }
        }
        listOf(Intent.ACTION_SEND, Intent.ACTION_SEND_MULTIPLE).forEach { action ->
            listOf("audio/mpeg", "audio/x-mpegurl", "text/csv", "application/octet-stream").forEach { assertNotNull("$action $it", opens(action, it)) }
            assertNull("普通文字分享不出现", opens(action, "text/plain"))
        }
    }
}
