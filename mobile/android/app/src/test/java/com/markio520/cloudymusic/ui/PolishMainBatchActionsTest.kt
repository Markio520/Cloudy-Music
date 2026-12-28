package com.markio520.cloudymusic.ui

import androidx.compose.runtime.mutableStateOf
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.BatchActions
import org.junit.Assert.*
import org.junit.Test

class PolishMainBatchActionsTest {
    private val song = TrackItem("test:a", "同名", "合成歌手", addedAt = 0)
    private val selected = listOf(song)

    @Test fun latePickerAndRepeatedTapCanOnlyClaimTheOriginalRequest() {
        val sheets = RootSheets()
        var old = 0
        var fresh = 0
        sheets.addTracks(selected) { old++ }
        val a = checkNotNull(sheets.tracksToAdd)
        sheets.addTracks(selected) { fresh++ }
        val b = checkNotNull(sheets.tracksToAdd)
        assertFalse(sheets.claimAddition(a))
        assertSame(b, sheets.tracksToAdd)
        repeat(2) { if (sheets.claimAddition(b)) b.onAdded() }
        assertEquals(0, old)
        assertEquals(1, fresh)
        assertNull(sheets.tracksToAdd)
        sheets.addTracks(selected) { fresh++ }
        val dismissed = checkNotNull(sheets.tracksToAdd)
        assertTrue(sheets.claimAddition(dismissed))
        assertFalse(sheets.claimAddition(dismissed))
        assertEquals(1, fresh)
    }

    @Test fun actionsAreBoundToTheSelectionThatWasOnScreen() {
        val holder = mutableStateOf(BatchSelectionState().enter(song.identityKey))
        val initial = BatchActions(holder, selected)
        var complete: (() -> Unit)? = null
        initial.choosePlaylist { tracks, done -> assertEquals(selected, tracks); complete = done }
        var sent = 0
        holder.value = holder.value.exit()
        holder.value = holder.value.enter(song.identityKey)
        checkNotNull(complete).invoke()
        assertTrue(holder.value.active)
        initial.submit { sent++ }
        initial.choosePlaylist { _, _ -> fail("stale session") }
        assertEquals(0, sent)
        val current = BatchActions(holder, selected)
        repeat(2) { current.submit { assertFalse(holder.value.active); sent++ } }
        assertEquals(1, sent)
        assertFalse(holder.value.active)
    }

    @Test fun anEmptySelectionCannotSubmitOrOpenAPicker() {
        val none = BatchActions(mutableStateOf(BatchSelectionState().enter()), emptyList())
        none.submit { fail("empty selection") }
        none.choosePlaylist { _, _ -> fail("empty selection") }
        assertTrue(none.current)
    }
}
