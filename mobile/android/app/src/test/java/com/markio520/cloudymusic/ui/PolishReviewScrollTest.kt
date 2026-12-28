package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.screens.rememberLibraryScroll
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishReviewScrollTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules

    @Test
    fun filterSurvivesDetailAndLoadingButNotANewQuery() {
        val compose = screen.compose
        var detail by mutableStateOf(false)
        var loading by mutableStateOf(false)
        var query by mutableStateOf("同名")
        lateinit var state: LazyListState
        compose.setContent {
            val pages = rememberSaveableStateHolder()
            if (!detail) pages.SaveableStateProvider("library") {
                state = rememberLibraryScroll("songs", loading, filtering = true, query = query)
                LazyColumn(state = state, modifier = Modifier.height(240.dp)) {
                    items(if (loading) 1 else 10000) { Box(Modifier.height(48.dp)) }
                }
            }
        }
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(7982)
        compose.runOnIdle {
            assertEquals(7982, state.firstVisibleItemIndex)
            detail = true
        }
        compose.runOnIdle {
            loading = true
            detail = false
        }
        compose.runOnIdle {
            assertEquals(0, state.firstVisibleItemIndex)
            loading = false
        }
        compose.runOnIdle {
            assertEquals(7982, state.firstVisibleItemIndex)
            query = "另一首"
        }
        compose.runOnIdle { assertEquals(0, state.firstVisibleItemIndex) }
    }
}
