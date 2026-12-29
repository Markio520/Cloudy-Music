package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.activity.BackEventCompat
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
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
    fun overlayVisitsRestoreTheRightTabAndScrollAfterCoveringAndRecreation() {
        val compose = screen.compose
        val restore = StateRestorationTester(compose)
        val artist = MusicPage.Artist("合成艺人")
        var page by mutableStateOf(MainUiState().pushMusicPage(artist))
        restore.setContent {
            NavigationPages(page, true, { page = page.navigateBack() }) {
                var tab by rememberSaveable { mutableStateOf("歌曲") }
                val list = rememberLazyListState()
                Column {
                    Text(tab, Modifier.clickable { tab = "专辑" })
                    LazyColumn(Modifier.height(240.dp), state = list) {
                        items(100) { index -> Text("第 $index 行", Modifier.height(48.dp)) }
                    }
                }
            }
        }
        compose.onNodeWithText("歌曲").performClick()
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(47)
        compose.runOnIdle { page = page.pushMusicPage(MusicPage.Album("合成专辑", artist.name)) }
        compose.onNodeWithText("歌曲").assertIsDisplayed()
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(21)
        compose.runOnIdle { page = page.pushMusicPage(artist) }
        compose.onNodeWithText("第 0 行").assertIsDisplayed()
        compose.runOnIdle { page = MainUiState().restoreNavigation(page.saveNavigation()) }
        restore.emulateSavedInstanceStateRestore()
        compose.runOnIdle { page = page.pop() }
        compose.onNodeWithText("第 21 行").assertIsDisplayed()
        compose.runOnIdle { page = page.pop() }
        compose.onNodeWithText("专辑").assertIsDisplayed()
        compose.onNodeWithText("第 47 行").assertIsDisplayed()
        compose.runOnIdle { page = page.pushMusicPage(MusicPage.Album("合成专辑", artist.name)) }
        compose.onNodeWithText("第 0 行").assertIsDisplayed()
    }

    @Test
    fun predictiveBackCancellationKeepsThePageAndCompletionPopsOnce() {
        val compose = screen.compose
        var page by mutableStateOf(MainUiState().push(AppOverlay.SETTINGS).push(AppOverlay.ABOUT))
        val start = page
        var pops = 0
        compose.setContent {
            NavigationPages(page, true, { key ->
                assertEquals(page.pageKey, key)
                pops++
                page = page.navigateBack()
            }) { Text(it.activeOverlay.name) }
        }
        val back = compose.activity.onBackPressedDispatcher
        fun swipe() = compose.runOnIdle {
            back.dispatchOnBackStarted(BackEventCompat(0f, 200f, 0f, BackEventCompat.EDGE_LEFT))
            back.dispatchOnBackProgressed(BackEventCompat(90f, 200f, 0.6f, BackEventCompat.EDGE_LEFT))
        }
        swipe()
        compose.runOnIdle { back.dispatchOnBackCancelled() }
        compose.onNodeWithText("ABOUT").assertIsDisplayed()
        assertEquals(start, page)
        swipe()
        compose.runOnIdle { back.onBackPressed() }
        compose.onNodeWithText("SETTINGS").assertIsDisplayed()
        assertEquals(start.pop(), page)
        assertEquals(1, pops)
    }

    @Test
    fun everyFolderKeepsItsOwnPositionWhenNavigatingBack() {
        val compose = screen.compose
        var folder by mutableStateOf("Music")
        lateinit var state: LazyListState
        compose.setContent {
            state = rememberLibraryScroll("folders", loading = false, filtering = false, folderPath = folder)
            LazyColumn(state = state, modifier = Modifier.height(240.dp)) {
                items(200) { Box(Modifier.height(48.dp)) }
            }
        }
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(70)
        compose.runOnIdle { folder = "Music/Child" }
        compose.runOnIdle { assertEquals(0, state.firstVisibleItemIndex) }
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(15)
        compose.runOnIdle { folder = "Music" }
        compose.runOnIdle {
            assertEquals(70, state.firstVisibleItemIndex)
            folder = "Music/Child"
        }
        compose.runOnIdle { assertEquals(15, state.firstVisibleItemIndex) }
    }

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
