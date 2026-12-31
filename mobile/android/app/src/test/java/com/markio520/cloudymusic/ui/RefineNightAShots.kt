package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.test.core.app.ApplicationProvider
import com.markio520.cloudymusic.data.docs.BundledDoc
import com.markio520.cloudymusic.data.docs.BundledDocs
import com.markio520.cloudymusic.data.docs.Changelog
import com.markio520.cloudymusic.data.update.UpdateCheckResult
import com.markio520.cloudymusic.data.update.UpdateInstallProgress
import com.markio520.cloudymusic.data.update.UpdateManifest
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/**
 * Night pass A: scrolled 更新日志 and the lyric style sheet. Writes only into $CLOUDY_NIGHTA/<variant>
 * (nothing without it). Not part of the app.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
open class RefineNightAShots {
    protected open val variant = "light"

    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui get() = screen.compose
    @get:Rule val outputDir = object : org.junit.rules.ExternalResource() {
        private var previous: String? = null
        override fun before() {
            previous = System.getProperty("cloudy.shots")
            System.setProperty("cloudy.shots", System.getenv("CLOUDY_NIGHTA")?.let { "$it/$variant" }.orEmpty())
        }
        override fun after() {
            previous?.let { System.setProperty("cloudy.shots", it) } ?: System.clearProperty("cloudy.shots")
        }
    }

    private fun load() { repeat(5) { screen.settle(); Thread.sleep(100) } }
    private fun show(content: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(if (variant == "dark") ThemePreference.DARK else ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) { content() }
            }
        }
        load()
    }
    private fun popup(name: String) = screen.shot(name, ShadowDialog.getLatestDialog().window!!.decorView)
    private fun page(name: String) = screen.shot(name)
    private fun doc(d: BundledDoc) = kotlinx.coroutines.runBlocking { BundledDocs.read(ApplicationProvider.getApplicationContext<Application>(), d) }

    @Test fun changelogScrolled() {
        val entries = (9 downTo 1).map { com.markio520.cloudymusic.data.docs.ChangelogEntry("1.$it.0", listOf("排序面板改为单列", "下载页支持批量删除", "修复部分歌词不滚动的问题")) }
        show { ChangelogScreen(entries, {}) }; page("changelog-top")
        ui.onNode(hasScrollToIndexAction()).performTouchInput { swipeUp() }; load(); page("changelog-scrolled")
    }
    @Test fun lyricSheet() {
        show {
            androidx.compose.runtime.CompositionLocalProvider(com.markio520.cloudymusic.ui.components.LocalReduceMotion provides true) {
                LyricsSettingsScreen(LyricsUserPrefs(), {}, {}, {}, {}, {})
            }
        }
        ui.onAllNodesWithText("歌词动效").onFirst().performClick(); load(); popup("lyric-default")
        ui.onAllNodesWithText("柔光", substring = true).onFirst().performClick(); load(); popup("lyric-picked")
    }
}

class RefineNightADarkShots : RefineNightAShots() {
    override val variant = "dark"
}

@Config(qualifiers = "zh-rCN-w320dp-h640dp-port-xhdpi", fontScale = 1.4f)
class RefineNightABigShots : RefineNightAShots() {
    override val variant = "big"
}
