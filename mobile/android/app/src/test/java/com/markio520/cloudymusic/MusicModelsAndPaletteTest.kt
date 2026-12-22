package com.markio520.cloudymusic

import androidx.compose.ui.graphics.Color
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import com.markio520.cloudymusic.ui.theme.buildCloudyColors
import com.markio520.cloudymusic.ui.theme.inkOnAccent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Test

class MusicModelsAndPaletteTest {

    @Test
    fun qualityBadgeClassifiesLosslessAndHiResAccurately() {
        val hiRes = TrackItem("k1", "Song", "Artist", format = "FLAC", sampleRateHz = 96000)
        val sq = TrackItem("k2", "Song", "Artist", format = "FLAC", sampleRateHz = 44100)
        val hq = TrackItem("k3", "Song", "Artist", format = "MP3", bitrateKbps = 320)
        assertEquals("Hi-Res", hiRes.qualityBadge)
        assertEquals("SQ", sq.qualityBadge)
        assertEquals("HQ", hq.qualityBadge)
    }

    @Test
    fun formatInferenceAndDurationFormatting() {
        assertEquals("FLAC", LocalAudioScanner.inferFormat("track.flac", "audio/flac"))
        assertEquals("WAV", LocalAudioScanner.inferFormat("demo.wav", "audio/wav"))
        assertEquals(true, LocalAudioScanner.isSupportedAudioFile("album.flac", ""))
        assertEquals(true, LocalAudioScanner.isSupportedAudioFile("song.bin", "audio/mpeg"))
        assertEquals(false, LocalAudioScanner.isSupportedAudioFile("cover.jpg", "image/jpeg"))
        assertEquals("03:45", formatDuration(225_000L))
        assertEquals("00:00", formatDuration(-100L))
    }

    @Test
    fun fallbackAmbientPaletteIsDeterministic() {
        val a = CoverPaletteExtractor.fallbackFor("夜曲周杰伦")
        val b = CoverPaletteExtractor.fallbackFor("夜曲周杰伦")
        assertNotNull(a)
        assertEquals(a, b)
    }

    @Test
    fun desktopAlignedThemeEngineProducesCalibratedTokens() {
        val lightRed = buildCloudyColors(isDark = false, accentPreset = AccentPreset.CLASSIC_RED, material = SurfaceMaterial.LIQUID)
        val darkRed = buildCloudyColors(isDark = true, accentPreset = AccentPreset.CLASSIC_RED, material = SurfaceMaterial.LIQUID)
        assertEquals(Color(0xFFE14249), lightRed.accent)
        assertEquals(Color(0xFFF0585B), darkRed.accent)
        // Breathing tint must subtly shift base canvas away from pure #FFFFFF / #141416
        assertNotEquals(Color(0xFFFFFFFF), lightRed.background)
        assertNotEquals(Color(0xFF141416), darkRed.background)
        // High-contrast ink on bright amber vs dark classic red
        assertEquals(Color.White, inkOnAccent(Color(0xFFE14249)))
        assertEquals(Color(0xFF1F1E1D), inkOnAccent(Color(0xFFEAB543)))
    }

    @Test
    fun stageStyleCyclesAndMigratesLegacyValues() {
        assertEquals(PlayerStageStyle.SCENE, PlayerStageStyle.fromStorage("MINIMAL_COVER"))
        assertEquals(PlayerStageStyle.VINYL, PlayerStageStyle.SCENE.next())
        assertEquals(PlayerStageStyle.LYRICS, PlayerStageStyle.VINYL.next())
        assertEquals(PlayerStageStyle.SCENE, PlayerStageStyle.LYRICS.next())
    }
}
