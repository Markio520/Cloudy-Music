package com.markio520.cloudymusic

import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor
import com.markio520.cloudymusic.data.audio.ArrayAudioBytes
import com.markio520.cloudymusic.data.audio.ReplayGainInfo
import com.markio520.cloudymusic.data.audio.ReplayGainReader
import com.markio520.cloudymusic.playback.AudioEffectManager
import com.markio520.cloudymusic.playback.AudioEffectUnits
import com.markio520.cloudymusic.playback.BassBoostUnit
import com.markio520.cloudymusic.playback.ChannelBalanceAudioProcessor
import com.markio520.cloudymusic.playback.EqualizerUnit
import com.markio520.cloudymusic.playback.HeadsetClicks
import com.markio520.cloudymusic.playback.LoudnessCache
import com.markio520.cloudymusic.playback.crossfadeVolumes
import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class AudioChainTest {
    // ---- loudness tags ----

    private fun bytes(write: ByteArrayOutputStream.() -> Unit) = ByteArrayOutputStream().apply(write).toByteArray()
    private fun ByteArrayOutputStream.text(value: String) = write(value.toByteArray())
    private fun ByteArrayOutputStream.be(value: Int) = write(ByteBuffer.allocate(4).putInt(value).array())
    private fun ByteArrayOutputStream.le(value: Int) = write(ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(value).array())
    private fun ByteArrayOutputStream.syncSafe(v: Int) = write(byteArrayOf((v shr 21 and 127).toByte(), (v shr 14 and 127).toByte(), (v shr 7 and 127).toByte(), (v and 127).toByte()))

    private fun comments(vararg entries: String) = bytes {
        le(4); text("test"); le(entries.size)
        entries.forEach { le(it.toByteArray().size); text(it) }
    }

    private fun read(file: ByteArray): ReplayGainInfo = ReplayGainReader.read(ArrayAudioBytes(file))

    private val bigCover = ByteArray(5 * 1024 * 1024)

    @Test
    fun flacGainIsFoundBehindALargeCover() {
        val tags = comments("TITLE=x", "replaygain_track_gain=-6.50 dB", "REPLAYGAIN_TRACK_PEAK=0.98")
        val info = read(bytes {
            text("fLaC")
            be(6 shl 24 or bigCover.size); write(bigCover)
            be((0x84 shl 24) or tags.size); write(tags)
        })
        assertEquals(-6.5f, info.trackGainDb!!, 0.001f)
        assertEquals(0.98f, info.trackPeak!!, 0.001f)
    }

    @Test
    fun id3GainIsFoundBehindALargeCoverInBothVersionsAndEncodings() {
        for (version in 3..4) {
            val utf16 = byteArrayOf(1) + "REPLAYGAIN_TRACK_GAIN\u0000".toByteArray(Charsets.UTF_16) + "-3.2 dB".toByteArray(Charsets.UTF_16)
            val latin = byteArrayOf(0) + "REPLAYGAIN_ALBUM_GAIN\u0000+1.5 dB".toByteArray()
            val frames = bytes {
                for ((id, body) in listOf("APIC" to bigCover, "TXXX" to utf16, "TXXX" to latin)) {
                    text(id); if (version == 4) syncSafe(body.size) else be(body.size); write(ByteArray(2)); write(body)
                }
            }
            val info = read(bytes { text("ID3"); write(byteArrayOf(version.toByte(), 0, 0)); syncSafe(frames.size); write(frames); write(ByteArray(64)) })
            assertEquals(-3.2f, info.trackGainDb!!, 0.001f)
            assertEquals(1.5f, info.albumGainDb!!, 0.001f)
        }
    }

    @Test
    fun oggCommentsMayRunOverSeveralPagesAndOpusUsesR128() {
        val packet = "OpusTags".toByteArray() + comments("COVER=" + "a".repeat(300), "R128_TRACK_GAIN=-1280")
        fun page(body: ByteArray, ends: Boolean) = bytes {
            text("OggS"); write(ByteArray(22))
            val full = body.size / 255
            val table = ByteArray(full) { 255.toByte() } + if (ends) byteArrayOf((body.size % 255).toByte()) else ByteArray(0)
            write(table.size); write(table); write(body)
        }
        val info = read(page(ByteArray(19), true) + page(packet.copyOf(255), false) + page(packet.copyOfRange(255, packet.size), true))
        // −1280 / 256 = −5 dB for −23 LUFS, which is 0 dB for the −18 of ReplayGain.
        assertEquals(0f, info.trackGainDb!!, 0.001f)
    }

    @Test
    fun mp4AndApeTagsAreRead() {
        fun atom(name: String, body: ByteArray) = bytes { be(8 + body.size); text(name); write(body) }
        val free = atom("----", atom("mean", ByteArray(4) + "com.apple.iTunes".toByteArray()) +
            atom("name", ByteArray(4) + "replaygain_track_gain".toByteArray()) + atom("data", ByteArray(8) + "-7.1 dB".toByteArray()))
        val mp4 = atom("ftyp", ByteArray(8)) + atom("mdat", bigCover) +
            atom("moov", atom("trak", ByteArray(50)) + atom("udta", atom("meta", ByteArray(4) + atom("hdlr", ByteArray(9)) + atom("ilst", atom("covr", bigCover) + free))))
        assertEquals(-7.1f, read(mp4).trackGainDb!!, 0.001f)

        val item = bytes { le(7); le(0); text("REPLAYGAIN_TRACK_GAIN\u0000"); text("-2.0 dB") }
        val footer = bytes { text("APETAGEX"); le(2000); le(item.size + 32); le(1); le(0); write(ByteArray(8)) }
        val mp3 = byteArrayOf(0xFF.toByte(), 0xFB.toByte()) + ByteArray(500_000) + item + footer
        assertEquals(-2f, read(mp3).trackGainDb!!, 0.001f)
        assertEquals(-2f, read(mp3 + "TAG".toByteArray() + ByteArray(125)).trackGainDb!!, 0.001f)
    }

    @Test
    fun damagedFilesGiveNothingInsteadOfFailing() {
        assertNull(read(ByteArray(0)).trackGainDb)
        assertNull(read("fLaC".toByteArray() + byteArrayOf(4, 127, 127, 127)).trackGainDb)
        assertNull(read("OggS".toByteArray()).trackGainDb)
        assertNull(read(bytes { text("ID3"); write(byteArrayOf(4, 0, 0)); syncSafe(1 shl 20); text("TXXX") }).trackGainDb)
    }

    @Test
    fun tagsAreReadOnceUntilTheFileChanges() {
        val cache = LoudnessCache(limit = 2)
        var reads = 0
        fun get(key: String) = cache.get(key) { reads++; ReplayGainInfo(trackGainDb = -1f) }
        repeat(3) { get("a@1") }
        assertEquals(1, reads)
        get("a@2")
        assertEquals(2, reads)
        get("b"); get("a@1")
        assertEquals(4, reads)
    }

    // ---- processing ----

    private fun ChannelBalanceAudioProcessor.run(channels: Int, vararg samples: Short): List<Short> {
        configure(AudioProcessor.AudioFormat(50, channels, C.ENCODING_PCM_16BIT)) // 50 Hz: a gain change is complete after one frame
        flush()
        val input = ByteBuffer.allocateDirect(samples.size * 2).order(ByteOrder.nativeOrder())
        samples.forEach(input::putShort)
        input.flip()
        queueInput(input)
        return output.order(ByteOrder.nativeOrder()).asShortBuffer().let { out -> List(out.remaining()) { out.get() } }
    }

    @Test
    fun loudnessAppliesToSurroundButBalanceOnlyToStereo() {
        val processor = ChannelBalanceAudioProcessor()
        processor.setReplayGain(0.5f)
        processor.setBalance(1f)
        assertEquals(List<Short>(6) { 500 }, processor.run(6, 1000, 1000, 1000, 1000, 1000, 1000))
        val (left, right) = processor.run(2, 1000, 1000)
        assertTrue(left < right)
        assertEquals(500, right.toInt())
    }

    @Test
    fun crossfadeKeepsTheLoudness() {
        assertEquals(1f to 0f, crossfadeVolumes(0f))
        for (step in 0..10) {
            val (out, incoming) = crossfadeVolumes(step / 10f)
            assertEquals(1f, out * out + incoming * incoming, 0.001f)
        }
        assertEquals(1f, crossfadeVolumes(1f).second, 0.001f)
    }

    // ---- headset button ----

    @Test
    fun oneTwoAndThreeClicksEachDoOneThing() = runTest {
        val done = mutableListOf<Int>()
        val clicks = HeadsetClicks(this, 400L) { done += it }
        for (count in 1..3) {
            done.clear()
            repeat(count) {
                clicks.click()
                advanceTimeBy(150L)
            }
            // The first click of several must not pause the music.
            if (count < 3) assertTrue(done.isEmpty())
            advanceUntilIdle()
            assertEquals(listOf(count), done)
        }
    }

    // ---- equalizer ----

    private class Unit5 : EqualizerUnit {
        val levels = IntArray(5)
        var released = false
        override val minMb = -1500
        override val maxMb = 1500
        override val centerFreqsHz = listOf(60, 230, 910, 3600, 14000)
        override var enabled = false
        override fun setLevel(band: Int, levelMb: Int) { levels[band] = levelMb }
        override fun release() { released = true }
    }

    private class Units(var refuse: Exception?) : AudioEffectUnits {
        var tries = 0
        var control: ((Boolean) -> Unit)? = null
        val built = mutableListOf<Unit5>()
        override fun equalizer(session: Int, onControl: (Boolean) -> Unit): EqualizerUnit {
            tries++
            refuse?.let { throw it }
            control = onControl
            return Unit5().also { built += it }
        }
        override fun bassBoost(session: Int): BassBoostUnit? = null
    }

    private fun manager(units: Units): AudioEffectManager {
        val saved = HashMap<String, String>()
        return AudioEffectManager({ key, default -> saved[key] ?: default }, saved::set, units = units)
    }

    @Test
    fun aRefusedEqualizerIsTriedAgainWithoutLosingTheSettings() {
        val units = Units(IllegalStateException("busy"))
        val manager = manager(units)
        manager.setEnabled(true)
        manager.setBandLevel(0, 600)
        manager.attachToAudioSession(7)
        assertFalse(manager.state.value.supported)
        units.refuse = null
        manager.retryIfRefused()
        assertTrue(manager.state.value.supported)
        assertNull(manager.state.value.unsupportedReason)
        assertEquals(600, units.built.single().levels[0])
        assertTrue(units.built.single().enabled)
        manager.retryIfRefused()
        assertEquals(2, units.tries)
    }

    @Test
    fun aDeviceWithoutEqualizerIsNotAskedAgain() {
        val units = Units(UnsupportedOperationException())
        val manager = manager(units)
        manager.attachToAudioSession(7)
        manager.retryIfRefused()
        assertEquals(1, units.tries)
        assertNotNull(manager.state.value.unsupportedReason)
    }

    @Test
    fun anEqualizerTakenAwayIsReleasedAndBuiltAnew() {
        val units = Units(null)
        val manager = manager(units)
        manager.attachToAudioSession(7)
        units.control!!(false)
        manager.retryIfRefused()
        assertEquals(2, units.built.size)
        assertTrue(units.built.first().released)
        assertFalse(units.built.last().released)
    }
}
