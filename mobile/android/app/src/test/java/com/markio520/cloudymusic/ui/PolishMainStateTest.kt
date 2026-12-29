package com.markio520.cloudymusic.ui

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.components.GlassStyles
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.consent.ConsentGate
import com.markio520.cloudymusic.data.consent.ConsentStorage
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.restoreRemovedOrder
import com.markio520.cloudymusic.ui.theme.buildCloudyColors
import com.markio520.cloudymusic.ui.theme.contrastRatio
import com.markio520.cloudymusic.ui.theme.inkOnAccent
import java.io.IOException
import kotlin.random.Random
import org.junit.Assert.*
import org.junit.Test

class PolishMainStateTest {
    @Test fun materialsDifferInTintAndBlurAndLightCardsStandOffThePage() {
        for (dark in listOf(false, true)) {
            fun pane(finish: SurfaceMaterial) = GlassStyles.pane(buildCloudyColors(dark, material = finish))
            val solid = pane(SurfaceMaterial.SOLID)
            val mist = pane(SurfaceMaterial.FROSTED)
            val glass = pane(SurfaceMaterial.LIQUID)
            assertEquals(1f, solid.tint.alpha, 0f)
            assertEquals(0.dp, solid.blur)
            assertTrue(mist.blur > glass.blur && glass.blur > 0.dp)
            assertTrue(solid.tint.alpha > mist.tint.alpha && mist.tint.alpha > glass.tint.alpha)
            assertTrue(glass.saturation > mist.saturation)
        }
        for (finish in SurfaceMaterial.entries) {
            val c = buildCloudyColors(false, material = finish)
            val card = c.surface.compositeOver(c.background)
            assertTrue("$finish $card", contrastRatio(card, c.background) > 1.05)
        }
    }

    @Test fun oldDeleteTimerCannotCommitOrUndoANewerGesture() {
        val state = PendingPlaylistDeletes()
        val a = state.begin("one")!!
        val b = state.begin("two")!!
        assertNull(state.begin("one"))
        assertTrue(state.undo(a))
        val next = state.begin("one")!!
        assertFalse(state.claim(a))
        assertFalse(state.undo(a))
        state.finish(a)
        assertTrue("one" in state)
        assertTrue(state.claim(next))
        assertFalse(state.undo(next))
        assertFalse(state.claim(next))
        assertTrue(state.undo(b))
        assertTrue("one" in state)
        state.finish(next)
        assertFalse("one" in state)
        assertFalse("two" in state)
    }

    @Test fun failedConsentWriteKeepsDeferredWorkPendingUntilRetry() {
        var writes = 0
        var starts = 0
        val gate = ConsentGate(object : ConsentStorage {
            override fun acceptedVersion() = 0
            override fun saveAcceptedVersion(version: Int) {
                if (++writes == 1) throw IOException("fixture")
            }
        })
        gate.whenAccepted { starts++ }
        assertTrue(runCatching { gate.accept() }.exceptionOrNull() is IOException)
        assertFalse(gate.isAccepted)
        assertEquals(0, starts)
        gate.accept()
        gate.accept()
        assertEquals(1, starts)
        assertEquals(2, writes)
    }

    @Test fun lateOperationsBelongToOneDeviceAndOneConnection() {
        val device = CloudDevice("https://example.invalid", "fixture", "member")
        val saved = CloudyRepository.Binding(device, 12L)
        assertTrue(saved.matches(device.copy(), 12L))
        assertFalse(saved.matches(device, 13L))
        assertFalse(saved.matches(device.copy(token = "second"), 12L))
        assertFalse(saved.matches(device.copy(library = "other"), 12L))
        assertFalse(saved.matches(null, 12L))
        val ui = MainUiState(selectedTab = MainTab.SEARCH, searchQuery = "原搜索", cloudDevice = device, isSyncing = true, lastSyncAt = 123)
        val offline = ui.disconnected()
        assertNull(offline.cloudDevice)
        assertFalse(offline.isSyncing)
        assertEquals(0L, offline.lastSyncAt)
        assertEquals(MainTab.SEARCH, offline.selectedTab)
        assertEquals("原搜索", offline.searchQuery)
    }

    @Test fun solidDangerActionsKeepReadableText() {
        var minimum = 21.0
        for (dark in listOf(false, true)) for (material in SurfaceMaterial.entries) for (preset in AccentPreset.entries) {
            val c = buildCloudyColors(dark, preset, material, Color.White, Color.Black, Color(0xFF999999))
            val ratio = contrastRatio(c.dangerInk, inkOnAccent(c.dangerInk))
            assertTrue("$preset $material $dark danger=$ratio", ratio >= 4.5)
            minimum = minOf(minimum, ratio)
        }
        println("Minimum danger button contrast=$minimum")
    }

    @Test fun actionTextAndSecondaryInkRemainReadableOnAllMaterials() {
        var minSub = 21.0
        var minChip = 21.0
        for (dark in listOf(false, true)) for (material in SurfaceMaterial.entries) for (preset in AccentPreset.entries) {
            val c = buildCloudyColors(dark, preset, material, Color.White, Color.Black, Color(0xFF999999))
            val card = c.surface.compositeOver(c.background)
            for (surface in listOf(c.background, card, c.surfaceElevated)) {
                val ratio = contrastRatio(c.inkSecondary.compositeOver(surface), surface)
                minSub = minOf(minSub, ratio)
                assertTrue("$preset $material $dark secondary=$ratio", ratio >= 4.5)
            }
            for ((fill, ink) in listOf(c.accent to c.accentInk, c.danger to c.dangerInk)) {
                val ratio = contrastRatio(ink, fill.copy(alpha = 0.14f).compositeOver(card))
                minChip = minOf(minChip, ratio)
                assertTrue("$preset $material $dark chip=$ratio", ratio >= 4.5)
            }
        }
        println("contrast minSecondary=$minSub minChip=$minChip")
    }

    @Test fun reorderedNeighboursAndManualReaddsAgreeWithReference() {
        val seed = Random(7321)
        repeat(400) {
            val before = List(seed.nextInt(1, 90)) { "row$it" }.shuffled(seed)
            val removed = before.filter { seed.nextBoolean() }
            val current = (before.filter { seed.nextBoolean() } + "new").shuffled(seed)
            val reference = current.toMutableList()
            var previous: String? = null
            for (key in before) {
                if (key in removed && key !in reference) reference.add(previous?.let { reference.indexOf(it) + 1 } ?: 0, key)
                if (key in reference) previous = key
            }
            assertEquals(reference, restoreRemovedOrder(current, before, removed + removed))
        }
    }
}
