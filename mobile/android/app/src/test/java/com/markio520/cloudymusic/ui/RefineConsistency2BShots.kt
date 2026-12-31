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
 * Style check of 扫码, the 关于 pages and the update popups. Writes only into $CLOUDY_CONSB/<variant>
 * (nothing without it). Not part of the app.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
open class RefineConsistency2BShots {
    protected open val variant = "light"

    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui get() = screen.compose
    @get:Rule val outputDir = object : org.junit.rules.ExternalResource() {
        private var previous: String? = null
        override fun before() {
            previous = System.getProperty("cloudy.shots")
            System.setProperty("cloudy.shots", System.getenv("CLOUDY_CONSB")?.let { "$it/$variant" }.orEmpty())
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

    @Test fun about() { show { AboutScreen("1.0.0", UpdateUiState.UpToDate, {}, {}, {}, {}, {}, {}, {}, {}) }; page("about") }
    @Test fun licenses() {
        show { LicensesScreen(doc(BundledDoc.LICENSE), doc(BundledDoc.CREDITS), {}) }; page("licenses")
        ui.onAllNodesWithText("版权声明").onFirst().performClick(); load(); page("licenses-credits")
    }
    @Test fun privacy() { show { LegalDocScreen("隐私政策", doc(BundledDoc.PRIVACY), {}) }; page("privacy") }
    @Test fun terms() { show { LegalDocScreen("用户协议", doc(BundledDoc.TERMS), {}) }; page("terms") }
    @Test fun changelog() { show { ChangelogScreen(Changelog.parse(doc(BundledDoc.CHANGELOG).orEmpty()), {}) }; page("changelog") }
    /** No camera off-device, so this is the frame around the preview in its 「打不开相机」 state. */
    @Test fun scanner() { show { QrScannerScreen({}, {}) }; page("scanner") }

    private val manifest = UpdateManifest(1, "app", 99, "1.2.0", 26, "universal", "https://example.org/a.apk", 38_000_000L, "0".repeat(64), "0".repeat(64),
        listOf("排序面板改为单列，右上角切换正序 / 倒序", "下载页支持批量删除", "修复部分歌词不滚动的问题"), emptyList())
    @Test fun updateAvailable() { show { UpdateAvailableDialog(UpdateCheckResult.Available(manifest, true, null), {}, {}) }; popup("update-available") }
    @Test fun updateDownloading() { show { UpdateProgressDialog(UpdateInstallProgress.Downloading(14_000_000L, 38_000_000L), {}) }; popup("update-downloading") }
    @Test fun updateFailed() { show { UpdateProgressDialog(UpdateInstallProgress.Failed("下载中断，请检查网络和剩余空间"), {}) }; popup("update-failed") }
}

class RefineConsistency2BDarkShots : RefineConsistency2BShots() {
    override val variant = "dark"
}

@Config(qualifiers = "zh-rCN-w320dp-h640dp-port-xhdpi", fontScale = 1.4f)
class RefineConsistency2BBigShots : RefineConsistency2BShots() {
    override val variant = "big"
}
