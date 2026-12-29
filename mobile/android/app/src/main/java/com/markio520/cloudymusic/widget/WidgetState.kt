package com.markio520.cloudymusic.widget

import com.markio520.cloudymusic.model.effectiveLyricPositionMs
import com.markio520.cloudymusic.model.lyricIndexAt
import com.markio520.cloudymusic.playback.PlaybackUiState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject

internal fun widgetLyric(state: PlaybackUiState, offsetMs: Long): String {
    if (state.currentTrack == null || state.lyricsPlain || state.lyrics.isEmpty()) return ""
    val at = effectiveLyricPositionMs(state.positionMs, offsetMs)
    val line = state.lyrics.getOrNull(lyricIndexAt(state.lyrics, at)) ?: return ""
    if (line.endMs > line.startMs && at >= line.endMs) return ""
    return line.text.lineSequence().firstOrNull()?.trim().orEmpty().take(160)
}

/** What the home screen widgets show. Kept on disk, so they are not blank after the process was ended. */
internal data class WidgetState(
    val trackKey: String = "",
    val title: String = "",
    val artist: String = "",
    val album: String = "",
    val coverUri: String = "",
    val playing: Boolean = false,
    val favorite: Boolean = false,
    /** 0..1000 */
    val progress: Int = 0,
    // Only the active line is sent to the launcher. Never persist lyrics in the widget cache.
    val lyric: String = "",
) {
    val hasTrack: Boolean get() = trackKey.isNotEmpty()
    val caption: String get() = lyric.ifBlank { album.ifBlank { "Cloudy" } }

    fun toJson(): String = JSONObject()
        .put("trackKey", trackKey).put("title", title).put("artist", artist).put("album", album)
        .put("coverUri", coverUri).put("playing", playing).put("favorite", favorite).put("progress", progress)
        .toString()

    companion object {
        fun fromJson(raw: String): WidgetState = runCatching {
            val o = JSONObject(raw)
            WidgetState(
                trackKey = o.getString("trackKey"),
                title = o.optString("title"),
                artist = o.optString("artist"),
                album = o.optString("album"),
                coverUri = o.optString("coverUri"),
                playing = o.optBoolean("playing"),
                favorite = o.optBoolean("favorite"),
                progress = o.optInt("progress").coerceIn(0, 1000),
            )
        }.getOrDefault(WidgetState())
    }
}

/**
 * The only way to the widgets: one change at a time. A change is drawn at once with the cover at hand, a cover that
 * still has to be loaded follows by itself and is dropped when another song has taken over meanwhile.
 */
internal class WidgetUpdates<Cover : Any>(
    private val scope: CoroutineScope,
    private val stored: () -> Pair<WidgetState, Cover?>,
    private val store: (WidgetState) -> Unit,
    private val load: suspend (coverUri: String) -> Cover?,
    private val storeCover: (Cover) -> Unit,
    private val draw: suspend (WidgetState, Cover?) -> Unit,
) {
    private val turn = Mutex()
    private var shown: WidgetState? = null
    private var cover: Pair<String, Cover>? = null
    private var loading: Pair<String, Job>? = null

    /** [change] gets what is shown now, from disk in a fresh process. */
    suspend fun update(skipUnchanged: Boolean = false, change: (WidgetState) -> WidgetState) = turn.withLock {
        val before = shown ?: stored().let { (state, picture) ->
            if (picture != null) cover = state.coverUri to picture
            state
        }
        val next = change(before)
        if (skipUnchanged && next == before) return@withLock
        shown = next
        if (next.copy(lyric = "") != before.copy(lyric = "")) store(next.copy(lyric = ""))
        val picture = cover?.takeIf { it.first == next.coverUri }?.second
        draw(next, picture)
        if (picture == null && next.coverUri.isNotEmpty() && loading?.takeIf { it.second.isActive }?.first != next.coverUri) {
            loading?.second?.cancel()
            loading = next.coverUri to scope.launch { bring(next.coverUri) }
        }
    }

    private suspend fun bring(uri: String) {
        val picture = withTimeoutOrNull(COVER_TIMEOUT_MS) { load(uri) } ?: return
        turn.withLock {
            val now = shown?.takeIf { it.coverUri == uri } ?: return
            cover = uri to picture
            storeCover(picture)
            draw(now, picture)
        }
    }

    companion object {
        const val COVER_TIMEOUT_MS = 8_000L
    }
}
