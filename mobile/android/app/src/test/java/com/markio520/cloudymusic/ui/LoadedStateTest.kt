package com.markio520.cloudymusic.ui

import android.app.Application
import android.app.SearchManager
import android.content.Intent
import android.net.Uri
import android.provider.MediaStore
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import com.markio520.cloudymusic.ui.screens.rememberDownloadClick
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withContext
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class LoadedStateTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules

    @Test fun switchingInputRetiresTheOldResultAndIgnoresItsDelayedCompletion() {
        var key by mutableStateOf("a")
        val old = CompletableDeferred<String>()
        val fresh = CompletableDeferred<String>()
        screen.compose.setContent {
            val input = key
            val value by rememberLoaded("loading", input) {
                when (input) {
                    "a" -> "initial"
                    "b" -> withContext(NonCancellable) { old.await() }
                    else -> fresh.await()
                }
            }
            Text(value)
        }
        screen.settle()
        screen.compose.onNodeWithText("initial").assertIsDisplayed()
        screen.compose.runOnIdle { key = "b" }
        screen.settle()
        screen.compose.onNodeWithText("loading").assertIsDisplayed()
        screen.compose.runOnIdle { key = "c" }
        screen.settle()
        fresh.complete("current")
        screen.settle()
        old.complete("late")
        screen.settle()
        screen.compose.onNodeWithText("current").assertIsDisplayed()
        screen.compose.onNodeWithText("late").assertDoesNotExist()
    }

    @Test fun systemSearchReadsOnlyABoundedTextQuery() {
        val intent = Intent(MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH).apply {
            data = Uri.parse("content://example/ignored")
        }
        assertNull(mediaSearchQuery(intent))
        for (input in listOf("  ", "x".repeat(257), "ab\nc")) {
            assertNull(mediaSearchQuery(intent.putExtra(SearchManager.QUERY, input)))
        }
        assertEquals("本地曲目", mediaSearchQuery(intent.putExtra(SearchManager.QUERY, " 本地曲目 ")))
        assertNull(mediaSearchQuery(intent.setAction(Intent.ACTION_VIEW)))
    }

    @Test fun leavingAndReenteringCompletedDownloadsCannotReviveAnEarlierClick() {
        var completed by mutableStateOf(true)
        val waits = List(3) { CompletableDeferred<Unit>() }
        val started = mutableListOf<Int>()
        val played = mutableListOf<Int>()
        lateinit var select: (Int) -> Unit
        screen.compose.setContent {
            if (completed) {
                select = rememberDownloadClick { index ->
                    started.add(index)
                    waits[index].await()
                    played.add(index)
                }
            }
        }
        screen.settle()
        screen.compose.runOnIdle { select(0) }
        screen.settle()
        screen.compose.runOnIdle { completed = false }
        screen.settle()
        screen.compose.runOnIdle { completed = true }
        screen.settle()
        screen.compose.runOnIdle { select(1) }
        screen.settle()
        screen.compose.runOnIdle { select(2) }
        screen.settle()
        waits.reversed().forEach { it.complete(Unit) }
        screen.settle()
        assertEquals(listOf(0, 1, 2), started)
        assertEquals(listOf(2), played)
    }
}
