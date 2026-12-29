package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.activity.ComponentDialog
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.height
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.height
import androidx.core.graphics.Insets
import androidx.core.view.WindowInsetsCompat
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.LocalMessageHosts
import com.markio520.cloudymusic.ui.components.MessageHosts
import com.markio520.cloudymusic.ui.components.PageMessages
import com.markio520.cloudymusic.ui.components.messageOffset
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h800dp-xhdpi")
class CloudySheetTest {
    private val screen = ComposeScreen()
    private val compose = screen.compose

    @get:Rule
    val rules = screen.rules

    private val dialog get() = ShadowDialog.getLatestDialog() as ComponentDialog

    private fun back() {
        compose.runOnUiThread { dialog.onBackPressedDispatcher.onBackPressed() }
        screen.settle()
    }

    private fun shown(text: String) = compose.onAllNodesWithText(text).fetchSemanticsNodes().size

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h480dp-port-mdpi", fontScale = 2f)
    fun insetMenusScrollAndLongConfirmationsKeepTheirActionsVisible() {
        var confirming by mutableStateOf(false)
        var saved = false
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                if (!confirming) {
                    CloudyMenuSheet(true, {}) {
                        repeat(4) { i ->
                            CloudyMenuItem("第 ${i + 1} 项，显示更多播放选项", CloudyIcons.Play, { confirming = true })
                        }
                    }
                } else {
                    CloudyDialog(
                        title = "确认修改这张歌单的播放顺序？", subtitle = "保留当前播放位置。".repeat(30),
                        onDismissRequest = {}, confirmLabel = "确认", onConfirm = { saved = true },
                    ) {}
                }
            }
        }
        screen.settle()
        val first = compose.onNodeWithText("第 1 项，显示更多播放选项").getUnclippedBoundsInRoot()
        assertTrue("menu bounds $first", first.left >= 12.dp && first.right <= 308.dp)
        compose.onNodeWithText("第 4 项，显示更多播放选项").performScrollTo().assertIsDisplayed().performClick()
        screen.settle()
        compose.onNodeWithText("取消").assertIsDisplayed()
        compose.onNodeWithText("确认").assertIsDisplayed().performClick()
        assertTrue(saved)
    }

    @Test
    fun backIsRefusedWhileTheFormIsSending() {
        var open by mutableStateOf(true)
        var sending by mutableStateOf(true)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                if (open) CloudySheet(onDismiss = { open = false }, canDismiss = { !sending }) { Text("表单") }
            }
        }
        screen.settle()
        back()
        assertTrue("提交时按返回不能关", open)
        assertEquals(1, shown("表单"))
        sending = false
        screen.settle()
        back()
        assertFalse(open)
    }

    @Test
    fun backLeavesTheSubPanelBeforeTheSheet() {
        var open by mutableStateOf(true)
        var sub by mutableStateOf(true)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                if (open) CloudySheet(onDismiss = { open = false }, onBack = { sub.also { sub = false } }) { Text(if (sub) "子页" else "菜单") }
            }
        }
        screen.settle()
        back()
        assertTrue(open)
        assertEquals(1, shown("菜单"))
        back()
        assertFalse(open)
    }

    @Test
    fun messageShowsOnceOnTheTopmostSheet() {
        val hosts = MessageHosts()
        var first by mutableStateOf(true)
        var second by mutableStateOf(true)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CompositionLocalProvider(LocalMessageHosts provides hosts) {
                    Box(Modifier.fillMaxSize()) {
                        PageMessages(hosts, Modifier.align(Alignment.BottomCenter))
                        if (first) CloudySheet(onDismiss = { first = false }) { Text("第一层", Modifier.height(300.dp)) }
                        if (second) CloudySheet(onDismiss = { second = false }) { Text("第二层", Modifier.height(160.dp)) }
                    }
                }
            }
        }
        screen.settle()
        CoroutineScope(Dispatchers.Main).launch { hosts.snackbar.showSnackbar("已复制歌词") }
        compose.mainClock.advanceTimeBy(500)
        assertEquals("只显示一次", 1, shown("已复制歌词"))
        screen.shot("弹层-提示在弹层上方", dialog.window!!.decorView, *popups())
        second = false
        compose.mainClock.advanceTimeBy(500)
        assertEquals("上层关掉后由下层接着显示", 1, shown("已复制歌词"))
        first = false
        compose.mainClock.advanceTimeBy(500)
        assertEquals("都关掉后回到页面", 1, shown("已复制歌词"))
        assertTrue(hosts.isTop(null))
    }

    private fun popups() = android.view.inspector.WindowInspector.getGlobalWindowViews()
        .filter { it.javaClass.simpleName == "PopupLayout" }.toTypedArray()

    @Test
    fun messageStaysAboveTheSheetAndOnScreen() {
        assertEquals(IntOffset(200, 576), messageOffset(700, 720, IntSize(320, 100), 24))
        assertEquals(IntOffset(200, 24), messageOffset(60, 720, IntSize(320, 100), 24))
    }

    @Test
    fun keyboardDoesNotEatTheFormHeight() {
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CloudyDialog(title = "编辑", onDismissRequest = {}, confirmLabel = "保存", onConfirm = {}) {
                    Column(Modifier.testTag("正文").weight(1f, fill = false).verticalScroll(rememberScrollState())) {
                        repeat(12) { CloudyTextField(value = "第 $it 项", onValueChange = {}, placeholder = "") }
                    }
                }
            }
        }
        screen.settle()
        val density = compose.density.density
        compose.runOnUiThread {
            val insets = WindowInsetsCompat.Builder()
                .setInsets(WindowInsetsCompat.Type.ime(), Insets.of(0, 0, 0, (300 * density).toInt()))
                .setVisible(WindowInsetsCompat.Type.ime(), true)
                .build()
            dialog.window!!.decorView.dispatchApplyWindowInsets(insets.toWindowInsets())
        }
        screen.settle()
        val body = compose.onNodeWithTag("正文").getUnclippedBoundsInRoot().height
        assertTrue("键盘 300dp 时正文只有 $body", body >= 240.dp)
        val save = compose.onNodeWithText("保存").getUnclippedBoundsInRoot()
        assertTrue("按钮要在键盘上方：${save.bottom}", save.bottom <= 500.dp)
        screen.shot("弹层-键盘打开", dialog.window!!.decorView)
    }
}
