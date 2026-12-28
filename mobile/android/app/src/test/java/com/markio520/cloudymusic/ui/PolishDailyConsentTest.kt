package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.platform.LocalViewConfiguration
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.click
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.screens.ConsentDialog
import com.markio520.cloudymusic.ui.screens.ConsentStep
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w640dp-h320dp-land-mdpi", fontScale = 1.4f)
class PolishDailyConsentTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    private val actions = mutableListOf<String>()
    private var saving by mutableStateOf(false)
    private var failed by mutableStateOf(false)
    private var timeout = 0L

    private fun show(initial: ConsentStep, reduce: Boolean = false) {
        var step by mutableStateOf(initial)
        ui.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                CompositionLocalProvider(LocalReduceMotion provides reduce) {
                    timeout = LocalViewConfiguration.current.doubleTapTimeoutMillis
                    ConsentDialog(
                        step,
                        onAgree = { actions.add("agree") },
                        onDisagree = { actions.add("decline"); step = ConsentStep.REQUIRED },
                        onExit = { actions.add("exit") },
                        onReview = { actions.add("review"); step = ConsentStep.WELCOME },
                        onOpenTerms = {}, onOpenPrivacy = {}, saving = saving, saveFailed = failed,
                    )
                }
            }
        }
        screen.settle()
    }

    // The two dialogs' button rows overlap at y=220..233 in the captured mdpi landscape fixture.
    // Hit the same point in the dialog root, never the centre of two different button rectangles.
    private fun touch(label: String, point: Offset, delay: Long = 50) {
        val node = ui.onNodeWithText(label).assertIsDisplayed()
        val bounds = node.fetchSemanticsNode().boundsInRoot
        assertTrue("$label $bounds at $point", bounds.contains(point))
        node.performTouchInput {
            advanceEventTime(delay)
            click(point - bounds.topLeft)
        }
        screen.settle()
    }

    @Test
    fun repeatedReviewTouchCannotGrantConsent() {
        show(ConsentStep.REQUIRED, reduce = true)
        val point = Offset(430f, 227f)
        touch("返回查看", point)
        touch("同意并继续", point)
        assertEquals(listOf("review"), actions)
        touch("同意并继续", point, timeout + 1)
        assertEquals(listOf("review", "agree"), actions)
    }

    @Test
    fun repeatedDeclineTouchCannotExit() {
        show(ConsentStep.WELCOME)
        val point = Offset(210f, 227f)
        touch("不同意", point)
        touch("退出", point)
        assertEquals(listOf("decline"), actions)
        touch("退出", point, timeout + 1)
        assertEquals(listOf("decline", "exit"), actions)
    }

    @Test
    fun semanticActivationStillWorksImmediatelyAndFailedSaveCanRetry() {
        show(ConsentStep.REQUIRED)
        touch("返回查看", Offset(430f, 227f))
        ui.onNodeWithText("同意并继续").performSemanticsAction(SemanticsActions.OnClick)
        assertEquals(listOf("review", "agree"), actions)
        saving = true
        ui.onNodeWithText("正在保存…").assertIsNotEnabled()
        ui.onNodeWithText("不同意").assertIsNotEnabled()
        failed = true
        saving = false
        ui.onNodeWithText("未能保存同意状态", substring = true).assertIsDisplayed()
        ui.onNodeWithText("同意并继续").performSemanticsAction(SemanticsActions.OnClick)
        assertEquals(listOf("review", "agree", "agree"), actions)
    }
}
