package com.markio520.cloudymusic.ui

import android.net.Uri
import com.markio520.cloudymusic.CloudyApp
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
    private val _canUndo = MutableStateFlow(false)
    val canUndo = _canUndo.asStateFlow()
    /** Whose song was just disliked, as long as that can be undone: offered as 少推这位歌手. */
    var dislikedArtist: String = ""
        private set
    val feedbackMessage: String? get() = feedback.peekLastUndo()?.label?.takeIf { canUndo.value }
    private val _daily = MutableStateFlow<List<RecommendedTrack>>(emptyList())
    val daily = _daily.asStateFlow()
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
            vm.playbackState.map { Triple(it.playSource, it.currentIndex, it.queue) }
                .distinctUntilChanged().collectLatest { (source, index, queue) ->
                    if (source != ListeningPlaySources.FM || !vm.ui.value.isPrivateFm ||
                        index !in queue.indices || queue.lastIndex - index > 2) return@collectLatest
                    val next = pickFm(queue, index)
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

    fun refreshDaily() = updateDaily(nextBatch = true)

    private suspend fun pickFm(queue: List<TrackItem>, index: Int): List<TrackItem> {
        val ui = vm.ui.value
        val config = prefs.value
        return withContext(Dispatchers.Default) {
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
        if (vm.ui.value.isPrivateFm && state.playSource == ListeningPlaySources.FM && state.currentTrack != null) {
            app.playback.resumePlayback()
            onStarted()
            return
        }
        fmJob?.cancel()
        fmJob = scope.launch {
            // From the launcher shortcut this runs before the saved preferences are read.
            loaded.await()
            val tracks = pickFm(emptyList(), 0)
            if (tracks.isEmpty()) {
                vm.showMessage("没有可推荐的歌曲，请添加音乐或调整推荐偏好")
                return@launch
            }
            app.playback.setPlaySource(ListeningPlaySources.FM)
            app.playback.playQueue(tracks, 0)
            onStarted()
        }
    }

    fun dislike(track: TrackItem) {
        if (!ready || track.identityKey in prefs.value.dislikedTrackKeys) return
        val (updated, undo) = feedback.dislikeTrack(track)
        dislikedArtist = track.artist.takeUnless { RecommendationEngine.isArtistReduced(it, updated.reducedArtists) }.orEmpty()
        applyFeedback(updated, undo.label)
    }

    fun reduceArtist(artist: String) {
        if (!ready || artist.isBlank() || RecommendationEngine.isArtistReduced(artist, prefs.value.reducedArtists)) return
        val (updated, undo) = feedback.reduceArtist(artist)
        dislikedArtist = ""
        applyFeedback(updated, undo.label)
    }

    private fun applyFeedback(updated: RecommendationPreferences, label: String) {
        save(updated)
        _canUndo.value = true
        updateDaily()
        val state = vm.playbackState.value
        if (vm.ui.value.isPrivateFm && state.playSource == ListeningPlaySources.FM) {
            val blocked = state.queue.filter { RecommendationEngine.isTrackExcluded(it, updated) }
                .mapTo(hashSetOf()) { it.identityKey }
            if (blocked.isNotEmpty()) app.playback.removeQueueItems(blocked)
        }
        vm.showMessage(label)
    }

    fun undoFeedback() {
        if (!canUndo.value) return
        val restored = feedback.undoLastFeedback() ?: return
        _canUndo.value = false
        save(restored)
        updateDaily()
        vm.showMessage("已撤销本次推荐反馈")
    }

    fun changePrefs(updated: RecommendationPreferences) {
        if (!ready) return
        _canUndo.value = false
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
