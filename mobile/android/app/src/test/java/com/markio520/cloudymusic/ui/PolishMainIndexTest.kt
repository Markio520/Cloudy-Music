package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.buildLibraryListing
import com.markio520.cloudymusic.ui.screens.uniqueRows
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.Assert.*
import org.junit.Test

class PolishMainIndexTest {
    private val empty = MediaStoreExtraMetadata(emptyMap(), emptyMap(), emptyMap())

    @Test fun firstOccurrenceAndPositionSurviveCollisionsAndFilters() {
        // Aa and BB collide in a JVM hash table, even with the same suffix.
        val tracks = List(513) { i ->
            val key = (if (i % 2 == 0) "Aa" else "BB") + (i / 2)
            TrackItem(key, "同名 ${i % 3}", "歌手 ${i % 7}", addedAt = i.toLong(), format = if (i % 2 == 0) "FLAC" else "MP3")
        }
        assertEquals(tracks[0].identityKey.hashCode(), tracks[1].identityKey.hashCode())
        val dup = tracks[0].copy(title = "仅后来的版本匹配", format = "MP3", addedAt = 9999L)
        val input = tracks + dup + tracks[200] + tracks[512]
        val original = input.toList()
        assertSame(tracks, tracks.uniqueRows { it.identityKey })
        for (ascending in listOf(false, true)) {
            for (query in listOf("", "同名", "歌手 2", "仅后来的版本匹配")) {
                for (format in listOf("", "FLAC", "MP3")) {
                    val prefs = CategorySortFilterPrefs(LibrarySortField.ADDED_AT, ascending, formatFilter = format)
                    val rows = buildLibraryListing("songs", input, query, prefs, emptyList(), empty)
                    val expected = tracks.filter {
                        (it.title.contains(query) || it.artist.contains(query)) && (format.isEmpty() || it.format == format)
                    }.let { if (ascending) it else it.reversed() }
                    assertEquals(expected.map { it.identityKey }.withIndex().associate { it.value to it.index }, rows.positions)
                    assertEquals(expected.size, rows.tracks.size)
                    expected.forEachIndexed { i, t -> assertSame(t, rows.tracks[i]) }
                }
            }
        }
        assertEquals(original, input)
    }

    @Test fun removingAnIdenticalRowAgainPublishesANewUndoCard() {
        fun remove() = com.markio520.cloudymusic.model.PlaylistRemoveUndo(
            "p", TrackItem("a", "同名", "歌手"), 0, null, null,
        )
        val first = remove()
        val next = remove()
        val model = MutableStateFlow(MainUiState(playlistRemoveUndo = first))
        model.value = model.value.copy(playlistRemoveUndo = next)
        assertSame(next, model.value.playlistRemoveUndo)
        assertFalse(model.claimPlaylistUndo(first))
        assertTrue(model.claimPlaylistUndo(next))
    }
}
