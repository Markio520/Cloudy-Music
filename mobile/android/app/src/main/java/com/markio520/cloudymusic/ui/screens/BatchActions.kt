package com.markio520.cloudymusic.ui.screens

import androidx.compose.runtime.MutableState
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.TrackItem

/** One visible selection. A late picker result must never exit a subsequent selection. */
internal class BatchActions(
    private val state: MutableState<BatchSelectionState>,
    val tracks: List<TrackItem>,
) {
    private val shown = state.value

    val current: Boolean get() = shown.active && state.value === shown

    fun exit() {
        if (current) state.value = shown.exit()
    }

    fun submit(action: ((List<TrackItem>) -> Unit)?) {
        if (action == null || !current || tracks.isEmpty()) return
        exit()
        action(tracks)
    }

    fun choosePlaylist(open: ((List<TrackItem>, () -> Unit) -> Unit)?) {
        if (current && tracks.isNotEmpty()) open?.invoke(tracks, ::exit)
    }
}
