package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertNotEquals
import org.junit.Test

class SavedNavigationTest {
    private fun MainUiState.throughRestart() = MainUiState().restoreNavigation(saveNavigation())

    @Test
    fun pagesComeBackInOrder() {
        var before = MainUiState().selectTab(MainTab.MINE).copy(searchQuery = "晴天")
        before = before.push(AppOverlay.SMART_PLAYLISTS)
        before = before.pushMusicPage(MusicPage.Album("叶惠美", "周杰伦"))
        before = before.openDetail(PlaylistItem(id = "p1", name = "通勤"), emptyList(), null)
        val after = before.throughRestart()
        assertEquals(before.selectedTab, after.selectedTab)
        assertEquals("晴天", after.searchQuery)
        assertEquals(before.overlayStack, after.overlayStack)
        assertEquals(before.overlayKeys, after.overlayKeys)
        assertEquals(before.musicPages, after.musicPages)
        assertEquals("p1", after.activePlaylist?.id)
        assertEquals("通勤", after.activePlaylist?.name)
    }

    @Test
    fun everyMusicPageAndLastingListSurvives() {
        val pages = listOf(MusicPage.Artist("甲"), MusicPage.Auto(AutoSmartPlaylistType.entries.first()), MusicPage.Custom("c1"))
        var st = MainUiState()
        pages.forEach { st = st.pushMusicPage(it) }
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
    fun repeatedVisitsHaveIndependentKeysAfterPopDeletionAndRestart() {
        val artist = MusicPage.Artist("合成艺人")
        val first = MainUiState().pushMusicPage(artist)
        val second = first.openDetail(PlaylistItem("removed", "中间歌单"), emptyList(), null)
            .pushMusicPage(artist)
        val after = second.withoutPlaylist("removed").throughRestart()
        assertEquals(listOf(artist, artist), after.musicPages)
        assertEquals(listOf(first.pageKey, second.pageKey), after.overlayKeys)
        assertNotEquals(first.pageKey, second.pageKey)
        assertEquals(first.pageKey, after.navigateBack().pageKey)
        assertNotEquals(second.pageKey, after.pop().pushMusicPage(artist).pageKey)
        assertEquals(emptyList<String>(), after.selectTab(MainTab.MINE).overlayKeys)
        val a = first.openDetail(PlaylistItem("a", "同名"), emptyList(), null)
        val b = a.openDetail(PlaylistItem("b", "同名"), emptyList(), null)
        assertNotEquals(a.pageKey, b.pageKey)
        assertEquals(b.pageKey, b.copy(searchQuery = "任意更新").pageKey)
        val settings = MainUiState().push(AppOverlay.SETTINGS)
        val opened = settings.openDetail(PlaylistItem("x", "中间页"), emptyList(), null).push(AppOverlay.SETTINGS)
        val adjacent = opened.withoutPlaylist("x").throughRestart()
        assertEquals(listOf(settings.pageKey, opened.pageKey), adjacent.overlayKeys)
        assertEquals(settings.pageKey, adjacent.pop().pageKey)
    }

    @Test
    fun invalidAndRepeatedKeysCannotCollideWithTabsOrOtherVisits() {
        val saved = """{"tab":"HOME","pages":[
            {"page":"SETTINGS","key":"overlay:same"},
            {"page":"PRIVATE_CLOUD","key":"overlay:same"},
            {"page":"SETTINGS","key":"HOME"},
            {"page":"ABOUT"}
        ]}"""
        val state = MainUiState().restoreNavigation(saved)
        assertEquals(4, state.overlayKeys.distinct().size)
        assertEquals(emptySet<String>(), state.overlayKeys.intersect(MainTab.entries.map { it.name }.toSet()))
        assertEquals(state.overlayKeys, state.throughRestart().overlayKeys)
    }

    @Test
    fun brokenStateIsIgnored() {
        assertEquals(MainUiState(), MainUiState().restoreNavigation(null))
        assertEquals(MainUiState(), MainUiState().restoreNavigation("{"))
        assertEquals(MainUiState(), MainUiState().restoreNavigation("""{"tab":"没有这一页","pages":[]}"""))
    }
}
