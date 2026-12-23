package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.PairOutcome
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MainUiState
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
