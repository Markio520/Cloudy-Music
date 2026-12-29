package com.markio520.cloudymusic.data

import android.content.Context
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.formatLyricsForCopy
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope

/** One set of lyrics the listener can switch to. */
data class LyricVersion(
    val title: String,
    /** Where it comes from, with artist and length when a source named them. */
    val detail: String,
    val text: String,
    val byWord: Boolean,
    val translated: Boolean,
    /** Plain text from the same parse as the format badges. The original is kept for playback. */
    val preview: String = text,
)

/** How many search results are asked for their lyrics. */
internal const val LYRIC_VERSION_RESULTS = 8

/** A candidate before its text is read: [lyrics] may be slow. */
internal class LyricOffer(val title: String, val detail: String, val lyrics: suspend () -> String)

/** Reads all [offers] at once; drops the empty ones, those without any line and repeats of the same text. */
internal suspend fun readLyricOffers(
    offers: List<LyricOffer>,
    parse: suspend (String) -> List<LyricLine>,
): List<LyricVersion> = coroutineScope {
    offers.map { offer -> async { offer to offer.lyrics() } }.awaitAll()
        .filter { it.second.isNotBlank() }
        .distinctBy { it.second.trim() }
        .mapNotNull { (offer, text) ->
            val lines = parse(text)
            if (lines.isEmpty()) return@mapNotNull null
            LyricVersion(
                offer.title, offer.detail, text,
                byWord = lines.any { it.words.isNotEmpty() },
                translated = lines.any { it.translation.isNotBlank() },
                preview = formatLyricsForCopy(lines, LyricDisplayMode.BILINGUAL),
            )
        }
}

/**
 * Versions for [track]: the ones inside its file, the one of its own source, and those of the songs the
 * enabled sources find for [query]. Without sources only the file's own are left.
 */
suspend fun findLyricVersions(
    context: Context,
    repo: CloudyRepository,
    track: TrackItem,
    audioFile: String?,
    query: String,
): List<LyricVersion> {
    val offers = mutableListOf<LyricOffer>()
    if (audioFile != null) {
        offers += LyricOffer(track.title, "内嵌歌词") { LocalAudioScanner.embeddedLyrics(context, track.copy(uri = audioFile)) }
    }
    if (track.rawSourceJson.isNotBlank()) {
        offers += LyricOffer(track.title, listOf(track.artist, "当前音源").filter { it.isNotBlank() }.joinToString(" · ")) {
            repo.fetchDeclarativeLyrics(track).orEmpty()
        }
    }
    if (query.isNotBlank()) {
        val found = repo.searchDeclarativeSources(query.trim()).data.orEmpty().take(LYRIC_VERSION_RESULTS)
        found.forEach { song ->
            val seconds = song.durationMs / 1000
            val detail = listOf(
                song.artists.joinToString("/"),
                if (seconds > 0) "%d:%02d".format(seconds / 60, seconds % 60) else "",
                "在线",
            ).filter { it.isNotBlank() }.joinToString(" · ")
            offers += LyricOffer(song.title, detail) {
                repo.fetchDeclarativeLyrics(track.copy(rawSourceJson = song.rawJson)).orEmpty()
            }
        }
    }
    return readLyricOffers(offers) { CloudyCore.parseLyrics(it).data?.lines.orEmpty() }
}
