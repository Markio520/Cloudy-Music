package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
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
    fun sameAlbumTitlesKeepTheirLocalMediaIdsAcrossRestoration() {
        val pages = listOf(null, 31L, 47L, 0L, -2L).map { MusicPage.Album("同名", "同艺人", it) }
        val before = MainUiState(overlayStack = pages.map { AppOverlay.MUSIC_DETAIL }, musicPages = pages)
        assertEquals(pages.take(3) + listOf(pages.first(), pages.first()), before.throughRestart().musicPages)
        val legacy = """{"tab":"HOME","pages":[{"page":"MUSIC_DETAIL","album":"同名","by":"同艺人"}]}"""
        assertEquals(listOf(pages.first()), MainUiState().restoreNavigation(legacy).musicPages)
    }

    @Test
    fun localOnlySearchStaysLocalWhenThePageReturns() {
        val saved = MainUiState(searchQuery = "本机", searchScope = SearchScope.LOCAL).push(AppOverlay.SEARCH)
        val after = saved.throughRestart()
        assertEquals(SearchScope.LOCAL, after.searchScope)
        assertEquals("本机", after.searchQuery)
        assertEquals(saved.overlayStack, after.overlayStack)
        val legacy = """{"tab":"HOME","search":"旧状态","pages":[]}"""
        assertEquals("旧状态", MainUiState().restoreNavigation(legacy).searchQuery)
        assertEquals(SearchScope.LOCAL, saved.restoreNavigation(legacy).searchScope)
    }

    @Test
    fun brokenStateIsIgnored() {
        assertEquals(MainUiState(), MainUiState().restoreNavigation(null))
        assertEquals(MainUiState(), MainUiState().restoreNavigation("{"))
        assertEquals(MainUiState(), MainUiState().restoreNavigation("""{"tab":"没有这一页","pages":[]}"""))
    }
}
