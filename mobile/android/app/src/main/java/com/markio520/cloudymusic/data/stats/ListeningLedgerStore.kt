package com.markio520.cloudymusic.data.stats

import android.content.Context
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Locale
import java.util.UUID
import kotlin.math.roundToInt

/**
 * Normalized playback entry sources recorded in the listening ledger.
 */
object ListeningPlaySources {
    const val FM = "fm"
    const val DAILY = "daily"
    const val PLAYLIST = "playlist"
    const val LIKED = "liked"
    const val ALBUM = "album"
    const val ARTIST = "artist"
    const val SEARCH = "search"
    const val LOCAL = "local"
    const val RECENT = "recent"
    const val HOME = "home"
    const val OTHER = "other"

    private val allowed = setOf(
        FM, DAILY, PLAYLIST, LIKED, ALBUM, ARTIST, SEARCH, LOCAL, RECENT, HOME, OTHER,
    )

    fun normalize(raw: String?): String {
        val value = raw?.trim()?.lowercase(Locale.ROOT).orEmpty()
        return if (value in allowed) value else OTHER
    }
}

enum class StatsExportFormat(
    val label: String,
    val mimeType: String,
    val extension: String,
) {
    JSON("JSON", "application/json", "json"),
    CSV("CSV", "text/csv", "csv"),
}

enum class RankBy(val label: String) {
    PLAY_COUNT("按次数"),
    DURATION("按时长"),
}

sealed class StatsPeriod(val label: String) {
    data object Today : StatsPeriod("今日")
    data object Last7Days : StatsPeriod("近7天")
    data object Last30Days : StatsPeriod("近30天")
    data object ThisMonth : StatsPeriod("本月")
    data object ThisYear : StatsPeriod("本年")
    data class Custom(val startMs: Long, val endMs: Long) : StatsPeriod("自定义")
}

/**
 * T01: Single real listening event persisted in the standalone listening ledger.
 */
data class ListeningEvent(
    val id: String,
    val identityKey: String,
    val title: String,
    val artist: String,
    val album: String = "",
    val sourceId: String = "local",
    val sourceKey: String = "",
    val format: String = "",
    val isLocal: Boolean = sourceId == "local",
    val isLossless: Boolean = false,
    val startedAtMs: Long,
    val effectiveDurationMs: Long,
    val trackDurationMs: Long = 0L,
    val completed: Boolean = false,
    val skipped: Boolean = false,
    val repeated: Boolean = false,
    val playSource: String = ListeningPlaySources.OTHER,
) {
    fun isEffectivePlay(): Boolean {
        if (completed) return true
        if (effectiveDurationMs >= EFFECTIVE_PLAY_MIN_MS) return true
        if (trackDurationMs > 0L && effectiveDurationMs >= (trackDurationMs * EFFECTIVE_PLAY_RATIO).toLong()) {
            return true
        }
        return false
    }

    companion object {
        const val EFFECTIVE_PLAY_MIN_MS: Long = 30_000L
        const val EFFECTIVE_PLAY_RATIO: Double = 0.8
    }
}

/**
 * Aggregated per-track stats exported for recommendation engine and smart playlists.
 */
data class TrackPlayStats(
    val identityKey: String,
    val playCount: Int,
    val effectivePlayCount: Int,
    val completedCount: Int,
    val skipCount: Int,
    val repeatCount: Int,
    val totalEffectiveDurationMs: Long,
    val lastPlayedAtMs: Long,
    val firstPlayedAtMs: Long,
)

/**
 * T02: Listening stats home overview summary.
 */
data class ListeningOverview(
    val todayDurationMs: Long,
    val totalDurationMs: Long,
    val totalEffectivePlays: Int,
    val distinctTrackCount: Int,
    val frequentArtistCount: Int,
    val streakDays: Int,
    val losslessRatioPercent: Int,
    val localRatioPercent: Int,
    val onlineRatioPercent: Int,
    val localPlayCount: Int,
    val onlinePlayCount: Int,
    val earliestRecordedAtMs: Long?,
)

data class DailyListeningPoint(
    val date: LocalDate,
    val label: String,
    val durationMs: Long,
    val playCount: Int,
)

data class CalendarDayCell(
    val date: LocalDate,
    val durationMs: Long,
    val playCount: Int,
    val intensityLevel: Int,
)

data class TrackRankEntry(
    val identityKey: String,
    val title: String,
    val artist: String,
    val album: String,
    val sourceId: String,
    val format: String,
    val isLocal: Boolean,
    val isLossless: Boolean,
    val playCount: Int,
    val totalDurationMs: Long,
)

data class ArtistRankEntry(
    val artist: String,
    val playCount: Int,
    val totalDurationMs: Long,
    val distinctTrackCount: Int,
)

data class AlbumRankEntry(
    val album: String,
    val artist: String,
    val playCount: Int,
    val totalDurationMs: Long,
    val distinctTrackCount: Int,
)

/**
 * T03: Period listening report built strictly from real recorded ledger events.
 */
data class PeriodReport(
    val period: StatsPeriod,
    val rangeStartMs: Long,
    val rangeEndMs: Long,
    val totalDurationMs: Long,
    val totalEffectivePlays: Int,
    val dailyTrend: List<DailyListeningPoint>,
    val hourlyDistribution: IntArray,
    val hourlyDurationMs: LongArray,
    val calendarHeatmap: List<CalendarDayCell>,
    val topTracks: List<TrackRankEntry>,
    val topArtists: List<ArtistRankEntry>,
    val topAlbums: List<AlbumRankEntry>,
    val scopeDescription: String,
    val methodologyNote: String,
) {
    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (other !is PeriodReport) return false
        return period == other.period &&
            rangeStartMs == other.rangeStartMs &&
            rangeEndMs == other.rangeEndMs &&
            totalDurationMs == other.totalDurationMs &&
            totalEffectivePlays == other.totalEffectivePlays &&
            dailyTrend == other.dailyTrend &&
            hourlyDistribution.contentEquals(other.hourlyDistribution) &&
            hourlyDurationMs.contentEquals(other.hourlyDurationMs) &&
            calendarHeatmap == other.calendarHeatmap &&
            topTracks == other.topTracks &&
            topArtists == other.topArtists &&
            topAlbums == other.topAlbums &&
            scopeDescription == other.scopeDescription &&
            methodologyNote == other.methodologyNote
    }

    override fun hashCode(): Int {
        var result = period.hashCode()
        result = 31 * result + rangeStartMs.hashCode()
        result = 31 * result + rangeEndMs.hashCode()
        result = 31 * result + totalDurationMs.hashCode()
        result = 31 * result + totalEffectivePlays
        result = 31 * result + dailyTrend.hashCode()
        result = 31 * result + hourlyDistribution.contentHashCode()
        result = 31 * result + hourlyDurationMs.contentHashCode()
        result = 31 * result + calendarHeatmap.hashCode()
        result = 31 * result + topTracks.hashCode()
        result = 31 * result + topArtists.hashCode()
        result = 31 * result + topAlbums.hashCode()
        result = 31 * result + scopeDescription.hashCode()
        result = 31 * result + methodologyNote.hashCode()
        return result
    }
}

data class ListeningLedgerSnapshot(
    val events: List<ListeningEvent> = emptyList(),
    val recordingEnabled: Boolean = true,
    val readFailed: Boolean = false,
)

private val LOSSLESS_FORMATS = setOf("FLAC", "WAV", "ALAC", "APE", "DSD", "DFF", "DSF")

fun TrackItem.isLosslessAudio(): Boolean {
    val fmt = format.trim().uppercase(Locale.ROOT)
    return fmt in LOSSLESS_FORMATS
}

/**
 * T01: Real-time effective listening tracker.
 *
 * Accumulates duration strictly while `isPlaying == true && !isBuffering` using monotonic/wall clock
 * deltas. Pausing, buffering, seeking, or idle background states never inflate effective duration.
 */
class EffectiveListenTracker(
    private val clockMs: () -> Long = { System.currentTimeMillis() },
    recordingEnabled: Boolean = true,
    private val wallClockMs: () -> Long = clockMs,
    private val losslessCheck: (TrackItem) -> Boolean = TrackItem::isLosslessAudio,
    private val onEventFinalized: ((ListeningEvent) -> Unit)? = null,
) {
    private var recordingEnabledState: Boolean = recordingEnabled
    private var activeTrack: TrackItem? = null
    private var activePlaySource: String = ListeningPlaySources.OTHER
    private var sessionStartedAtMs: Long? = null
    private var seeked = false
    private var accumulatedEffectiveMs: Long = 0L
    private var isActivelyPlaying: Boolean = false
    private var lastActiveTickMs: Long = 0L
    private var lastFinalizedIdentityKey: String? = null

    val isRecordingEnabled: Boolean
        get() = recordingEnabledState

    val hasActiveTrack: Boolean
        get() = activeTrack != null

    fun setRecordingEnabled(enabled: Boolean, nowMs: Long = clockMs()) {
        if (recordingEnabledState == enabled) return
        if (!enabled) {
            // Stop accumulating and discard active unrecorded session when paused for privacy.
            isActivelyPlaying = false
            activeTrack = null
            lastFinalizedIdentityKey = null
            accumulatedEffectiveMs = 0L
            lastActiveTickMs = nowMs
        }
        recordingEnabledState = enabled
    }

    /**
     * Starts tracking a newly loaded track. If another track was active, finalizes it first.
     */
    fun onTrackStarted(
        track: TrackItem,
        playSource: String = ListeningPlaySources.OTHER,
        isPlaying: Boolean = true,
        isBuffering: Boolean = false,
        nowMs: Long = clockMs(),
    ): ListeningEvent? {
        val finalized = if (activeTrack != null) {
            finalizeCurrent(completed = false, explicitSkip = true, nowMs = nowMs)
        } else {
            null
        }
        if (!recordingEnabledState) {
            return finalized
        }
        activeTrack = track
        activePlaySource = ListeningPlaySources.normalize(playSource)
        sessionStartedAtMs = if (isPlaying && !isBuffering) wallClockMs() else null
        seeked = false
        accumulatedEffectiveMs = 0L
        isActivelyPlaying = isPlaying && !isBuffering
        lastActiveTickMs = nowMs
        return finalized
    }

    /**
     * Updates playback/buffering state. Only `isPlaying && !isBuffering` accumulates time.
     */
    fun onPlaybackStateChanged(
        isPlaying: Boolean,
        isBuffering: Boolean = false,
        nowMs: Long = clockMs(),
    ) {
        if (!recordingEnabledState || activeTrack == null) {
            isActivelyPlaying = false
            lastActiveTickMs = nowMs
            return
        }
        flushElapsed(nowMs)
        isActivelyPlaying = isPlaying && !isBuffering
        if (isActivelyPlaying && sessionStartedAtMs == null) sessionStartedAtMs = wallClockMs()
        lastActiveTickMs = nowMs
    }

    /**
     * Handles user seek without adding the position jump to effective listening duration.
     */
    fun onSeek(newPositionMs: Long, nowMs: Long = clockMs()) {
        if (!recordingEnabledState || activeTrack == null) return
        flushElapsed(nowMs)
        if (newPositionMs > accumulatedEffectiveMs) seeked = true
        lastActiveTickMs = nowMs
    }

    /**
     * Advances internal clock while playing (optional periodic checkpoint).
     */
    fun onTick(nowMs: Long = clockMs()) {
        if (!recordingEnabledState || activeTrack == null) return
        flushElapsed(nowMs)
    }

    /**
     * Pauses accumulation (e.g. player stopped or backgrounded while not playing).
     */
    fun flushAndPause(nowMs: Long = clockMs()) {
        if (activeTrack == null) return
        flushElapsed(nowMs)
        isActivelyPlaying = false
        lastActiveTickMs = nowMs
    }

    /**
     * Called when the current track plays naturally to completion.
     */
    fun onTrackCompleted(nowMs: Long = clockMs()): ListeningEvent? =
        finalizeCurrent(completed = true, explicitSkip = false, nowMs = nowMs)

    /**
     * Called when the user skips away from the current track before natural completion.
     */
    fun onTrackSkipped(nowMs: Long = clockMs()): ListeningEvent? =
        finalizeCurrent(completed = false, explicitSkip = true, nowMs = nowMs)

    fun currentEffectiveDurationMs(nowMs: Long = clockMs()): Long {
        if (activeTrack == null) return 0L
        val pending = if (isActivelyPlaying) (nowMs - lastActiveTickMs).coerceAtLeast(0L) else 0L
        return accumulatedEffectiveMs + pending
    }

    fun finalizeCurrent(
        completed: Boolean = false,
        explicitSkip: Boolean = false,
        nowMs: Long = clockMs(),
    ): ListeningEvent? {
        val track = activeTrack ?: return null
        flushElapsed(nowMs)
        val duration = accumulatedEffectiveMs.coerceAtLeast(0L)
        val startedAt = sessionStartedAtMs
        val source = activePlaySource

        // Reset session state before emitting callback
        activeTrack = null
        accumulatedEffectiveMs = 0L
        isActivelyPlaying = false
        lastActiveTickMs = nowMs

        if (!recordingEnabledState) return null
        // A restored but paused queue or a failed URI never constitutes a listening event.
        if (duration == 0L || startedAt == null) return null

        val heardEnd = completed && (!seeked || (track.durationMs > 0L &&
            duration >= track.durationMs * ListeningEvent.EFFECTIVE_PLAY_RATIO))
        val isEffective = heardEnd ||
            duration >= ListeningEvent.EFFECTIVE_PLAY_MIN_MS ||
            (track.durationMs > 0L && duration >= (track.durationMs * ListeningEvent.EFFECTIVE_PLAY_RATIO).toLong())
        val skipped = explicitSkip && !completed && !isEffective
        val repeated = lastFinalizedIdentityKey != null && lastFinalizedIdentityKey == track.identityKey
        lastFinalizedIdentityKey = track.identityKey

        val event = ListeningEvent(
            id = UUID.randomUUID().toString(),
            identityKey = track.identityKey,
            title = track.title,
            artist = track.artist,
            album = track.album,
            sourceId = track.sourceId,
            sourceKey = track.sourceKey,
            format = track.format,
            isLocal = track.isLocal,
            isLossless = losslessCheck(track),
            startedAtMs = startedAt,
            effectiveDurationMs = duration,
            trackDurationMs = track.durationMs,
            completed = heardEnd,
            skipped = skipped,
            repeated = repeated,
            playSource = source,
        )
        onEventFinalized?.invoke(event)
        return event
    }

    private fun flushElapsed(nowMs: Long) {
        if (isActivelyPlaying) {
            val delta = (nowMs - lastActiveTickMs).coerceAtLeast(0L)
            accumulatedEffectiveMs += delta
        }
        lastActiveTickMs = nowMs
    }
}

/**
 * Standalone JSON-backed Listening Ledger & Analytics Engine (independent of legacy SQLite tables).
 * Persists to `<filesDir>/cloudy_listening_ledger.json` or any custom [File] injected for testing.
 */
class ListeningLedgerStore(
    private val storageFile: File,
) {
    constructor(context: Context) : this(File(context.filesDir, LEDGER_FILE_NAME))

    private val lock = Any()

    /**
     * Plays recorded since the main file was written, one JSON object per line. The main file names the
     * generation that belongs to it, so a crash while rewriting can neither repeat nor revive entries.
     */
    private var generation = 0
    private val appendFile get() = File("${storageFile.path}.new-$generation")
    private val _snapshot = MutableStateFlow(loadFromDisk())
    val snapshot: StateFlow<ListeningLedgerSnapshot> = _snapshot.asStateFlow()

    val isRecordingEnabled: Boolean
        get() = _snapshot.value.recordingEnabled

    fun getAllEvents(): List<ListeningEvent> = _snapshot.value.events

    fun reload(): ListeningLedgerSnapshot = synchronized(lock) {
        loadFromDisk().also { _snapshot.value = it }
    }

    fun setRecordingEnabled(enabled: Boolean) {
        synchronized(lock) {
            val current = _snapshot.value
            if (current.recordingEnabled == enabled) return
            check(!current.readFailed) { "原听歌账本无法读取，已保留文件并暂停写入" }
            val updated = current.copy(recordingEnabled = enabled)
            persistLocked(updated)
            _snapshot.value = updated
        }
    }

    fun recordEvent(event: ListeningEvent): Boolean {
        synchronized(lock) {
            val current = _snapshot.value
            if (!current.recordingEnabled) return false
            val updated = current.copy(events = current.events + event)
            appendLocked(listOf(event), updated)
            _snapshot.value = updated
            return true
        }
    }

    fun recordEvents(events: List<ListeningEvent>): Int {
        if (events.isEmpty()) return 0
        synchronized(lock) {
            val current = _snapshot.value
            if (!current.recordingEnabled) return 0
            val updated = current.copy(events = current.events + events)
            appendLocked(events, updated)
            _snapshot.value = updated
            return events.size
        }
    }

    /**
     * T05: Deletes all listening events matching [identityKey].
     */
    fun deleteByTrack(identityKey: String): Int {
        synchronized(lock) {
            val current = _snapshot.value
            val remaining = current.events.filterNot { it.identityKey == identityKey }
            val removed = current.events.size - remaining.size
            if (removed > 0) {
                val updated = current.copy(events = remaining)
                persistLocked(updated)
                _snapshot.value = updated
            }
            return removed
        }
    }

    /**
     * T05: Deletes all listening events with `startedAtMs` in `[startMs, endMs]`.
     */
    fun deleteByDateRange(startMs: Long, endMs: Long): Int {
        val low = minOf(startMs, endMs)
        val high = maxOf(startMs, endMs)
        synchronized(lock) {
            val current = _snapshot.value
            val remaining = current.events.filterNot { it.startedAtMs in low..high }
            val removed = current.events.size - remaining.size
            if (removed > 0) {
                val updated = current.copy(events = remaining)
                persistLocked(updated)
                _snapshot.value = updated
            }
            return removed
        }
    }

    /**
     * T05: Clears all recorded listening events while preserving the recordingEnabled preference.
     * An unreadable file is set aside first. Recording then stays paused until the user turns it on.
     */
    fun clearAll(): Int {
        synchronized(lock) {
            val current = _snapshot.value
            if (current.readFailed) {
                val backup = File(storageFile.parentFile, "${storageFile.name}.damaged-${System.currentTimeMillis()}")
                java.nio.file.Files.move(storageFile.toPath(), backup.toPath())
                val rebuilt = ListeningLedgerSnapshot(recordingEnabled = false)
                persistLocked(rebuilt)
                _snapshot.value = rebuilt
                return 0
            }
            val removed = current.events.size
            if (removed > 0) {
                val updated = current.copy(events = emptyList())
                persistLocked(updated)
                _snapshot.value = updated
            }
            return removed
        }
    }

    fun exportJson(events: List<ListeningEvent> = getAllEvents()): String =
        Companion.exportJson(events)

    fun exportCsv(events: List<ListeningEvent> = getAllEvents()): String =
        Companion.exportCsv(events)

    private fun loadFromDisk(): ListeningLedgerSnapshot {
        synchronized(lock) {
            if (!storageFile.exists()) return ListeningLedgerSnapshot(events = readAppended(emptyList()))
            return runCatching {
                val raw = storageFile.readText(Charsets.UTF_8)
                val root = JSONObject(raw)
                require(root.optInt("schemaVersion", 1) == SCHEMA_VERSION)
                val recordingEnabled = root.getBoolean("recordingEnabled")
                generation = root.optInt("appendGeneration", 0)
                val arr = root.getJSONArray("events")
                val events = ArrayList<ListeningEvent>(arr.length())
                for (i in 0 until arr.length()) {
                    val obj = arr.getJSONObject(i)
                    require(obj.getString("identityKey").isNotBlank())
                    events.add(eventFromJson(obj))
                }
                ListeningLedgerSnapshot(events = readAppended(events), recordingEnabled = recordingEnabled)
            }.getOrElse { ListeningLedgerSnapshot(recordingEnabled = false, readFailed = true) }
        }
    }

    private fun appendLocked(added: List<ListeningEvent>, updated: ListeningLedgerSnapshot) {
        if (appendFile.length() > MAX_APPENDED_BYTES) return persistLocked(updated)
        storageFile.parentFile?.mkdirs()
        // Starts with a line break, so a line cut off by a crash cannot swallow the next one.
        appendFile.appendText(added.joinToString("") { "\n" + eventsToJsonArray(listOf(it)).getJSONObject(0) }, Charsets.UTF_8)
    }

    private fun readAppended(saved: List<ListeningEvent>): List<ListeningEvent> {
        if (!appendFile.exists()) return saved
        return saved + appendFile.readLines(Charsets.UTF_8).mapNotNull { line ->
            if (line.isBlank()) null else runCatching { eventFromJson(JSONObject(line)) }.getOrNull()
        }.filter { it.identityKey.isNotBlank() }
    }

    private fun persistLocked(snapshot: ListeningLedgerSnapshot) {
        val parent = storageFile.parentFile
        if (parent != null && !parent.exists()) {
            parent.mkdirs()
        }
        val merged = appendFile
        val next = generation + 1
        File("${storageFile.path}.new-$next").delete()
        val root = JSONObject().apply {
            put("schemaVersion", SCHEMA_VERSION)
            put("appendGeneration", next)
            put("recordingEnabled", snapshot.recordingEnabled)
            put("updatedAtMs", System.currentTimeMillis())
            put("events", eventsToJsonArray(snapshot.events))
        }
        val content = root.toString()
        val tempFile = File(storageFile.parentFile ?: File("."), "${storageFile.name}.tmp")
        try {
            tempFile.writeText(content, Charsets.UTF_8)
            java.nio.file.Files.move(
                tempFile.toPath(), storageFile.toPath(),
                java.nio.file.StandardCopyOption.REPLACE_EXISTING,
                java.nio.file.StandardCopyOption.ATOMIC_MOVE,
            )
            generation = next
            merged.delete()
        } finally {
            tempFile.delete()
        }
    }

    companion object {
        const val LEDGER_FILE_NAME = "cloudy_listening_ledger.json"
        private const val SCHEMA_VERSION = 1
        private const val MAX_APPENDED_BYTES = 512 * 1024L
        private val DAY_LABEL_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("MM/dd", Locale.ROOT)
        private val FULL_DATE_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyy-MM-dd", Locale.ROOT)

        /**
         * Builds per-track play statistics for recommendation engine and smart playlists.
         */
        fun buildTrackPlayStatsMap(events: List<ListeningEvent>): Map<String, TrackPlayStats> {
            if (events.isEmpty()) return emptyMap()
            return events.groupBy { it.identityKey }.mapValues { (key, list) ->
                var effectiveCount = 0
                var completedCount = 0
                var skipCount = 0
                var repeatCount = 0
                var totalDuration = 0L
                var lastPlayed = Long.MIN_VALUE
                var firstPlayed = Long.MAX_VALUE
                for (e in list) {
                    if (e.isEffectivePlay()) effectiveCount++
                    if (e.completed) completedCount++
                    if (e.skipped) skipCount++
                    if (e.repeated) repeatCount++
                    totalDuration += e.effectiveDurationMs.coerceAtLeast(0L)
                    if (e.startedAtMs > lastPlayed) lastPlayed = e.startedAtMs
                    if (e.startedAtMs < firstPlayed) firstPlayed = e.startedAtMs
                }
                TrackPlayStats(
                    identityKey = key,
                    playCount = list.size,
                    effectivePlayCount = effectiveCount,
                    completedCount = completedCount,
                    skipCount = skipCount,
                    repeatCount = repeatCount,
                    totalEffectiveDurationMs = totalDuration,
                    lastPlayedAtMs = if (lastPlayed == Long.MIN_VALUE) 0L else lastPlayed,
                    firstPlayedAtMs = if (firstPlayed == Long.MAX_VALUE) 0L else firstPlayed,
                )
            }
        }

        /**
         * T02: Builds the home overview summary from real listening events.
         */
        fun buildOverview(
            events: List<ListeningEvent>,
            nowMs: Long = System.currentTimeMillis(),
            zoneId: ZoneId = ZoneId.systemDefault(),
        ): ListeningOverview {
            val effective = events.filter { it.isEffectivePlay() }
            if (effective.isEmpty()) {
                return ListeningOverview(
                    todayDurationMs = 0L,
                    totalDurationMs = 0L,
                    totalEffectivePlays = 0,
                    distinctTrackCount = 0,
                    frequentArtistCount = 0,
                    streakDays = 0,
                    losslessRatioPercent = 0,
                    localRatioPercent = 0,
                    onlineRatioPercent = 0,
                    localPlayCount = 0,
                    onlinePlayCount = 0,
                    earliestRecordedAtMs = null,
                )
            }

            val today = Instant.ofEpochMilli(nowMs).atZone(zoneId).toLocalDate()
            var todayDuration = 0L
            var totalDuration = 0L
            var losslessCount = 0
            var localCount = 0
            var earliest = Long.MAX_VALUE
            val distinctTracks = HashSet<String>()
            val distinctArtists = HashSet<String>()
            val activeDays = HashSet<LocalDate>()

            for (e in effective) {
                val dur = e.effectiveDurationMs.coerceAtLeast(0L)
                totalDuration += dur
                val day = Instant.ofEpochMilli(e.startedAtMs).atZone(zoneId).toLocalDate()
                activeDays.add(day)
                if (day == today) {
                    todayDuration += dur
                }
                if (e.isLossless) losslessCount++
                if (e.isLocal) localCount++
                distinctTracks.add(e.identityKey)
                val normalizedArtist = e.artist.trim()
                if (normalizedArtist.isNotEmpty()) {
                    distinctArtists.addAll(SmartDiscoveryEngine.splitArtists(normalizedArtist))
                }
                if (e.startedAtMs < earliest) earliest = e.startedAtMs
            }

            val totalPlays = effective.size
            val onlineCount = totalPlays - localCount
            val losslessPct = ((losslessCount * 100.0) / totalPlays).roundToInt().coerceIn(0, 100)
            val localPct = ((localCount * 100.0) / totalPlays).roundToInt().coerceIn(0, 100)
            val onlinePct = (100 - localPct).coerceIn(0, 100)
            val streak = computeStreakDays(activeDays, today)

            return ListeningOverview(
                todayDurationMs = todayDuration,
                totalDurationMs = totalDuration,
                totalEffectivePlays = totalPlays,
                distinctTrackCount = distinctTracks.size,
                frequentArtistCount = distinctArtists.size,
                streakDays = streak,
                losslessRatioPercent = losslessPct,
                localRatioPercent = localPct,
                onlineRatioPercent = onlinePct,
                localPlayCount = localCount,
                onlinePlayCount = onlineCount,
                earliestRecordedAtMs = if (earliest == Long.MAX_VALUE) null else earliest,
            )
        }

        /**
         * T03: Builds a period report (daily trend, 24h distribution, calendar heatmap, rankings).
         * Never fabricates or extrapolates legacy unrecorded listening history.
         */
        fun buildPeriodReport(
            events: List<ListeningEvent>,
            period: StatsPeriod,
            rankBy: RankBy = RankBy.PLAY_COUNT,
            nowMs: Long = System.currentTimeMillis(),
            zoneId: ZoneId = ZoneId.systemDefault(),
            rankingLimit: Int = 20,
        ): PeriodReport {
            val today = Instant.ofEpochMilli(nowMs).atZone(zoneId).toLocalDate()
            val (startDate, endDate, rangeStartMs, rangeEndMs) = resolvePeriodBounds(period, today, nowMs, zoneId)

            val filtered = events.filter {
                it.isEffectivePlay() && it.startedAtMs in rangeStartMs..rangeEndMs
            }

            val hourlyDistribution = IntArray(24)
            val hourlyDurationMs = LongArray(24)
            val dailyDurationMap = HashMap<LocalDate, Long>()
            val dailyCountMap = HashMap<LocalDate, Int>()

            var totalDuration = 0L
            for (e in filtered) {
                val dur = e.effectiveDurationMs.coerceAtLeast(0L)
                totalDuration += dur
                val zoned = Instant.ofEpochMilli(e.startedAtMs).atZone(zoneId)
                val day = zoned.toLocalDate()
                val hour = zoned.hour.coerceIn(0, 23)
                hourlyDistribution[hour] = hourlyDistribution[hour] + 1
                hourlyDurationMs[hour] = hourlyDurationMs[hour] + dur
                dailyDurationMap[day] = (dailyDurationMap[day] ?: 0L) + dur
                dailyCountMap[day] = (dailyCountMap[day] ?: 0) + 1
            }

            val totalDays = ChronoUnit.DAYS.between(startDate, endDate).coerceAtLeast(0L)
            // Keep sparse, very long custom ranges bounded by the number of active days.
            val dates = if (totalDays > 3660L) {
                (dailyDurationMap.keys + startDate + endDate).sorted()
            } else {
                (0L..totalDays).map { startDate.plusDays(it) }
            }
            val dailyTrend = dates.map { date ->
                DailyListeningPoint(
                    date = date,
                    label = date.format(if (totalDays >= 365L) FULL_DATE_FMT else DAY_LABEL_FMT),
                    durationMs = dailyDurationMap[date] ?: 0L,
                    playCount = dailyCountMap[date] ?: 0,
                )
            }

            // Calendar heatmap: cover the period window (at least last 28 days up to 84 days ending endDate)
            val heatmapDays = when {
                totalDays < 27L -> 27L
                totalDays > 83L -> 83L
                else -> totalDays
            }
            val heatmapStart = endDate.minusDays(heatmapDays)
            val maxDayDuration = dailyDurationMap.values.maxOrNull() ?: 0L
            val calendarHeatmap = ArrayList<CalendarDayCell>((heatmapDays + 1).toInt())
            var heatCursor = heatmapStart
            while (!heatCursor.isAfter(endDate)) {
                val dDur = dailyDurationMap[heatCursor] ?: 0L
                val dCnt = dailyCountMap[heatCursor] ?: 0
                val level = computeIntensityLevel(dDur, maxDayDuration)
                calendarHeatmap.add(
                    CalendarDayCell(
                        date = heatCursor,
                        durationMs = dDur,
                        playCount = dCnt,
                        intensityLevel = level,
                    ),
                )
                heatCursor = heatCursor.plusDays(1)
            }

            // Track rankings
            val trackComparator = when (rankBy) {
                RankBy.PLAY_COUNT -> compareByDescending<TrackRankEntry> { it.playCount }
                    .thenByDescending { it.totalDurationMs }
                    .thenBy { it.title }
                RankBy.DURATION -> compareByDescending<TrackRankEntry> { it.totalDurationMs }
                    .thenByDescending { it.playCount }
                    .thenBy { it.title }
            }
            val topTracks = filtered.groupBy { it.identityKey }.map { (key, list) ->
                val latest = list.maxBy { it.startedAtMs }
                TrackRankEntry(
                    identityKey = key,
                    title = latest.title,
                    artist = latest.artist,
                    album = latest.album,
                    sourceId = latest.sourceId,
                    format = latest.format,
                    isLocal = latest.isLocal,
                    isLossless = latest.isLossless,
                    playCount = list.size,
                    totalDurationMs = list.sumOf { it.effectiveDurationMs.coerceAtLeast(0L) },
                )
            }.sortedWith(trackComparator).take(rankingLimit)

            // Artist rankings
            val artistComparator = when (rankBy) {
                RankBy.PLAY_COUNT -> compareByDescending<ArtistRankEntry> { it.playCount }
                    .thenByDescending { it.totalDurationMs }
                    .thenBy { it.artist }
                RankBy.DURATION -> compareByDescending<ArtistRankEntry> { it.totalDurationMs }
                    .thenByDescending { it.playCount }
                    .thenBy { it.artist }
            }
            val artistEvents = linkedMapOf<String, MutableList<ListeningEvent>>()
            filtered.filter { it.artist.isNotBlank() }.forEach { event ->
                SmartDiscoveryEngine.splitArtists(event.artist).forEach { name ->
                    artistEvents.getOrPut(name) { mutableListOf() }.add(event)
                }
            }
            val topArtists = artistEvents
                .map { (artist, list) ->
                    ArtistRankEntry(
                        artist = artist,
                        playCount = list.size,
                        totalDurationMs = list.sumOf { it.effectiveDurationMs.coerceAtLeast(0L) },
                        distinctTrackCount = list.mapTo(HashSet()) { it.identityKey }.size,
                    )
                }.sortedWith(artistComparator).take(rankingLimit)

            // Album rankings
            val albumComparator = when (rankBy) {
                RankBy.PLAY_COUNT -> compareByDescending<AlbumRankEntry> { it.playCount }
                    .thenByDescending { it.totalDurationMs }
                    .thenBy { it.album }
                RankBy.DURATION -> compareByDescending<AlbumRankEntry> { it.totalDurationMs }
                    .thenByDescending { it.playCount }
                    .thenBy { it.album }
            }
            val topAlbums = filtered
                .filter { it.album.isNotBlank() }
                .groupBy { it.album.trim() to it.artist.trim() }
                .map { (key, list) ->
                    AlbumRankEntry(
                        album = key.first,
                        artist = key.second,
                        playCount = list.size,
                        totalDurationMs = list.sumOf { it.effectiveDurationMs.coerceAtLeast(0L) },
                        distinctTrackCount = list.mapTo(HashSet()) { it.identityKey }.size,
                    )
                }.sortedWith(albumComparator).take(rankingLimit)

            val scopeDesc = "统计范围：${startDate.format(FULL_DATE_FMT)} 至 ${endDate.format(FULL_DATE_FMT)}（${period.label}）"
            val methodologyNote = "统计口径：仅计入真实播放有效时长（单曲播放 ≥30 秒、达到曲目 80% 或自然播完记为 1 次有效播放；暂停、缓冲与拖动不计入），且仅统计账本启用后记录的真实数据，不推算补造历史未记录数据。"

            return PeriodReport(
                period = period,
                rangeStartMs = rangeStartMs,
                rangeEndMs = rangeEndMs,
                totalDurationMs = totalDuration,
                totalEffectivePlays = filtered.size,
                dailyTrend = dailyTrend,
                hourlyDistribution = hourlyDistribution,
                hourlyDurationMs = hourlyDurationMs,
                calendarHeatmap = calendarHeatmap,
                topTracks = topTracks,
                topArtists = topArtists,
                topAlbums = topAlbums,
                scopeDescription = scopeDesc,
                methodologyNote = methodologyNote,
            )
        }

        fun exportJson(events: List<ListeningEvent>): String {
            val root = JSONObject().apply {
                put("schemaVersion", SCHEMA_VERSION)
                put("exportedAtMs", System.currentTimeMillis())
                put("count", events.size)
                put("events", eventsToJsonArray(events))
            }
            return root.toString(2)
        }

        fun exportCsv(events: List<ListeningEvent>): String {
            val sb = StringBuilder()
            sb.appendLine(
                "id,identityKey,title,artist,album,sourceId,sourceKey,format,isLocal,isLossless,startedAtMs,effectiveDurationMs,trackDurationMs,completed,skipped,repeated,playSource",
            )
            for (e in events) {
                sb.append(csvEscape(e.id)).append(',')
                sb.append(csvEscape(e.identityKey)).append(',')
                sb.append(csvEscape(e.title)).append(',')
                sb.append(csvEscape(e.artist)).append(',')
                sb.append(csvEscape(e.album)).append(',')
                sb.append(csvEscape(e.sourceId)).append(',')
                sb.append(csvEscape(e.sourceKey)).append(',')
                sb.append(csvEscape(e.format)).append(',')
                sb.append(e.isLocal).append(',')
                sb.append(e.isLossless).append(',')
                sb.append(e.startedAtMs).append(',')
                sb.append(e.effectiveDurationMs).append(',')
                sb.append(e.trackDurationMs).append(',')
                sb.append(e.completed).append(',')
                sb.append(e.skipped).append(',')
                sb.append(e.repeated).append(',')
                sb.append(csvEscape(e.playSource)).append('\n')
            }
            return sb.toString()
        }

        private data class PeriodBounds(
            val startDate: LocalDate,
            val endDate: LocalDate,
            val startMs: Long,
            val endMs: Long,
        )

        private fun resolvePeriodBounds(
            period: StatsPeriod,
            today: LocalDate,
            nowMs: Long,
            zoneId: ZoneId,
        ): PeriodBounds {
            return when (period) {
                StatsPeriod.Today -> {
                    val startMs = today.atStartOfDay(zoneId).toInstant().toEpochMilli()
                    val endMs = today.plusDays(1).atStartOfDay(zoneId).toInstant().toEpochMilli() - 1L
                    PeriodBounds(today, today, startMs, maxOf(endMs, nowMs))
                }
                StatsPeriod.Last7Days -> {
                    val startDate = today.minusDays(6)
                    val startMs = startDate.atStartOfDay(zoneId).toInstant().toEpochMilli()
                    val endMs = today.plusDays(1).atStartOfDay(zoneId).toInstant().toEpochMilli() - 1L
                    PeriodBounds(startDate, today, startMs, endMs)
                }
                StatsPeriod.Last30Days -> {
                    val startDate = today.minusDays(29)
                    val startMs = startDate.atStartOfDay(zoneId).toInstant().toEpochMilli()
                    val endMs = today.plusDays(1).atStartOfDay(zoneId).toInstant().toEpochMilli() - 1L
                    PeriodBounds(startDate, today, startMs, endMs)
                }
                StatsPeriod.ThisMonth -> {
                    val startDate = today.withDayOfMonth(1)
                    val startMs = startDate.atStartOfDay(zoneId).toInstant().toEpochMilli()
                    val endMs = today.plusDays(1).atStartOfDay(zoneId).toInstant().toEpochMilli() - 1L
                    PeriodBounds(startDate, today, startMs, endMs)
                }
                StatsPeriod.ThisYear -> {
                    val startDate = today.withDayOfYear(1)
                    val startMs = startDate.atStartOfDay(zoneId).toInstant().toEpochMilli()
                    val endMs = today.plusDays(1).atStartOfDay(zoneId).toInstant().toEpochMilli() - 1L
                    PeriodBounds(startDate, today, startMs, endMs)
                }
                is StatsPeriod.Custom -> {
                    val low = minOf(period.startMs, period.endMs)
                    val high = maxOf(period.startMs, period.endMs)
                    val startDate = Instant.ofEpochMilli(low).atZone(zoneId).toLocalDate()
                    val endDate = Instant.ofEpochMilli(high).atZone(zoneId).toLocalDate()
                    PeriodBounds(startDate, endDate, low, high)
                }
            }
        }

        private fun computeStreakDays(activeDays: Set<LocalDate>, today: LocalDate): Int {
            if (activeDays.isEmpty()) return 0
            var cursor = when {
                today in activeDays -> today
                today.minusDays(1) in activeDays -> today.minusDays(1)
                else -> return 0
            }
            var streak = 0
            while (cursor in activeDays) {
                streak++
                cursor = cursor.minusDays(1)
            }
            return streak
        }

        private fun computeIntensityLevel(durationMs: Long, maxDurationMs: Long): Int {
            if (durationMs <= 0L || maxDurationMs <= 0L) return 0
            val ratio = durationMs.toDouble() / maxDurationMs.toDouble()
            return when {
                ratio >= 0.75 -> 4
                ratio >= 0.50 -> 3
                ratio >= 0.25 -> 2
                else -> 1
            }
        }

        private fun eventsToJsonArray(events: List<ListeningEvent>): JSONArray {
            val arr = JSONArray()
            for (e in events) {
                arr.put(
                    JSONObject().apply {
                        put("id", e.id)
                        put("identityKey", e.identityKey)
                        put("title", e.title)
                        put("artist", e.artist)
                        put("album", e.album)
                        put("sourceId", e.sourceId)
                        put("sourceKey", e.sourceKey)
                        put("format", e.format)
                        put("isLocal", e.isLocal)
                        put("isLossless", e.isLossless)
                        put("startedAtMs", e.startedAtMs)
                        put("effectiveDurationMs", e.effectiveDurationMs)
                        put("trackDurationMs", e.trackDurationMs)
                        put("completed", e.completed)
                        put("skipped", e.skipped)
                        put("repeated", e.repeated)
                        put("playSource", e.playSource)
                    },
                )
            }
            return arr
        }

        private fun eventFromJson(obj: JSONObject): ListeningEvent = ListeningEvent(
            id = obj.optString("id", UUID.randomUUID().toString()),
            identityKey = obj.optString("identityKey", ""),
            title = obj.optString("title", ""),
            artist = obj.optString("artist", ""),
            album = obj.optString("album", ""),
            sourceId = obj.optString("sourceId", "local"),
            sourceKey = obj.optString("sourceKey", ""),
            format = obj.optString("format", ""),
            isLocal = obj.optBoolean("isLocal", obj.optString("sourceId", "local") == "local"),
            isLossless = obj.optBoolean("isLossless", false),
            startedAtMs = obj.optLong("startedAtMs", 0L),
            effectiveDurationMs = obj.optLong("effectiveDurationMs", 0L),
            trackDurationMs = obj.optLong("trackDurationMs", 0L),
            completed = obj.optBoolean("completed", false),
            skipped = obj.optBoolean("skipped", false),
            repeated = obj.optBoolean("repeated", false),
            playSource = ListeningPlaySources.normalize(obj.optString("playSource", ListeningPlaySources.OTHER)),
        )

        private fun csvEscape(value: String): String {
            val safe = if (value.trimStart().firstOrNull() in setOf('=', '+', '-', '@')) "'$value" else value
            if (safe.none { it == ',' || it == '"' || it == '\n' || it == '\r' }) return safe
            return "\"" + safe.replace("\"", "\"\"") + "\""
        }
    }
}
