package com.markio520.cloudymusic.ui

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.player.PlayerMoreSubPanel

class PlaylistExportRequest(
    val name: String,
    val full: List<TrackItem>,
    val filtered: List<TrackItem>,
    val selected: List<TrackItem>,
)

/** Which sheet of the page root is open, and for which songs. */
class RootSheets {
    var trackToAdd by mutableStateOf<TrackItem?>(null)
    class PlaylistAddition(val tracks: List<TrackItem>, val onAdded: () -> Unit)
    var tracksToAdd by mutableStateOf<PlaylistAddition?>(null)
        private set
    var actionTrack by mutableStateOf<TrackItem?>(null)
    var detailTrack by mutableStateOf<TrackItem?>(null)
    var playerPanel by mutableStateOf<PlayerMoreSubPanel?>(null)
    var export by mutableStateOf<PlaylistExportRequest?>(null)

    fun addTracks(tracks: List<TrackItem>, added: () -> Unit) {
        if (tracks.isNotEmpty()) tracksToAdd = PlaylistAddition(tracks, added)
    }

    /** The picker and its completion always refer to the same request, even for equal song lists. */
    fun claimAddition(request: PlaylistAddition): Boolean {
        if (tracksToAdd !== request) return false
        tracksToAdd = null
        return true
    }
}
