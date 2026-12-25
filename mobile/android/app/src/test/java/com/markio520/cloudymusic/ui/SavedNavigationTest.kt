package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.model.PlaylistItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class SavedNavigationTest {
    private fun MainUiState.throughRestart() = MainUiState().restoreNavigation(saveNavigation())

    @Test
    fun pagesComeBackInOrder() {
        var before = MainUiState().selectTab(MainTab.MINE).copy(searchQuery = "晴天")
        before = before.push(AppOverlay.SMART_PLAYLISTS)
        before = before.copy(overlayStack = before.overlayStack + AppOverlay.MUSIC_DETAIL, musicPages = before.musicPages + MusicPage.Album("叶惠美", "周杰伦"))
        before = before.openDetail(PlaylistItem(id = "p1", name = "通勤"), emptyList(), null)
        val after = before.throughRestart()
        assertEquals(before.selectedTab, after.selectedTab)
        assertEquals("晴天", after.searchQuery)
        assertEquals(before.overlayStack, after.overlayStack)
        assertEquals(before.musicPages, after.musicPages)
        assertEquals("p1", after.activePlaylist?.id)
        assertEquals("通勤", after.activePlaylist?.name)
    }

    @Test
    fun everyMusicPageAndLastingListSurvives() {
        val pages = listOf(MusicPage.Artist("甲"), MusicPage.Auto(AutoSmartPlaylistType.entries.first()), MusicPage.Custom("c1"))
        var st = MainUiState()
        pages.forEach { st = st.copy(overlayStack = st.overlayStack + AppOverlay.MUSIC_DETAIL, musicPages = st.musicPages + it) }
        st = st.openDetail(null, emptyList(), VirtualCollection("virtual_likes", "我喜欢的音乐", "", "", emptyList()))
        val after = st.throughRestart()
        assertEquals(pages, after.musicPages)
        assertEquals("virtual_likes", after.activeCollection?.id)
    }

    @Test
    fun aListOfTheMomentEndsTheTrail() {
        val st = MainUiState().push(AppOverlay.DAILY)
            .openDetail(null, emptyList(), VirtualCollection("folder", "某个文件夹", "", "", emptyList()))
            .push(AppOverlay.SETTINGS)
        val after = st.throughRestart()
        assertEquals(listOf(AppOverlay.DAILY), after.overlayStack)
        assertNull(after.activeCollection)
    }

    @Test
    fun brokenStateIsIgnored() {
        assertEquals(MainUiState(), MainUiState().restoreNavigation(null))
        assertEquals(MainUiState(), MainUiState().restoreNavigation("{"))
        assertEquals(MainUiState(), MainUiState().restoreNavigation("""{"tab":"没有这一页","pages":[]}"""))
    }
}
