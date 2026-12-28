package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.player.KaraokeTiming
import org.junit.Assert.*
import org.junit.Test

class PolishMainSelectionTest {
    private fun row(id: String) = TrackItem(id, "同名", "合成歌手", addedAt = 0L)

    @Test fun indexedSelectionReadsOnlyTheVisibleMatches() {
        val n = 100_000
        val items = List(n) { i -> row(when (i) { 0 -> "Aa"; 1 -> "BB"; else -> "k$i" }) }
        val index = items.indices.associateBy { items[it].identityKey }
        var reads = 0
        val visible = object : AbstractList<TrackItem>() {
            override val size = n
            override fun get(index: Int): TrackItem {
                reads++
                return items[index]
            }
        }
        val selection = BatchSelectionState(true, linkedSetOf("k99999", "hidden", "BB", "Aa"), "hidden")
        val pruned = selection.pruneToVisible(visible, index)
        assertEquals(1, pruned.prunedCount)
        assertEquals("hidden", pruned.state.anchor)
        assertSame(pruned.state, pruned.state.pruneToVisible(visible, index).state)
        assertEquals(0, reads)
        val hits = selection.orderedSelected(visible, index)
        assertEquals(listOf(items[0], items[1], items.last()), hits)
        assertEquals(3, reads)
        assertSame(items.last(), hits.last())
        val added = pruned.state.selectRange(visible, "k99996", index)
        assertEquals(4, reads)
        val span = added.selectRange(visible, "k99999", index)
        assertEquals(8, reads)
        assertEquals(6, span.count)
        assertEquals("k99999", span.anchor)
        assertSame(span, span.selectRange(visible, "absent", index))
        assertEquals(8, reads)
        val all = span.selectAll(items)
        assertEquals(items, all.orderedSelected(items, index))
        assertTrue(all.invert(items).isEmpty)
    }

    @Test fun filteringReversalAndReplacementAlwaysUseCurrentRows() {
        val base = List(1024) { row("k$it") }
        val state = BatchSelectionState(true, setOf("k21", "k30", "k100", "k400", "k1000"), "k400")
        for (input in listOf(base, base.reversed(), base.map { it.copy(title = "新版") }, base.filterIndexed { i, _ -> i % 2 == 0 })) {
            val positions = input.indices.associateBy { input[it].identityKey }
            val expected = state.orderedSelected(input)
            val indexed = state.orderedSelected(input, positions)
            assertEquals(expected.size, indexed.size)
            expected.forEachIndexed { i, track -> assertSame(track, indexed[i]) }
            assertEquals(state.pruneToVisible(input), state.pruneToVisible(input, positions))
            assertEquals(state.selectRange(input, "k100"), state.selectRange(input, "k100", positions))
            assertEquals(input.map { it.identityKey }.toSet() - state.selectedKeys, state.invert(input).selectedKeys)
        }
    }

    @Test fun repeatedPlaylistAndRecentRowsAreNotDeduplicated() {
        val input = listOf(row("A"), row("B"), row("A").copy(title = "另一条"), row("C"))
        val state = BatchSelectionState(true, setOf("A", "D"))
        assertEquals(listOf(input[0], input[2]), state.orderedSelected(input))
        assertEquals(1, state.pruneToVisible(input).prunedCount)
        assertEquals(linkedSetOf("B", "C"), state.invert(input).selectedKeys)
        assertEquals(input, state.selectAll(input).orderedSelected(input))
        assertTrue(state.selectAll(input).toggleSelectAll(input).isEmpty)
    }

    @Test fun avatarKeepsOneClusterAndSongWordsDoNotSplitFlags() {
        for (glyph in listOf("👩🏽‍🎤", "🇨🇳", "𠮷", "ß", "👨‍👩‍👧‍👦", "🎶", "1️⃣")) {
            assertEquals(glyph, avatarInitial("  $glyph 甲", uppercase = true))
        }
        assertEquals("", avatarInitial("  "))
        assertEquals("e\u0301", avatarInitial(" e\u0301cho"))
        assertEquals("E\u0301", avatarInitial(" e\u0301cho", uppercase = true))
        assertEquals(listOf("A", "🇨🇳", "云"), KaraokeTiming.splitUnits("A🇨🇳云"))
    }
}
