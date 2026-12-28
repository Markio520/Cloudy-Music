package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.*
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.SyncConflictNotice
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.screens.ConnectedConflictNotice
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.contrastRatio
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishDailyConflictActionTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    // Different Long ids with identical low bits. No server, account or database.
    private val first = SyncConflictNotice(1L, "通勤歌单的顺序有变化", "已保留手机上的修改。", 1L)
    private val second = SyncConflictNotice(0x1_0000_0001L, "收藏同步冲突", "另一台设备也修改了收藏。", 2L)
    private var notices by mutableStateOf(listOf(first, second))
    private val calls = mutableListOf<Long>()
    private var dismissing by mutableStateOf(emptySet<Long>())

    private fun show(theme: ThemePreference) {
        ui.setContent {
            CloudyMusicTheme(theme) {
                LazyColumn(
                    modifier = Modifier.fillMaxSize().background(CloudyTheme.colors.background),
                    contentPadding = PaddingValues(20.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    items(notices, key = { it.id }) { notice ->
                        ConnectedConflictNotice(notice, dismissing = notice.id in dismissing) { calls.add(it) }
                    }
                }
            }
        }
        screen.settle()
    }

    private fun layout(node: SemanticsNodeInteraction): TextLayoutResult {
        val results = mutableListOf<TextLayoutResult>()
        node.assertIsDisplayed().performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(results) }
        return results.single()
    }

    private fun action(index: Int) = ui.onAllNodesWithText("知道了")[index]

    private fun verifyTargets(theme: ThemePreference, name: String) {
        show(theme)
        screen.shot("A-connected-conflict-$name")
        val actions = ui.onAllNodesWithText("知道了").assertCountEquals(2)
        val bounds = listOf(first, second).mapIndexed { i, notice ->
            val target = actions[i].assertHasClickAction().assertIsDisplayed()
            val rect = target.fetchSemanticsNode().boundsInRoot
            val summary = ui.onNodeWithText(notice.summary, useUnmergedTree = true)
            val detail = ui.onNodeWithText(notice.detail, useUnmergedTree = true)
            val label = layout(ui.onAllNodesWithText("知道了", useUnmergedTree = true)[i])
            println("$name id=${notice.id} rect=$rect")
            assertEquals(1, label.lineCount)
            assertEquals(3, label.getLineEnd(0, visibleEnd = true))
            assertFalse(label.isLineEllipsized(0))
            for (node in listOf(summary, detail)) {
                val text = layout(node)
                assertFalse(text.isLineEllipsized(text.lineCount - 1))
                assertFalse(rect.overlaps(node.fetchSemanticsNode().boundsInRoot))
            }
            target.assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp)
            target.assert(SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Button))
            rect
        }
        assertTrue(bounds.toString(), bounds[0].bottom < bounds[1].top)
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun narrowLight() = verifyTargets(ThemePreference.LIGHT, "320-light-140")

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun narrowDark() = verifyTargets(ThemePreference.DARK, "320-dark-140")

    @Test @Config(qualifiers = "zh-rCN-w280dp-h640dp-port-mdpi", fontScale = 1.4f)
    fun veryNarrow() = verifyTargets(ThemePreference.LIGHT, "280-light-140")

    @Test @Config(qualifiers = "zh-rCN-w412dp-h880dp-port-mdpi")
    fun regularWidth() = verifyTargets(ThemePreference.LIGHT, "412-light-100")

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun actionTextContrastsWithTheRenderedCard() {
        show(ThemePreference.LIGHT)
        val rect = action(0).fetchSemanticsNode().boundsInRoot
        val ink = layout(ui.onAllNodesWithText("知道了", useUnmergedTree = true)[0]).layoutInput.style.color
        val background = ui.runOnIdle {
            val page = ui.activity.window.decorView
            val bitmap = Bitmap.createBitmap(page.width, page.height, Bitmap.Config.ARGB_8888)
            try {
                page.draw(Canvas(bitmap))
                Color(bitmap.getPixel(rect.right.toInt() - 2, rect.center.y.toInt()))
            } finally {
                bitmap.recycle()
            }
        }
        val ratio = contrastRatio(ink.compositeOver(background), background)
        println("conflict action contrast=$ratio")
        assertTrue("contrast=$ratio", ratio >= 4.5)
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun rapidTapsWhileWaitingForParentRemovalOnlyDismissTheIntendedIdOnce() {
        show(ThemePreference.DARK)
        action(1).performTouchInput { click(); advanceEventTime(50); click() }
        screen.settle()
        assertEquals(listOf(second.id), calls)
        notices = listOf(first)
        ui.onNodeWithText(second.detail).assertDoesNotExist()
        action(0).performTouchInput { click() }
        screen.settle()
        assertEquals(listOf(second.id, first.id), calls)
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun busyLocksOnlyOneIdAndFailureAllowsImmediateRetry() {
        show(ThemePreference.LIGHT)
        action(0).performSemanticsAction(SemanticsActions.OnClick)
        dismissing = setOf(first.id)
        action(0).assertIsNotEnabled().performTouchInput { click() }
        action(1).assertIsEnabled().performSemanticsAction(SemanticsActions.OnClick)
        assertEquals(listOf(first.id, second.id), calls)
        dismissing = emptySet()
        action(0).assertIsEnabled().performSemanticsAction(SemanticsActions.OnClick)
        assertEquals(listOf(first.id, second.id, first.id), calls)
    }

    @Test @Config(qualifiers = "zh-rCN-w320dp-h720dp-port-mdpi", fontScale = 1.4f)
    fun removalOfFirstCardDoesNotStealTheNextCardsAction() {
        show(ThemePreference.LIGHT)
        ui.onNodeWithText(first.summary).performTouchInput { click() }
        assertTrue(calls.isEmpty())
        action(0).performSemanticsAction(SemanticsActions.OnClick)
        notices = listOf(second)
        ui.onNodeWithText(first.summary).assertDoesNotExist()
        ui.onNodeWithText(second.summary).assertIsDisplayed()
        action(0).performSemanticsAction(SemanticsActions.OnClick)
        assertEquals(listOf(first.id, second.id), calls)
    }
}
