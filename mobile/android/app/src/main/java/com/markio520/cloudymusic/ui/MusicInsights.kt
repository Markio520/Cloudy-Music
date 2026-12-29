package com.markio520.cloudymusic.ui

import android.net.Uri
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.recommend.FmFeedbackUndo
import com.markio520.cloudymusic.data.recommend.PrivateFmEngine
import com.markio520.cloudymusic.data.recommend.RecommendationEngine
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.data.recommend.TrackPlayStats as PreferenceStats
import com.markio520.cloudymusic.data.stats.ListeningLedgerSnapshot
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.data.stats.ListeningPlaySources
import com.markio520.cloudymusic.data.stats.StatsExportFormat
import com.markio520.cloudymusic.data.stats.TrackPlayStats
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.screens.ListeningReportState
import java.time.Instant
import java.time.ZoneId
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private fun MainUiState.pool() = sequenceOf(localTracks, favoriteTracks, recentTracks).flatten()
    .filter { it.playable }.distinctBy { it.identityKey }.toList()

// A restored queue can reach the controller before the screen collects its
// source, and before Media3 confirms the new current row.
internal fun PlaybackUiState.fmRefill(): Pair<List<TrackItem>, Int>? {
    if (playSource != ListeningPlaySources.FM || currentIndex !in queue.indices ||
        queue.lastIndex - currentIndex > 2 || currentTrack?.identityKey != queue[currentIndex].identityKey
    ) return null
    return queue to currentIndex
}

// The same title, or even the same track, can produce consecutive notices.
// A rendered action belongs to one feedback event, never to its label.
internal class FmFeedbackActions(private val engine: PrivateFmEngine) {
    private var undo: (() -> Unit)? = null
    private var secondary: Pair<String, () -> Unit>? = null

    fun clear() {
        undo = null
        secondary = null
    }

    fun bind(
        token: FmFeedbackUndo,
        artist: String,
        onUndo: (RecommendationPreferences) -> Unit,
        onReduce: (String) -> Unit,
    ): () -> Unit {
        lateinit var action: () -> Unit
        fun claim(): Boolean {
            if (undo !== action || engine.peekLastUndo() !== token) return false
            clear()
            return true
        }
        action = { if (claim()) engine.undoLastFeedback()?.let(onUndo) }
        undo = action
        secondary = if (artist.isBlank()) null else "少推这位歌手" to { if (claim()) onReduce(artist) }
        return action
    }

    fun artistAction(undoAction: (() -> Unit)?): Pair<String, () -> Unit>? =
        secondary.takeIf { undoAction != null && undoAction === undo }
}

// Null means superseded, not an empty library. Only the small scored batch
// crosses back to the UI thread. Progress ticks keep the same queue instance.
internal suspend fun awaitFmBatch(
    initial: PlaybackUiState,
    revision: Long,
    playback: () -> PlaybackUiState,
    currentRevision: () -> Long,
    preferences: () -> RecommendationPreferences,
    score: suspend () -> List<TrackItem>,
): List<TrackItem>? {
    val candidates = score()
    val now = playback()
    if (currentRevision() != revision || now.playSource != initial.playSource) return null
    // On a cold launcher shortcut, the saved queue may arrive paused while
    // scoring. Restoring it did not issue a newer playback command.
    val restored = initial.queue.isEmpty() && now.queue.isNotEmpty() && !now.isPlaying && !now.isActive
    if (!restored && (now.queue !== initial.queue || now.currentIndex != initial.currentIndex)) return null
    val latest = preferences()
    return candidates.filterNot { RecommendationEngine.isTrackExcluded(it, latest) }
}

internal fun fmExclusions(pool: List<TrackItem>, queue: List<TrackItem>, index: Int): Set<String> {
    val position = index.coerceIn(0, queue.size)
    val upcoming = queue.subList(position, queue.size).mapTo(hashSetOf()) { it.identityKey }
    // With a small library, recycle only once the queue reaches its last song.
    val recent = queue.subList((position - 20).coerceAtLeast(0), position).mapTo(hashSetOf()) { it.identityKey }
    val avoid = upcoming + recent
    return if (queue.lastIndex == index && pool.none { it.identityKey !in avoid }) upcoming else avoid
}

internal fun Map<String, TrackPlayStats>.forRecommendations() = mapValues { (_, item) ->
    PreferenceStats(item.identityKey, item.effectivePlayCount, item.completedCount, item.skipCount,
        item.repeatCount, item.totalEffectiveDurationMs, item.lastPlayedAtMs)
}

// Preserve the day's order through restarts and history changes, but never resurrect removed tracks.
internal fun stableDaily(
    tracks: List<TrackItem>, hearts: Set<String>, stats: Map<String, PreferenceStats>,
    prefs: RecommendationPreferences, day: String, refresh: Int = 0,
    nowMs: Long = RecommendationEngine.defaultNowMsForDate(day),
): List<RecommendedTrack> {
    if (tracks.isEmpty()) return emptyList()
    val saved = if (refresh == 0) prefs.recentDailyHistory[day].orEmpty() else emptyList()
    val keep = if (saved.isEmpty()) emptyList() else {
        val wanted = saved.toSet()
        val available = tracks.filter { it.identityKey in wanted && !RecommendationEngine.isTrackExcluded(it, prefs) }
            .associateBy { it.identityKey }
        val profile = RecommendationEngine.buildAffinityProfile(tracks, hearts, stats, prefs, day)
        saved.distinct().mapNotNull { available[it] }.map {
            RecommendationEngine.scoreTrackWithProfile(it, hearts, stats, prefs, profile, nowMs)
        }
    }
    if (keep.size >= minOf(20, tracks.size)) return keep
    val generated = RecommendationEngine.generateDailyRecommendations(tracks, hearts, stats, prefs, day, refresh, nowMs = nowMs)
    return (keep + generated).distinctBy { it.track.identityKey }.take(20)
}

internal fun nextRecommendationCheck(
    items: List<RecommendedTrack>, now: Long, zone: ZoneId = ZoneId.systemDefault(),
): Long {
    val tomorrow = Instant.ofEpochMilli(now).atZone(zone).toLocalDate().plusDays(1)
    val midnight = tomorrow.atStartOfDay(zone).toInstant().toEpochMilli()
    return items.fold(midnight) { earliest, item ->
        val added = item.track.addedAt
        when {
            added > now -> minOf(earliest, added)
            RecommendationEngine.isNewlyAdded(added, now) -> minOf(earliest, added + RecommendationEngine.NEW_TRACK_WINDOW_MS)
            else -> earliest
        }
    }
}

/** UI-owned observations only. Playback and its recorder live independently of the activity. */
class MusicInsights(
    private val app: CloudyApp,
    private val vm: MainViewModel,
    private val scope: CoroutineScope,
) {
    private val db = app.repository.db
    private val writes = Dispatchers.IO.limitedParallelism(1)
    private val feedback = PrivateFmEngine()
    private val feedbackActions = FmFeedbackActions(feedback)

    fun feedbackArtistAction(undoAction: (() -> Unit)?) = feedbackActions.artistAction(undoAction)
    private val _daily = MutableStateFlow<List<RecommendedTrack>>(emptyList())
    val daily = _daily.asStateFlow()
    private val _refreshingDaily = MutableStateFlow(false)
    val refreshingDaily = _refreshingDaily.asStateFlow()
    private val _stats = MutableStateFlow<Map<String, TrackPlayStats>>(emptyMap())
    val stats = _stats.asStateFlow()
    private val _ledger = MutableStateFlow(ListeningLedgerSnapshot())
    val ledger = _ledger.asStateFlow()
    private val _prefs = MutableStateFlow(RecommendationPreferences())
    val prefs = _prefs.asStateFlow()
    private val loaded = kotlinx.coroutines.CompletableDeferred<Unit>()
    private val ready get() = loaded.isCompleted
    private var dailyJob: Job? = null
    private var expiryJob: Job? = null
    private var lastCheck = 0L
    private var nextCheck = Long.MAX_VALUE
    private var dailyDate = ""
    private var dailyZone = ZoneId.systemDefault()
    private var fmJob: Job? = null
    internal val reportState = ListeningReportState()

    init {
        scope.launch {
            val (store, saved) = withContext(Dispatchers.IO) {
                app.listeningLedger to RecommendationEngine.loadPreferences(db)
            }
            _prefs.value = saved.copy(recordBehaviorEnabled = store.isRecordingEnabled)
            feedback.updatePreferences(_prefs.value)
            app.playback.setListeningRecording(store.isRecordingEnabled)
            _ledger.value = store.snapshot.value
            _stats.value = withContext(Dispatchers.Default) {
                ListeningLedgerStore.buildTrackPlayStatsMap(store.getAllEvents())
            }
            loaded.complete(Unit)
            launch {
                store.snapshot.collectLatest { snapshot ->
                    _ledger.value = snapshot
                    _stats.value = withContext(Dispatchers.Default) {
                        ListeningLedgerStore.buildTrackPlayStatsMap(snapshot.events)
                    }
                }
            }
            launch {
                // Recent plays change with every song and must not rescore the library each time.
                vm.ui.map { it.localTracks to it.favoriteTracks }
                    .distinctUntilChanged().collect { updateDaily() }
            }
            // Do not collect every 60 ms position update as a request to score the entire library.
            vm.playbackState.map { it.fmRefill() }
                .distinctUntilChanged().collectLatest { request ->
                    val (queue, index) = request ?: return@collectLatest
                    val initial = vm.playbackState.value
                    if (initial.queue !== queue || initial.fmRefill() != request) return@collectLatest
                    val next = pickFm(queue, index, initial, app.playback.controlRevision) ?: return@collectLatest
                    if (next.isEmpty()) return@collectLatest
                    if (index >= 20 || next.any { track -> queue.any { it.identityKey == track.identityKey } }) {
                        app.playback.clearPlayedTracks(undoable = false) {}
                    }
                    app.playback.appendToQueue(next) {}
                }
        }
    }

    private fun updateDaily(nextBatch: Boolean = false) {
        if (!ready) return
        dailyJob?.cancel()
        expiryJob?.cancel()
        val now = System.currentTimeMillis()
        val zone = ZoneId.systemDefault()
        val today = Instant.ofEpochMilli(now).atZone(zone).toLocalDate().toString()
        val ui = vm.ui.value
        val config = prefs.value
        val batch = config.batchOn(today) + if (nextBatch) 1 else 0
        val refresh = if (nextBatch) batch else 0
        dailyJob = scope.launch {
            val items = withContext(Dispatchers.Default) {
                stableDaily(ui.pool(), ui.favoriteKeys, stats.value.forRecommendations(), config, today, refresh, now)
            }
            lastCheck = now
            dailyDate = today
            dailyZone = zone
            nextCheck = nextRecommendationCheck(items, now, zone)
            _daily.value = items
            save(RecommendationEngine.recordDailyHistory(prefs.value, today, items, batch = batch))
            expiryJob = scope.launch {
                delay((nextCheck - System.currentTimeMillis()).coerceAtLeast(1L))
                updateDaily()
            }
        }
    }

    fun recheckDaily() {
        val now = System.currentTimeMillis()
        if (now < lastCheck || now >= nextCheck || ZoneId.systemDefault() != dailyZone) updateDaily()
    }

    fun refreshDaily() {
        if (!ready || _refreshingDaily.value) return
        _refreshingDaily.value = true
        updateDaily(nextBatch = true)
        dailyJob?.invokeOnCompletion { _refreshingDaily.value = false }
    }

    private suspend fun pickFm(queue: List<TrackItem>, index: Int, initial: PlaybackUiState, revision: Long) = awaitFmBatch(
        initial, revision, { vm.playbackState.value }, { app.playback.controlRevision }, { prefs.value },
    ) {
        // A launcher shortcut can run before the saved preferences are read.
        loaded.await()
        val ui = vm.ui.value
        val config = prefs.value
        withContext(Dispatchers.Default) {
            val pool = ui.pool().filterNot { RecommendationEngine.isTrackExcluded(it, config) }
            // Score against the full library so a heart on the current track can influence the next batch.
            PrivateFmEngine(config).ensureQueue(
                pool, ui.favoriteKeys, stats.value.forRecommendations(), minSize = 6,
                avoidKeys = fmExclusions(pool, queue, index),
            ).map { it.track }
        }
    }

    fun playFm(onStarted: () -> Unit) {
        val state = vm.playbackState.value
        if (state.playSource == ListeningPlaySources.FM && state.currentTrack != null) {
            app.playback.resumePlayback()
            onStarted()
            return
        }
        fmJob?.cancel()
        app.playback.notePlaybackControl()
        val revision = app.playback.controlRevision
        fmJob = scope.launch {
            val tracks = pickFm(emptyList(), 0, state, revision) ?: return@launch
            if (tracks.isEmpty()) {
                vm.showMessage("没有可推荐的歌曲，请添加音乐或调整推荐偏好")
                return@launch
            }
            app.playback.playQueue(tracks, 0, source = ListeningPlaySources.FM)
            onStarted()
        }
    }

    fun dislike(track: TrackItem) {
        if (!ready || track.identityKey in prefs.value.dislikedTrackKeys) return
        val (updated, undo) = feedback.dislikeTrack(track)
        val artist = track.artist.takeUnless { RecommendationEngine.isArtistReduced(it, updated.reducedArtists) }.orEmpty()
        applyFeedback(updated, undo, artist)
    }

    fun reduceArtist(artist: String) {
        if (!ready || artist.isBlank() || RecommendationEngine.isArtistReduced(artist, prefs.value.reducedArtists)) return
        val (updated, undo) = feedback.reduceArtist(artist)
        applyFeedback(updated, undo)
    }

    private fun applyFeedback(updated: RecommendationPreferences, token: FmFeedbackUndo, artist: String = "") {
        save(updated)
        updateDaily()
        val state = vm.playbackState.value
        if (state.playSource == ListeningPlaySources.FM) {
            val blocked = state.queue.filter { RecommendationEngine.isTrackExcluded(it, updated) }
                .mapTo(hashSetOf()) { it.identityKey }
            if (blocked.isNotEmpty()) app.playback.removeQueueItems(blocked)
        }
        vm.showAction(token.label, "撤销", feedbackActions.bind(token, artist, ::undoFeedback, ::reduceArtist))
    }

    private fun undoFeedback(restored: RecommendationPreferences) {
        save(restored)
        updateDaily()
        vm.showMessage("已撤销本次推荐反馈")
    }

    fun changePrefs(updated: RecommendationPreferences) {
        if (!ready) return
        feedbackActions.clear()
        val rerank = prefs.value.personalizedEnabled != updated.personalizedEnabled
        save(updated)
        if (rerank) refreshDaily() else updateDaily()
    }

    private fun save(next: RecommendationPreferences) {
        if (next == prefs.value) return
        _prefs.value = next
        feedback.updatePreferences(next)
        scope.launch(writes) {
            runCatching { RecommendationEngine.savePreferences(db, next) }
                .onFailure { withContext(Dispatchers.Main) { vm.showMessage("推荐偏好保存失败") } }
        }
    }

    fun setRecording(enabled: Boolean) {
        if (!ready) return
        if (!enabled) app.playback.setListeningRecording(false)
        scope.launch {
            try {
                withContext(writes) { app.listeningLedger.setRecordingEnabled(enabled) }
                app.playback.setListeningRecording(enabled)
                save(prefs.value.copy(recordBehaviorEnabled = enabled))
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                app.playback.setListeningRecording(app.listeningLedger.isRecordingEnabled)
                vm.showMessage("未能保存听歌记录设置")
            }
        }
    }

    fun clearRecords(remove: ListeningLedgerStore.() -> Int) {
        scope.launch {
            try {
                val damaged = app.listeningLedger.snapshot.value.readFailed
                val count = withContext(writes) { app.listeningLedger.remove() }
                if (damaged && !app.listeningLedger.snapshot.value.readFailed) {
                    vm.showMessage("已备份损坏的记录文件，可重新开启记录")
                } else vm.showMessage("已删除 $count 条听歌记录")
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                vm.showMessage("清理听歌记录失败，原记录已保留")
            }
        }
    }

    fun export(uri: Uri, format: StatsExportFormat) {
        scope.launch {
            val ok = withContext(Dispatchers.IO) {
                runCatching {
                    val text = when (format) {
                        StatsExportFormat.JSON -> app.listeningLedger.exportJson()
                        StatsExportFormat.CSV -> app.listeningLedger.exportCsv()
                    }
                    checkNotNull(app.contentResolver.openOutputStream(uri, "wt")).bufferedWriter().use { it.write(text) }
                }.isSuccess
            }
            vm.showMessage(if (ok) "听歌记录已导出" else "导出失败，请重新选择保存位置")
        }
    }
}
