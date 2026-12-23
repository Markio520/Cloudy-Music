package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.audio.AbLoopState
import com.markio520.cloudymusic.data.audio.AdvancedPlaybackConfig
import com.markio520.cloudymusic.data.audio.AudioOutputDeviceType
import com.markio520.cloudymusic.data.audio.DeviceAudioProfile
import com.markio520.cloudymusic.data.audio.DuplicateCategory
import com.markio520.cloudymusic.data.audio.ProAudioManager
import com.markio520.cloudymusic.data.audio.RealAudioProbe
import com.markio520.cloudymusic.data.audio.ReplayGainEngine
import com.markio520.cloudymusic.data.audio.ReplayGainInfo
import com.markio520.cloudymusic.data.audio.ReplayGainMode
import com.markio520.cloudymusic.data.audio.SafeTagFileWriter
import com.markio520.cloudymusic.data.audio.SmartDuplicateAnalyzer
import com.markio520.cloudymusic.data.audio.TagWriteStatus
import com.markio520.cloudymusic.data.audio.TrackTagOverride
import com.markio520.cloudymusic.data.audio.VerifiedQualityTier
import com.markio520.cloudymusic.data.local.KeyValueStore
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.TrackItem
import java.io.ByteArrayOutputStream
import java.io.File
import java.nio.charset.StandardCharsets
import java.nio.file.Files
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ProAudioManagerTest {
    @Test
    fun qualityRequiresLosslessCodecAndTechnicalEvidence() {
        val fake = TrackItem("k", "test", "artist", format = "FLAC")
        val lossy = fake.copy(format = "MP3", sampleRateHz = 96000, bitrateKbps = 320)
        val wrongMime = RealAudioProbe.probeHeaderBytes(
            byteArrayOf(0xff.toByte(), 0xfb.toByte(), 0x90.toByte(), 0x64), "flac", "audio/flac",
            extractorSampleRateHz = 96000,
        )
        assertFalse(fake.isLossless)
        assertFalse(lossy.isHiRes)
        assertEquals("HQ", lossy.qualityBadge)
        assertFalse(com.markio520.cloudymusic.data.local.LibraryManager.isHiResTrack(lossy))
        assertFalse(com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine.isLosslessTrack(fake))
        assertEquals(VerifiedQualityTier.STANDARD, wrongMime.verifiedTier)
        assertEquals("AAC", RealAudioProbe.codecFromMime("audio/mp4a-latm"))
    }

    @Test
    fun pcmGainNeverWrapsAndHandlesNegativeSamples() {
        assertEquals(2.toShort(), com.markio520.cloudymusic.playback.scalePcm16(3, 0.501187f))
        assertEquals((-2).toShort(), com.markio520.cloudymusic.playback.scalePcm16(-3, 0.501187f))
        assertEquals(Short.MAX_VALUE, com.markio520.cloudymusic.playback.scalePcm16(24000, 2f))
        assertEquals(Short.MIN_VALUE, com.markio520.cloudymusic.playback.scalePcm16(-24000, 2f))
        assertEquals((-12000).toShort(), com.markio520.cloudymusic.playback.scalePcm16(-24000, 0.5f))
    }

    @Test
    fun rejectsInvalidMp3AndNeverOverwritesChangedAudio() {
        val folder = Files.createTempDirectory("cloudy_safe_tag").toFile()
        try {
            val target = File(folder, "test.mp3")
            val metadata = TrackTagOverride("sample", "New title")
            val original = buildId3v23WithTxxx("REPLAYGAIN_TRACK_GAIN" to "-4.0 dB")
            val malformed = original.copyOf(original.size - 4)
            target.writeBytes(malformed)
            assertEquals(TagWriteStatus.UNSUPPORTED_FORMAT, SafeTagFileWriter.writeTagsSafely(target.path, metadata, true).status)
            assertArrayEquals(malformed, target.readBytes())
            assertFalse(SafeTagFileWriter.backupFileFor(target).exists())
            target.writeBytes(original)
            assertEquals(TagWriteStatus.WRITTEN_WITH_BACKUP, SafeTagFileWriter.writeTagsSafely(target.path, metadata, true).status)
            assertEquals(-4f, ReplayGainEngine.parseReplayGainFromBytes(target.readBytes()).trackGainDb!!, 0.01f)
            val changed = target.readBytes() + byteArrayOf(1)
            target.writeBytes(changed)
            assertEquals(TagWriteStatus.FAILED, SafeTagFileWriter.restoreFromBackup(target.path).status)
            assertArrayEquals(changed, target.readBytes())
            assertArrayEquals(original, SafeTagFileWriter.backupFileFor(target).readBytes())
        } finally {
            folder.deleteRecursively()
        }
    }

    private class InMemoryKvStore : KeyValueStore {
        val backing = mutableMapOf<String, String>()
        override fun get(key: String, default: String): String = backing[key] ?: default
        override fun put(key: String, value: String) {
            backing[key] = value
        }
    }

    private fun buildFlacHeader(sampleRateHz: Int, channels: Int, bitDepth: Int): ByteArray {
        val header = ByteArray(42)
        // "fLaC"
        header[0] = 'f'.code.toByte()
        header[1] = 'L'.code.toByte()
        header[2] = 'a'.code.toByte()
        header[3] = 'C'.code.toByte()
        // Last-metadata-block flag (0x80) | block type 0 (STREAMINFO), length = 34
        header[4] = 0x80.toByte()
        header[5] = 0
        header[6] = 0
        header[7] = 34
        // Bytes 18..21 in header correspond to STREAMINFO offset 10..13
        val chMinus1 = (channels - 1) and 0x07
        val bpsMinus1 = (bitDepth - 1) and 0x1F
        header[18] = ((sampleRateHz ushr 12) and 0xFF).toByte()
        header[19] = ((sampleRateHz ushr 4) and 0xFF).toByte()
        header[20] = (((sampleRateHz and 0x0F) shl 4) or (chMinus1 shl 1) or ((bpsMinus1 ushr 4) and 0x01)).toByte()
        header[21] = ((bpsMinus1 and 0x0F) shl 4).toByte()
        return header
    }

    private fun buildId3v23WithTxxx(vararg pairs: Pair<String, String>): ByteArray {
        val framesOut = ByteArrayOutputStream()
        for ((desc, value) in pairs) {
            val payload = ByteArrayOutputStream()
            payload.write(0x00) // ISO-8859-1
            payload.write(desc.toByteArray(StandardCharsets.ISO_8859_1))
            payload.write(0x00)
            payload.write(value.toByteArray(StandardCharsets.ISO_8859_1))
            val payloadBytes = payload.toByteArray()
            framesOut.write("TXXX".toByteArray(StandardCharsets.ISO_8859_1))
            framesOut.write((payloadBytes.size ushr 24) and 0xFF)
            framesOut.write((payloadBytes.size ushr 16) and 0xFF)
            framesOut.write((payloadBytes.size ushr 8) and 0xFF)
            framesOut.write(payloadBytes.size and 0xFF)
            framesOut.write(0)
            framesOut.write(0)
            framesOut.write(payloadBytes)
        }
        val body = framesOut.toByteArray()
        val out = ByteArrayOutputStream()
        out.write("ID3".toByteArray(StandardCharsets.ISO_8859_1))
        out.write(3) // v2.3
        out.write(0)
        out.write(0)
        out.write((body.size ushr 21) and 0x7F)
        out.write((body.size ushr 14) and 0x7F)
        out.write((body.size ushr 7) and 0x7F)
        out.write(body.size and 0x7F)
        out.write(body)
        // Append fake MPEG frame sync bytes
        out.write(byteArrayOf(0xFF.toByte(), 0xFB.toByte(), 0x90.toByte(), 0x00))
        return out.toByteArray()
    }

    private fun sampleTrack(
        id: String,
        title: String,
        artist: String = "周杰伦",
        album: String = "叶惠美",
        durationMs: Long = 269_000L,
        uri: String = "file:///storage/emulated/0/Music/$id.flac",
        sourceId: String = "local",
        format: String = "FLAC",
        bitrateKbps: Int = 980,
        sampleRateHz: Int = 44_100,
    ): TrackItem = TrackItem(
        identityKey = id,
        title = title,
        artist = artist,
        album = album,
        durationMs = durationMs,
        uri = uri,
        sourceId = sourceId,
        format = format,
        bitrateKbps = bitrateKbps,
        sampleRateHz = sampleRateHz,
    )

    // =========================================================================
    // H01: Audio Quality Truthfulness
    // =========================================================================

    @Test
    fun realAudioProbe_mp3DisguisedAsFlac_neverClassifiedAsLosslessOrHiRes() {
        // Real MP3 frame sync header (0xFF 0xFB) renamed to .flac
        val mp3Bytes = byteArrayOf(0xFF.toByte(), 0xFB.toByte(), 0x90.toByte(), 0x64, 0x00, 0x00)
        val info = RealAudioProbe.probeHeaderBytes(
            headerBytes = mp3Bytes,
            claimedExtension = "flac",
            extractorMime = "audio/mpeg",
            extractorBitrateKbps = 320,
            extractorSampleRateHz = 44_100,
            userPreference = AudioQualityPreference.LOSSLESS_FIRST,
        )

        assertEquals("MP3", info.detectedCodec)
        assertTrue(info.extensionMismatch)
        assertEquals(VerifiedQualityTier.HIGH, info.verifiedTier)
        assertTrue(info.verifiedTier != VerifiedQualityTier.LOSSLESS)
        assertTrue(info.verifiedTier != VerifiedQualityTier.HI_RES)
        val label = RealAudioProbe.formatStreamVsPreferenceLabel(info)
        assertTrue(label.contains("实际流: MP3"))
        assertTrue(label.contains("偏好: 无损优先"))
        assertTrue(label.contains("扩展名与真实编码不符"))
    }

    @Test
    fun realAudioProbe_flac16Bit44k_isLossless_and24Bit96k_isHiRes() {
        val cdFlac = buildFlacHeader(sampleRateHz = 44_100, channels = 2, bitDepth = 16)
        val cdInfo = RealAudioProbe.probeHeaderBytes(
            headerBytes = cdFlac,
            claimedExtension = "flac",
        )
        assertEquals("FLAC", cdInfo.detectedCodec)
        assertEquals(44_100, cdInfo.sampleRateHz)
        assertEquals(16, cdInfo.bitDepth)
        assertFalse(cdInfo.extensionMismatch)
        assertEquals(VerifiedQualityTier.LOSSLESS, cdInfo.verifiedTier)

        val hiResFlac = buildFlacHeader(sampleRateHz = 96_000, channels = 2, bitDepth = 24)
        val hiResInfo = RealAudioProbe.probeHeaderBytes(
            headerBytes = hiResFlac,
            claimedExtension = "flac",
        )
        assertEquals("FLAC", hiResInfo.detectedCodec)
        assertEquals(96_000, hiResInfo.sampleRateHz)
        assertEquals(24, hiResInfo.bitDepth)
        assertEquals(VerifiedQualityTier.HI_RES, hiResInfo.verifiedTier)

        // 24-bit / 48kHz lossless also qualifies as Hi-Res (bitDepth > 16)
        val hiBitFlac = buildFlacHeader(sampleRateHz = 48_000, channels = 2, bitDepth = 24)
        val hiBitInfo = RealAudioProbe.probeHeaderBytes(
            headerBytes = hiBitFlac,
            claimedExtension = "flac",
        )
        assertEquals(VerifiedQualityTier.HI_RES, hiBitInfo.verifiedTier)
    }

    // =========================================================================
    // H02: ReplayGain Parsing, Anti-Clipping & Per-Device Audio Profiles
    // =========================================================================

    @Test
    fun replayGain_parsesVorbisAndId3v2_andClampsAntiClipping() {
        val vorbisSample = "REPLAYGAIN_TRACK_GAIN=-6.50 dB\u0000REPLAYGAIN_TRACK_PEAK=0.985000\u0000" +
            "REPLAYGAIN_ALBUM_GAIN=-4.20 dB\u0000REPLAYGAIN_ALBUM_PEAK=0.992000"
        val vorbisInfo = ReplayGainEngine.parseReplayGainFromBytes(
            vorbisSample.toByteArray(StandardCharsets.ISO_8859_1),
        )
        assertEquals(-6.5f, vorbisInfo.trackGainDb!!, 0.01f)
        assertEquals(0.985f, vorbisInfo.trackPeak!!, 0.001f)
        assertEquals(-4.2f, vorbisInfo.albumGainDb!!, 0.01f)
        assertEquals(0.992f, vorbisInfo.albumPeak!!, 0.001f)

        val id3Bytes = buildId3v23WithTxxx(
            "REPLAYGAIN_TRACK_GAIN" to "+5.00 dB",
            "REPLAYGAIN_TRACK_PEAK" to "0.95",
        )
        val id3Info = ReplayGainEngine.parseReplayGainFromBytes(id3Bytes)
        assertEquals(5.0f, id3Info.trackGainDb!!, 0.01f)
        assertEquals(0.95f, id3Info.trackPeak!!, 0.001f)

        // OFF mode always yields unity gain
        assertEquals(1.0f, ReplayGainEngine.computeLinearGain(id3Info, ReplayGainMode.OFF), 0.0001f)

        // Positive +5dB gain (~1.778 linear) with peak 0.95 would clip (1.778 * 0.95 = 1.69 > 1.0).
        // Anti-clipping must clamp to <= 1.0 / 0.95 (~1.0526).
        val safeGain = ReplayGainEngine.computeLinearGain(
            info = id3Info,
            mode = ReplayGainMode.TRACK,
            preampDb = 3.0f,
            preventClipping = true,
        )
        assertTrue(safeGain * 0.95f <= 1.0001f)

        // Missing ReplayGain metadata must never boost above 1.0
        val missingGain = ReplayGainEngine.computeLinearGain(
            info = ReplayGainInfo(),
            mode = ReplayGainMode.TRACK,
            preampDb = 6.0f,
            preventClipping = true,
        )
        assertTrue(missingGain <= 1.0f)
    }

    @Test
    fun deviceAudioProfiles_persistPerDevice_andSupportDisableAndReset() {
        val store = InMemoryKvStore()
        val manager = ProAudioManager(store)

        manager.updateDeviceProfile(
            DeviceAudioProfile(
                deviceType = AudioOutputDeviceType.BLUETOOTH,
                fxEnabled = true,
                eqPresetName = "VOCAL",
                bassBoostStrength = 350,
                replayGainMode = ReplayGainMode.TRACK,
                preampDb = -1.5f,
                preventClipping = true,
            ),
        )
        manager.updateDeviceProfile(
            DeviceAudioProfile(
                deviceType = AudioOutputDeviceType.SPEAKER,
                fxEnabled = false,
                replayGainMode = ReplayGainMode.ALBUM,
            ),
        )

        // Reload from kv_state
        val reloaded = ProAudioManager(store)
        val bt = reloaded.getDeviceProfile(AudioOutputDeviceType.BLUETOOTH)
        val spk = reloaded.getDeviceProfile(AudioOutputDeviceType.SPEAKER)
        assertTrue(bt.fxEnabled)
        assertEquals(ReplayGainMode.TRACK, bt.replayGainMode)
        assertEquals(ReplayGainMode.ALBUM, spk.replayGainMode)

        reloaded.disableProfileEffects(AudioOutputDeviceType.BLUETOOTH)
        val btDisabled = reloaded.getDeviceProfile(AudioOutputDeviceType.BLUETOOTH)
        assertFalse(btDisabled.fxEnabled)
        assertEquals(ReplayGainMode.OFF, btDisabled.replayGainMode)

        reloaded.resetProfileToDefault(AudioOutputDeviceType.BLUETOOTH)
        assertEquals(
            DeviceAudioProfile.defaultFor(AudioOutputDeviceType.BLUETOOTH),
            reloaded.getDeviceProfile(AudioOutputDeviceType.BLUETOOTH),
        )
    }

    // =========================================================================
    // H03: A-B Loop, Bookmarks & Long Audio Progress Store
    // =========================================================================

    @Test
    fun abLoop_enforcesMinSpan_andTriggersLoopBack() {
        val manager = ProAudioManager(InMemoryKvStore())
        manager.setAbLoopPointA("track:1", 30_000L)

        // B <= A + 1000ms must be rejected
        assertFalse(manager.setAbLoopPointB("track:1", 30_500L))
        assertFalse(manager.setAbLoopPointB("track:1", 31_000L))
        assertFalse(manager.abLoopState.value.isActive)

        // B > A + 1000ms accepted
        assertTrue(manager.setAbLoopPointB("track:1", 45_000L))
        assertTrue(manager.abLoopState.value.isActive)
        assertTrue(AbLoopState.validatePoints(30_000L, 45_000L))

        // Before B -> no jump; at/after B -> jump to A; wrong track -> no jump
        assertNull(manager.evaluateAbLoopJump("track:1", 44_999L))
        assertEquals(30_000L, manager.evaluateAbLoopJump("track:1", 45_000L))
        assertEquals(30_000L, manager.evaluateAbLoopJump("track:1", 46_200L))
        assertNull(manager.evaluateAbLoopJump("track:2", 50_000L))

        manager.clearAbLoop()
        assertFalse(manager.abLoopState.value.isActive)
    }

    @Test
    fun bookmarksAndLongAudioProgress_persistAcrossSessions() {
        val store = InMemoryKvStore()
        val manager = ProAudioManager(store)

        val bm1 = manager.addBookmark("track:1", 62_000L, "副歌切入")
        val bm2 = manager.addBookmark("track:1", 15_000L, "前奏")
        assertTrue(manager.updateBookmarkNote(bm1.id, "高潮段落"))

        val config = AdvancedPlaybackConfig(
            crossfadeDurationMs = 4_000,
            albumGaplessEnabled = true,
            longAudioResumeEnabled = true,
            longAudioThresholdSec = 900,
        )
        manager.updatePlaybackConfig(config)

        // Short track (3 min) should not be tracked
        assertFalse(manager.longAudioProgressStore.saveProgress("short:1", 60_000L, 180_000L, config))
        assertNull(manager.longAudioProgressStore.getResumePosition("short:1", config))

        // Long podcast (30 min) saved and resumed
        assertTrue(manager.longAudioProgressStore.saveProgress("podcast:1", 720_000L, 1_800_000L, config))

        // Reload and verify
        val reloaded = ProAudioManager(store)
        val trackBookmarks = reloaded.bookmarksForTrack("track:1")
        assertEquals(2, trackBookmarks.size)
        assertEquals(bm2.id, trackBookmarks[0].id) // sorted by position ascending
        assertEquals("高潮段落", trackBookmarks[1].note)

        assertEquals(720_000L, reloaded.longAudioProgressStore.getResumePosition("podcast:1", config))
        assertTrue(reloaded.deleteBookmark(bm2.id))
        assertEquals(1, reloaded.bookmarksForTrack("track:1").size)

        // Reaching near end clears saved long-audio breakpoint
        reloaded.longAudioProgressStore.saveProgress("podcast:1", 1_795_000L, 1_800_000L, config)
        assertNull(reloaded.longAudioProgressStore.getResumePosition("podcast:1", config))
    }

    // =========================================================================
    // H04: Track Tag Overrides & SafeTagFileWriter Backup / Restore
    // =========================================================================

    @Test
    fun tagOverrides_persistedInKvState_andAppliedWithoutMutatingOriginals() {
        val store = InMemoryKvStore()
        val manager = ProAudioManager(store)
        val original = sampleTrack(id = "local:1", title = "旧歌名", artist = "旧歌手", album = "旧专辑")

        val override = TrackTagOverride(
            identityKey = "local:1",
            title = "晴天 (精修)",
            artist = "周杰伦",
            album = "叶惠美",
            year = "2003",
            genre = "华语流行",
            customCoverUri = "file:///covers/yehuimei.jpg",
            customLyricsPath = "/storage/emulated/0/Lyrics/qingtian.lrc",
        )
        manager.saveTagOverride(override)

        assertTrue(store.backing.containsKey(ProAudioManager.KEY_TRACK_TAG_OVERRIDES))
        assertEquals("track_tag_overrides_v1", ProAudioManager.KEY_TRACK_TAG_OVERRIDES)

        val reloaded = ProAudioManager(store)
        val applied = reloaded.applyTagOverrides(listOf(original))
        assertEquals("晴天 (精修)", applied.first().title)
        assertEquals("周杰伦", applied.first().artist)
        assertEquals("file:///covers/yehuimei.jpg", applied.first().coverUri)
        // Original object remains unchanged
        assertEquals("旧歌名", original.title)

        reloaded.removeTagOverride("local:1")
        assertEquals("旧歌名", reloaded.applyTagOverrides(listOf(original)).first().title)
    }

    @Test
    fun safeTagFileWriter_createsBackupBeforeWrite_andRestoresOriginalBytes() {
        val tempDir = Files.createTempDirectory("cloudy_tag_test").toFile()
        try {
            val mp3File = File(tempDir, "demo.mp3")
            val originalBytes = buildId3v23WithTxxx("REPLAYGAIN_TRACK_GAIN" to "-3.0 dB") +
                byteArrayOf(0x11, 0x22, 0x33, 0x44, 0x55)
            mp3File.writeBytes(originalBytes)

            val override = TrackTagOverride(
                identityKey = "local:mp3",
                title = "夜曲",
                artist = "周杰伦",
                album = "十一月的萧邦",
                year = "2005",
            )

            // 1. Without explicit authorization -> internal only, file untouched
            val noAuthResult = SafeTagFileWriter.writeTagsSafely(
                uriOrPath = mp3File.absolutePath,
                override = override,
                userAuthorizedWriteBack = false,
            )
            assertEquals(TagWriteStatus.SAVED_INTERNAL_ONLY, noAuthResult.status)
            assertArrayEquals(originalBytes, mp3File.readBytes())
            assertFalse(SafeTagFileWriter.backupFileFor(mp3File).exists())

            // 2. Content URI -> unsupported, never crashes
            val contentResult = SafeTagFileWriter.writeTagsSafely(
                uriOrPath = "content://media/external/audio/media/42",
                override = override,
                userAuthorizedWriteBack = true,
            )
            assertEquals(TagWriteStatus.UNSUPPORTED_FORMAT, contentResult.status)

            // 3. With explicit authorization on writable MP3 -> creates .cloudy.bak & updates ID3v2
            val writeResult = SafeTagFileWriter.writeTagsSafely(
                uriOrPath = mp3File.absolutePath,
                override = override,
                userAuthorizedWriteBack = true,
            )
            assertEquals(TagWriteStatus.WRITTEN_WITH_BACKUP, writeResult.status)
            assertNotNull(writeResult.backupFilePath)
            val backupFile = SafeTagFileWriter.backupFileFor(mp3File)
            assertTrue(backupFile.exists())
            assertArrayEquals(originalBytes, backupFile.readBytes())
            // Audio payload tail preserved after rewrite
            val writtenBytes = mp3File.readBytes()
            assertTrue(writtenBytes.size >= 5)
            assertArrayEquals(
                byteArrayOf(0x11, 0x22, 0x33, 0x44, 0x55),
                writtenBytes.copyOfRange(writtenBytes.size - 5, writtenBytes.size),
            )

            // 4. One-click restore from .cloudy.bak restores exact original file
            val restoreResult = SafeTagFileWriter.restoreFromBackup(mp3File.absolutePath)
            assertEquals(TagWriteStatus.WRITTEN_WITH_BACKUP, restoreResult.status)
            assertArrayEquals(originalBytes, mp3File.readBytes())
            assertFalse(backupFile.exists())
        } finally {
            tempDir.deleteRecursively()
        }
    }

    // =========================================================================
    // H05: Smart Duplicate Song Analysis (All 6 Categories)
    // =========================================================================

    @Test
    fun smartDuplicateAnalyzer_classifiesAllSixCategoriesAccurately() {
        val tracks = listOf(
            // 1. EXACT_FILE (identical URI)
            sampleTrack(
                id = "exact:1",
                title = "七里香",
                artist = "周杰伦",
                album = "七里香",
                uri = "file:///storage/emulated/0/Music/qilixiang.flac",
            ),
            sampleTrack(
                id = "exact:2",
                title = "七里香",
                artist = "周杰伦",
                album = "七里香",
                uri = "file:///storage/emulated/0/Music/qilixiang.flac",
            ),

            // 2. SAME_RECORDING_DIFF_SOURCE (local vs cloud)
            sampleTrack(
                id = "local:ms:10",
                title = "晴天",
                artist = "周杰伦",
                album = "叶惠美",
                uri = "content://media/external/audio/media/10",
                sourceId = "local",
            ),
            sampleTrack(
                id = "cloud:10",
                title = "晴天",
                artist = "周杰伦",
                album = "叶惠美",
                uri = "https://cloud.example.invalid/stream/10",
                sourceId = "cloud",
            ),

            // 3. DIFF_QUALITY_VERSION (FLAC 96kHz vs MP3 128kbps, same source)
            sampleTrack(
                id = "local:ms:20",
                title = "稻香",
                artist = "周杰伦",
                album = "魔杰座",
                uri = "file:///music/daoxiang_hires.flac",
                format = "FLAC",
                bitrateKbps = 2800,
                sampleRateHz = 96_000,
            ),
            sampleTrack(
                id = "local:ms:21",
                title = "稻香",
                artist = "周杰伦",
                album = "魔杰座",
                uri = "file:///music/daoxiang.mp3",
                format = "MP3",
                bitrateKbps = 128,
                sampleRateHz = 44_100,
            ),

            // 4. SAME_TITLE_DIFF_ARTIST (same song title, different artists)
            sampleTrack(
                id = "local:ms:30",
                title = "红豆",
                artist = "王菲",
                album = "唱游",
                uri = "file:///music/hongdou_wf.flac",
            ),
            sampleTrack(
                id = "local:ms:31",
                title = "红豆",
                artist = "方大同",
                album = "可啦思刻",
                uri = "file:///music/hongdou_fdt.flac",
            ),

            // 5. SAME_TITLE_DIFF_ALBUM (same title & artist, different albums, same source & spec)
            sampleTrack(
                id = "local:ms:40",
                title = "十年",
                artist = "陈奕迅",
                album = "黑白灰",
                uri = "file:///music/shinian_hbh.flac",
            ),
            sampleTrack(
                id = "local:ms:41",
                title = "十年",
                artist = "陈奕迅",
                album = "精选辑",
                uri = "file:///music/shinian_best.flac",
            ),

            // 6. VERSION_VARIANT_LIVE_COVER (studio vs Live)
            sampleTrack(
                id = "local:ms:50",
                title = "海阔天空",
                artist = "Beyond",
                album = "乐与怒",
                uri = "file:///music/haikuo_studio.flac",
            ),
            sampleTrack(
                id = "local:ms:51",
                title = "海阔天空 (Live)",
                artist = "Beyond",
                album = "1991生命接触演唱会",
                uri = "file:///music/haikuo_live.flac",
            ),
        )

        val groups = SmartDuplicateAnalyzer.analyze(tracks)
        val categories = groups.map { it.category }.toSet()

        assertTrue(DuplicateCategory.EXACT_FILE in categories)
        assertTrue(DuplicateCategory.SAME_RECORDING_DIFF_SOURCE in categories)
        assertTrue(DuplicateCategory.DIFF_QUALITY_VERSION in categories)
        assertTrue(DuplicateCategory.SAME_TITLE_DIFF_ARTIST in categories)
        assertTrue(DuplicateCategory.SAME_TITLE_DIFF_ALBUM in categories)
        assertTrue(DuplicateCategory.VERSION_VARIANT_LIVE_COVER in categories)

        // Verify DIFF_QUALITY_VERSION recommends keeping the Hi-Res FLAC over 128k MP3
        val qualityGroup = groups.first { it.category == DuplicateCategory.DIFF_QUALITY_VERSION }
        val suggested = SmartDuplicateAnalyzer.suggestBestTrackToKeep(qualityGroup)
        assertNotNull(suggested)
        assertEquals("local:ms:20", suggested!!.identityKey)
    }
}
