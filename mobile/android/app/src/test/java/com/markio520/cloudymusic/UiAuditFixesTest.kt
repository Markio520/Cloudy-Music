package com.markio520.cloudymusic

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.restoreRemovedOrder
import com.markio520.cloudymusic.ui.components.readableBackdropAlpha
import com.markio520.cloudymusic.ui.player.karaokeFitScale
import com.markio520.cloudymusic.ui.screens.buildLibraryListing
import com.markio520.cloudymusic.ui.screens.consentButtonsStacked
import com.markio520.cloudymusic.ui.screens.consentMargin
import com.markio520.cloudymusic.ui.screens.filterSongChoices
import com.markio520.cloudymusic.ui.screens.passwordKeyboard
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.ui.theme.buildCloudyColors
import com.markio520.cloudymusic.ui.theme.contrastRatio
import com.markio520.cloudymusic.ui.theme.readableCoverAccent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Regression tests for the interface items (AUI-*) of the 2026-12 audit. */
class UiAuditFixesTest {

    // AUI-04
    @Test
    fun consentCardLeavesRoomForButtonsInLandscape() {
        assertEquals(72.dp, consentMargin(780.dp))
        assertTrue(consentMargin(360.dp) <= 24.dp)
    }

    @Test
    fun consentButtonsStackOnlyWhenTheLabelsStopFitting() {
        assertFalse(consentButtonsStacked(360.dp, 1f))
        assertFalse(consentButtonsStacked(412.dp, 1.15f))
        assertTrue(consentButtonsStacked(320.dp, 1f))
        assertTrue(consentButtonsStacked(360.dp, 1.3f))
    }

    // AUI-21
    @Test
    fun passwordFieldsUseThePasswordKeyboardWithoutSuggestions() {
        val options = passwordKeyboard(ImeAction.Next)
        assertEquals(KeyboardType.Password, options.keyboardType)
        assertEquals(false, options.autoCorrectEnabled)
        assertEquals(ImeAction.Next, options.imeAction)
        assertEquals(ImeAction.Done, passwordKeyboard().imeAction)
    }

    @Test
    fun coverAccentReadsOnThePage() {
        // AUI-14: the covers from the report, plus the extremes.
        val covers = listOf(
            Color(240, 210, 40), Color(120, 220, 200), Color(20, 30, 110),
            Color.White, Color.Black, Color(128, 128, 128),
        )
        for (cover in covers) for (dark in listOf(false, true)) {
            val colors = buildCloudyColors(dark, AccentPreset.COVER, coverAccentLight = cover, coverAccentDark = cover)
            val ratio = contrastRatio(colors.accent, colors.background)
            assertTrue("cover=$cover dark=$dark ratio=$ratio", ratio >= 4.5)
        }
    }

    @Test
    fun readableCoverAccentIsKept() {
        val blue = Color(30, 80, 170)
        assertEquals(blue, readableCoverAccent(blue, isDark = false))
    }

    @Test
    fun selectedChipInkReadsOnEveryAccent() {
        // AUI-22: ink of selected chips in the player panels.
        for (preset in AccentPreset.entries) for (dark in listOf(false, true)) {
            val colors = buildCloudyColors(dark, preset)
            val ratio = contrastRatio(colors.accentOnSolid, colors.accent)
            assertTrue("$preset dark=$dark ratio=$ratio", ratio >= 4.0)
        }
    }

    @Test
    fun detailHeaderTextReadsOverExtremeCovers() {
        // AUI-15: black covers in the light theme, white covers in the dark one; 0.55/0.7/0.75 are the page values.
        for (dark in listOf(false, true)) for (cover in listOf(Color.Black, Color.White, Color(128, 128, 128))) {
            val c = buildCloudyColors(dark)
            for (design in listOf(0.55f, 0.7f, 0.75f)) {
                val alpha = readableBackdropAlpha(cover, c, design)
                val behind = cover.copy(alpha = alpha).compositeOver(c.background)
                val title = contrastRatio(c.inkPrimary.compositeOver(behind), behind)
                val sub = contrastRatio(c.inkSecondary.compositeOver(behind), behind)
                assertTrue("dark=$dark cover=$cover alpha=$alpha title=$title sub=$sub", title >= 4.5 && sub >= 3.0)
            }
        }
        // Matching covers keep the design value.
        assertEquals(0.55f, readableBackdropAlpha(Color.White, buildCloudyColors(false), 0.55f), 0f)
        assertEquals(0.55f, readableBackdropAlpha(Color.Black, buildCloudyColors(true), 0.55f), 0f)
    }

    @Test
    fun undoPutsRemovedSongsBackInPlace() {
        val before = listOf("a", "b", "c", "d", "e")
        assertEquals(before, restoreRemovedOrder(listOf("c", "e"), before, listOf("a", "b", "d")))
        // Added and reordered since: the rest keeps its new order.
        assertEquals(listOf("e", "x", "c", "d"), restoreRemovedOrder(listOf("e", "x", "c"), listOf("c", "d", "e"), listOf("d")))
    }

    @Test
    fun karaokeLineShrinksOnlyWhenTooTall() {
        assertEquals(1f, karaokeFitScale { 3 }, 0f)
        assertEquals(0.8f, karaokeFitScale { if (it <= 0.8f) 3 else 5 }, 0f)
        assertEquals(0.6f, karaokeFitScale { 9 }, 0f)
    }

    // AUI-11
    @Test
    fun libraryListingOnlyBuildsTheOpenSegment() {
        val songs = listOf(
            TrackItem(identityKey = "1", title = "晴天", artist = "甲", album = "一"),
            TrackItem(identityKey = "2", title = "雨天", artist = "乙", album = "二"),
        )
        val extra = MediaStoreExtraMetadata(emptyMap(), emptyMap(), emptyMap())
        val tracks = buildLibraryListing("songs", songs, "晴", null, emptyList(), extra)
        assertEquals(listOf("1"), tracks.tracks.map { it.identityKey })
        assertTrue(tracks.albums.isEmpty() && tracks.artists.isEmpty() && tracks.folderRoot == null)
        val artists = buildLibraryListing("artists", songs, "", null, emptyList(), extra)
        assertEquals(setOf("甲", "乙"), artists.artists.map { it.name }.toSet())
        assertTrue(artists.albums.isEmpty() && artists.folderRoot == null)
    }

    // AUI-08
    @Test
    fun addSongSearchMatchesTitleArtistAndAlbumOnce() {
        val a = TrackItem(identityKey = "1", title = "Blue", artist = "X", album = "Sea")
        val b = TrackItem(identityKey = "2", title = "Red", artist = "Y", album = "Land")
        assertEquals(listOf(a), filterSongChoices(listOf(a, b, a), " sea "))
        assertEquals(listOf(a, b), filterSongChoices(listOf(a, b, a), ""))
    }
}
