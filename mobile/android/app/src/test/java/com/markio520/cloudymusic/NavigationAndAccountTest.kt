package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.PairOutcome
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MainTab
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.MusicPage
import com.markio520.cloudymusic.ui.screens.passwordError
import com.markio520.cloudymusic.ui.validCloudAddress
import org.junit.Assert.*
import org.junit.Test

class NavigationAndAccountTest {
    @Test fun nestedOverlaysReturnToSearchWithoutLosingLibraryFilter() {
        val search = MainUiState(libraryQuery = "album", searchQuery = "title").push(AppOverlay.SEARCH)
        val detail = search.push(AppOverlay.PLAYLIST_DETAIL).copy(activePlaylist = PlaylistItem("id", "demo"))
        val cloud = detail.push(AppOverlay.SETTINGS).push(AppOverlay.PRIVATE_CLOUD)
        assertEquals(AppOverlay.SETTINGS, cloud.pop().activeOverlay)
        assertEquals(detail, cloud.pop().pop())
        assertEquals(search, detail.pop())
        assertEquals(search, search.push(AppOverlay.SEARCH))
        assertEquals(AppOverlay.NONE, search.pop().pop().activeOverlay)
    }

    @Test fun bottomBarHasFourTabsAroundTheNowPlayingDisc() {
        assertEquals(listOf(MainTab.HOME, MainTab.LIBRARY, MainTab.SEARCH, MainTab.MINE), MainTab.entries.toList())
        assertEquals(MainTab.HOME, MainUiState().selectedTab)
    }

    @Test fun switchingTabsDropsSubPagesOfThePreviousTab() {
        val detail = MainUiState().selectTab(MainTab.LIBRARY)
            .push(AppOverlay.PLAYLIST_DETAIL).copy(activePlaylist = PlaylistItem("id", "demo"))
            .push(AppOverlay.MUSIC_DETAIL).copy(musicPages = listOf(MusicPage.Artist("a")))
        val search = detail.selectTab(MainTab.SEARCH)
        assertEquals(MainTab.SEARCH, search.selectedTab)
        assertEquals(AppOverlay.NONE, search.activeOverlay)
        assertNull(search.activePlaylist)
        assertTrue(search.musicPages.isEmpty())
        assertTrue(search.isSearchVisible)
        assertFalse(search.selectTab(MainTab.MINE).isSearchVisible)
        assertTrue(MainUiState().push(AppOverlay.SEARCH).isSearchVisible)
        assertFalse(search.push(AppOverlay.SETTINGS).isSearchVisible)
    }

    @Test fun backPopsSubPagesThenReturnsHomeThenLetsTheAppClose() {
        val home = MainUiState()
        assertFalse(home.canNavigateBack)
        assertEquals(home, home.navigateBack())

        val mine = home.selectTab(MainTab.MINE)
        val settings = mine.push(AppOverlay.SETTINGS).push(AppOverlay.PRIVATE_CLOUD)
        assertTrue(settings.canNavigateBack)
        val afterOne = settings.navigateBack()
        assertEquals(AppOverlay.SETTINGS, afterOne.activeOverlay)
        assertEquals(MainTab.MINE, afterOne.selectedTab)
        val tabRoot = afterOne.navigateBack()
        assertEquals(mine, tabRoot)
        assertTrue(tabRoot.canNavigateBack)
        val backHome = tabRoot.navigateBack()
        assertEquals(MainTab.HOME, backHome.selectedTab)
        assertFalse(backHome.canNavigateBack)

        // Sub-pages opened on 首页 still pop before the app may close.
        val homeDetail = home.push(AppOverlay.DAILY)
        assertTrue(homeDetail.canNavigateBack)
        assertEquals(home, homeDetail.navigateBack())

        // Folder / source browsers relocated into 我的 pop back to their host page.
        val folders = mine.push(AppOverlay.SCAN_MANAGE).push(AppOverlay.LIBRARY_FOLDERS)
        assertEquals(AppOverlay.SCAN_MANAGE, folders.navigateBack().activeOverlay)
    }

    @Test fun losingAuthorizationLeavesLocalContentAlone() {
        val device = CloudDevice("https://cloud.invalid", "fixture", "test")
        val offline = MainUiState(playlists = listOf(PlaylistItem("a", "local")), favoriteKeys = setOf("a"))
        val online = offline.copy(cloudDevice = device, firstJoinPrompt = PairOutcome(device), lastSyncAt = 123, isSyncing = true)
        assertEquals(offline, online.disconnected())
    }

    @Test fun validateCredentialsBeforeSubmittingTheForm() {
        assertFalse(validCloudAddress("https://"))
        assertFalse(validCloudAddress("https://user@cloud.invalid"))
        assertFalse(validCloudAddress("http://cloud.invalid"))
        assertTrue(validCloudAddress("https://cloud.invalid/cloud"))
        assertTrue(validCloudAddress("http://127.0.0.1:8080"))
        assertNotNull(passwordError(" ", "12345678"))
        assertNotNull(passwordError("user", "1234567"))
        assertNull(passwordError("user", "12345678"))
    }
}
