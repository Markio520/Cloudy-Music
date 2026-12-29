package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.SearchScope
import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID

internal fun newOverlayKey(): String = "overlay:" + UUID.randomUUID()

/** List pages whose songs come back with the library; other collections are only lists of the moment. */
private val LastingCollections = setOf("virtual_likes", "virtual_recent", "virtual_local")

/**
 * Where the user was, for a process the system ended in the background: tab, open pages and the search text.
 * Pages are kept from the bottom up to the first one that cannot be rebuilt.
 */
internal fun MainUiState.saveNavigation(): String {
    val details = detailsBelow + Triple(activePlaylist, activePlaylistTracks, activeCollection)
    var detail = 0
    var music = 0
    val pages = JSONArray()
    for ((index, overlay) in overlayStack.withIndex()) {
        val page = JSONObject().put("page", overlay.name).put("key", overlayKeys.getOrNull(index))
        val kept = when (overlay) {
            AppOverlay.PLAYLIST_DETAIL -> {
                val (playlist, _, collection) = details.getOrNull(detail++) ?: break
                when {
                    playlist != null -> page.put("id", playlist.id).put("name", playlist.name)
                    collection != null && collection.id in LastingCollections ->
                        page.put("list", collection.id).put("name", collection.title)
                    else -> null
                }
            }
            AppOverlay.MUSIC_DETAIL -> when (val at = musicPages.getOrNull(music++)) {
                is MusicPage.Artist -> page.put("artist", at.name)
                is MusicPage.Album -> page.put("album", at.name).put("by", at.artist).apply {
                    at.mediaAlbumId?.takeIf { it > 0L }?.let { put("mediaAlbumId", it) }
                }
                is MusicPage.Auto -> page.put("auto", at.type.name)
                is MusicPage.Custom -> page.put("smart", at.id)
                null -> null
            }
            else -> page
        } ?: break
        pages.put(kept)
    }
    return JSONObject().put("tab", selectedTab.name).put("search", searchQuery)
        .put("searchScope", searchScope.name).put("pages", pages).toString()
}

internal fun MainUiState.restoreNavigation(saved: String?): MainUiState = runCatching {
    val root = JSONObject(saved ?: return this)
    val scope = root.optString("searchScope")
    var state = selectTab(MainTab.valueOf(root.getString("tab"))).copy(
        searchQuery = root.optString("search"),
        searchScope = SearchScope.entries.firstOrNull { it.name == scope } ?: searchScope,
    )
    val pages = root.getJSONArray("pages")
    val seen = mutableSetOf<String>()
    for (i in 0 until pages.length()) {
        val page = pages.getJSONObject(i)
        val overlay = AppOverlay.valueOf(page.getString("page"))
        state = when (overlay) {
            // The songs follow with the first library read.
            AppOverlay.PLAYLIST_DETAIL -> {
                val name = page.optString("name")
                if (page.has("id")) state.openDetail(PlaylistItem(id = page.getString("id"), name = name), emptyList(), null)
                else state.openDetail(null, emptyList(), VirtualCollection(page.getString("list"), name, "", "", emptyList()))
            }
            AppOverlay.MUSIC_DETAIL -> state.pushMusicPage(
                when {
                    page.has("artist") -> MusicPage.Artist(page.getString("artist"))
                    page.has("album") -> MusicPage.Album(
                        page.getString("album"), page.optString("by"), page.optLong("mediaAlbumId").takeIf { it > 0L },
                    )
                    page.has("auto") -> MusicPage.Auto(AutoSmartPlaylistType.valueOf(page.getString("auto")))
                    else -> MusicPage.Custom(page.getString("smart"))
                },
            )
            // Removing an intermediate playlist can leave two distinct visits adjacent.
            AppOverlay.NONE -> break
            else -> state.appendOverlay(overlay)
        }
        // Older snapshots have no keys. Never reuse a duplicate or a primary tab's key.
        val key = page.optString("key")
        if (state.overlayKeys.size == i + 1 && key.startsWith("overlay:") && seen.add(key)) {
            state = state.copy(overlayKeys = state.overlayKeys.dropLast(1) + key)
        }
    }
    state
}.getOrDefault(this)
