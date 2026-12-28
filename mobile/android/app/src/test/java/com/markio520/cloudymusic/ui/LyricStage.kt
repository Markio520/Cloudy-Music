package com.markio520.cloudymusic.ui

import android.graphics.Bitmap
import android.os.Handler
import android.os.Looper
import android.view.PixelCopy
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.LocalCalmMotion
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import java.io.File
import org.json.JSONObject
import org.robolectric.Shadows.shadowOf

/** The sample both ends draw: internal/lyrics/motion/testdata/preview.json. */
internal val lyricPreview: JSONObject by lazy {
    JSONObject(
        generateSequence(File("").absoluteFile) { it.parentFile }
            .map { File(it, "internal/lyrics/motion/testdata/preview.json") }
            .first { it.isFile }.readText(),
    )
}

internal val previewLines: List<LyricLine> by lazy {
    val lines = lyricPreview.getJSONArray("lines")
    List(lines.length()) { i ->
        val line = lines.getJSONObject(i)
        val words = line.getJSONArray("words")
        val timed = List(words.length()) { w ->
            words.getJSONObject(w).let { LyricWord(it.getString("text"), it.getLong("start"), it.getLong("end")) }
        }
        LyricLine(
            line.getLong("start"), line.getLong("end"), timed.joinToString("") { it.text }.trim(),
            translation = line.getString("translation"), timed = true, words = timed,
        )
    }
}

/** Every style, or those named in CLOUDY_STYLES when frames are kept. */
internal fun lyricStyles(): List<Array<Any>> {
    val asked = System.getenv("CLOUDY_STYLES").orEmpty().split(',').filter { it.isNotBlank() }
    return LyricMotionStyle.entries.filter { asked.isEmpty() || it.id in asked }.map { arrayOf(it) }
}

/** The whole player page on a clock of the test's: the player it follows reports about 16 times a second. */
internal class LyricStage(private val screen: ComposeScreen) {
    val compose = screen.compose
    var prefs by mutableStateOf(LyricsUserPrefs())
    var lines by mutableStateOf(previewLines)
    var playing by mutableStateOf(false)
    var speed by mutableStateOf(1f)
    var plain by mutableStateOf(false)
    var song by mutableStateOf("preview")
    var stage by mutableStateOf(PlayerStageStyle.LYRICS)
    var reduce by mutableStateOf(false)
    var calm by mutableStateOf(false)
    var reported by mutableLongStateOf(0L)
        private set
    var theme by mutableStateOf(ThemePreference.DARK)
    var scene: SceneSource? = null
    val seeks = mutableListOf<Long>()

    /** Where the player is, which [reported] follows. */
    var media = 0.0
        private set
    var wall = 0L
        private set
    private var sinceReport = 0L

    fun open(style: String, at: Long = 0L) {
        prefs = prefs.copy(motionStyle = style)
        media = at.toDouble()
        reported = at
        compose.setContent {
            CompositionLocalProvider(LocalReduceMotion provides reduce, LocalCalmMotion provides calm) {
                CloudyMusicTheme(theme) {
                    NowPlayingScreen(
                        playback = PlaybackUiState(
                            currentTrack = TrackItem(song, "晚风", "Cloudy", uri = "file:///$song.wav", durationMs = 20_000L),
                            durationMs = 20_000L, isPlaying = playing, playbackSpeed = speed, lyrics = lines, lyricsPlain = plain,
                        ),
                        position = { reported }, isFavorite = false, defaultStage = stage, swipeToSkip = true,
                        ambient = CoverPaletteExtractor.fallbackFor("preview"), onQueueChange = {}, onDismiss = {},
                        onCycleStageStyle = {}, onTogglePlay = {}, onNext = {}, onPrevious = {},
                        onSeek = { seeks += it; seek(it) }, onCyclePlayMode = {}, onToggleFavorite = {}, onAddToPlaylist = {},
                        lyricsPrefs = prefs, sceneSource = scene,
                    )
                }
            }
        }
        screen.settle()
        compose.mainClock.autoAdvance = false
        // The page fades in first.
        repeat(40) { frame(16, moves = false) }
    }

    fun seek(to: Long) {
        media = to.toDouble()
        reported = to
        sinceReport = 0
    }

    /** One frame [ms] on. */
    fun frame(ms: Long, moves: Boolean = true) {
        wall += ms
        if (playing && moves) {
            media += ms * speed
            sinceReport += ms
            if (sinceReport >= 60) {
                sinceReport = 0
                reported = media.toLong()
            }
        }
        idle()
        compose.mainClock.advanceTimeBy(ms, ignoreFrameDuration = true)
        idle()
    }

    fun play(ms: Long, step: Long = 16) {
        playing = true
        var left = ms
        while (left > 0) {
            frame(minOf(step, left))
            left -= step
        }
    }

    /** Runs what is due without waiting for the test clock, which the test itself moves. */
    private fun idle() = shadowOf(Looper.getMainLooper()).idle()

    private var page: Bitmap? = null

    /** As the renderer composes the page's layers, not a software drawing of them: blur and moved layers are in it. */
    fun picture(): Bitmap {
        System.setProperty("robolectric.pixelCopyRenderMode", "hardware")
        val window = compose.activity.window
        val view = window.decorView
        val bitmap = page ?: Bitmap.createBitmap(view.width, view.height, Bitmap.Config.ARGB_8888).also { page = it }
        var result = -1
        PixelCopy.request(window, bitmap, { result = it }, Handler(Looper.getMainLooper()))
        idle()
        check(result == PixelCopy.SUCCESS) { "PixelCopy: $result" }
        return bitmap
    }

    fun save(file: File, width: Int = 0, quality: Int = 60) {
        val from = picture()
        val out = if (width == 0) from else Bitmap.createScaledBitmap(from, width, from.height * width / from.width, true)
        file.parentFile!!.mkdirs()
        file.outputStream().use {
            val format = if (file.extension == "webp") Bitmap.CompressFormat.WEBP_LOSSY else Bitmap.CompressFormat.PNG
            out.compress(format, quality, it)
        }
        if (out !== from) out.recycle()
    }
}
