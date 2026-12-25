package com.markio520.cloudymusic

import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.launch
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.cancel
import kotlinx.coroutines.Job
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CompletableDeferred
import com.markio520.cloudymusic.ui.screens.displayBase
import com.markio520.cloudymusic.ui.screens.pairingInvite
import com.markio520.cloudymusic.ui.outliveForm
import com.markio520.cloudymusic.ui.PendingLoginContext
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.PairOutcome
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MainTab
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.MusicPage
import com.markio520.cloudymusic.ui.screens.passwordError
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
        assertNotNull(passwordError(" ", "12345678"))
        assertNotNull(passwordError("user", "1234567"))
        assertNull(passwordError("user", "12345678"))
    }

    @Test fun loginSecretsAreNotPrinted() {
        val secret = "s3cret-value"
        val limit = PendingLoginContext("https://cloud.invalid", "user", secret)
        val state = MainUiState(cloudDevice = CloudDevice("https://cloud.invalid", secret, "lib"), pendingLoginContext = limit)
        for (printed in listOf(
            state, com.markio520.cloudymusic.core.CoreResult(true, PairOutcome(CloudDevice("https://cloud.invalid", secret, "lib"))),
            com.markio520.cloudymusic.core.PendingApprovalMeta("a", "device", secret, 1, 1, 2),
            com.markio520.cloudymusic.core.ApprovalPollOutcome("approved", token = secret),
        )) assertFalse(printed.toString(), printed.toString().contains(secret))
    }

    @Test fun pairingCodeOrLinkIsFoundInCopiedText() {
        assertEquals("482913", pairingInvite("我的配对码是 482913，5 分钟内有效"))
        assertEquals("https://cloud.invalid/x#abcdef", pairingInvite("打开 https://cloud.invalid/x#abcdef 加入"))
        assertEquals("https://cloud.invalid#register-0a1b", pairingInvite(" https://cloud.invalid#register-0a1b\n"))
        assertEquals("http://127.0.0.1:8080#123456", pairingInvite("http://127.0.0.1:8080#123456"))
        val lan = "https://192.168.1.5:19763/pin/${"a_-9".repeat(10)}abc#${"0f".repeat(24)}"
        assertEquals(lan, pairingInvite(lan))
        assertEquals("https://192.168.1.5:19763", displayBase(lan.substringBefore('#')))
        assertEquals("", pairingInvite("电话 13800138000"))
        assertEquals("", pairingInvite("https://cloud.invalid/"))
    }

    @Test fun aRequestEndsAlsoWhenItsFormIsClosed() = runBlocking {
        val page = CoroutineScope(Job() + Dispatchers.Unconfined)
        val answer = CompletableDeferred<String>()
        val late = mutableListOf<String>()
        val form = launch(Dispatchers.Unconfined) { page.outliveForm(late::add) { answer.await() } }
        form.cancelAndJoin()
        answer.complete("密码已修改")
        page.coroutineContext[Job]!!.children.forEach { it.join() }
        assertEquals(listOf("密码已修改"), late)

        // With the form still open only the form shows the result.
        assertEquals("ok", page.outliveForm(late::add) { "ok" })
        assertEquals(1, late.size)
        page.cancel()
    }
}
