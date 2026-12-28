package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.MutableState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.LifecycleRegistry
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.SwipeRevealState
import com.markio520.cloudymusic.ui.components.SwipeSongRow
import com.markio520.cloudymusic.ui.components.rememberMissingCover
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "w320dp-h720dp-xhdpi")
class SwipeArtworkTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose

    @Test
    fun aTransientCoverErrorRetriesOnceOnResumeAndNeverOnInitialRegistration() {
        val owner = object : LifecycleOwner {
            override val lifecycle = LifecycleRegistry(this)
        }
        lateinit var failed: MutableState<Boolean>
        compose.runOnUiThread { owner.lifecycle.currentState = Lifecycle.State.RESUMED }
        compose.setContent {
            CompositionLocalProvider(LocalLifecycleOwner provides owner) {
                failed = rememberMissingCover("content://synthetic/permission")
            }
        }
        compose.runOnIdle { failed.value = true }
        compose.runOnIdle {
            assertEquals(true, failed.value)
            owner.lifecycle.currentState = Lifecycle.State.STARTED
            owner.lifecycle.currentState = Lifecycle.State.RESUMED
        }
        compose.runOnIdle { assertEquals(false, failed.value) }
    }

    @Test
    fun swipingKeepsOneRowOpenAndDisablingClosesItEvenInReducedMotion() {
        val state = SwipeRevealState()
        val enabled = mutableStateOf(true)
        val reduced = mutableStateOf(false)
        val actions = mutableListOf<String>()
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                CompositionLocalProvider(LocalReduceMotion provides reduced.value) {
                    Column {
                        for (key in listOf("first", "second")) {
                            SwipeSongRow(
                                key, state, false, { actions += key }, {}, {},
                                Modifier.fillMaxWidth().height(56.dp).testTag(key),
                                enabled = enabled.value, endInset = 18.dp,
                            ) {
                                CoverArt("", 42.dp, seed = key)
                            }
                        }
                    }
                }
            }
        }
        compose.onNodeWithText("下一首").assertDoesNotExist()
        compose.onNodeWithTag("first").performTouchInput { swipeLeft() }
        compose.onNodeWithText("下一首").assertIsDisplayed()
        compose.runOnIdle { assertEquals("first", state.openKey) }
        compose.onNodeWithTag("second").performTouchInput { swipeLeft() }
        compose.onNodeWithText("下一首").assertIsDisplayed().performClick()
        compose.runOnIdle {
            assertEquals(listOf("second"), actions)
            assertNull(state.openKey)
            state.openKey = "first"
        }
        compose.onNodeWithText("下一首").assertIsDisplayed().performSemanticsAction(SemanticsActions.OnClick) { click ->
            click()
            click()
        }
        compose.runOnIdle {
            assertEquals(listOf("second", "first"), actions)
            assertNull(state.openKey)
            reduced.value = true
            state.openKey = "first"
        }
        compose.onNodeWithText("喜欢").assertIsDisplayed()
        compose.runOnIdle { enabled.value = false }
        compose.onNodeWithText("喜欢").assertDoesNotExist()
        compose.runOnIdle { assertNull(state.openKey) }
    }
}
