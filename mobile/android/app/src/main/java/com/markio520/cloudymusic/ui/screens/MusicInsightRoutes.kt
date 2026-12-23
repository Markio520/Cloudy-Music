package com.markio520.cloudymusic.ui.screens

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts.CreateDocument
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.recommend.RecommendationEngine
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.data.stats.ListeningLedgerStore
import com.markio520.cloudymusic.data.stats.ListeningPlaySources
import com.markio520.cloudymusic.data.stats.StatsExportFormat
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.MainViewModel
import java.time.LocalDate
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.withContext

@Composable
private fun currentPlayback(vm: MainViewModel): Pair<String?, Boolean> {
    val changes = remember(vm) {
        vm.playbackState.map { it.currentTrack?.identityKey to it.isPlaying }.distinctUntilChanged()
    }
    return changes.collectAsState(null to false).value
}

@Composable
private fun insightTracks(vm: MainViewModel): List<TrackItem> {
    val ui by vm.ui.collectAsState()
    return remember(ui.localTracks, ui.favoriteTracks, ui.recentTracks) {
        (ui.localTracks + ui.favoriteTracks + ui.recentTracks).distinctBy { it.identityKey }
    }
}

@Composable
fun DailyRoute(
    vm: MainViewModel,
    onMore: (TrackItem) -> Unit,
    onAdd: (TrackItem) -> Unit,
    onPrefs: () -> Unit,
    onScan: () -> Unit,
) {
    val recommendations by vm.music.daily.collectAsState()
    val settings by vm.music.prefs.collectAsState()
    val ui by vm.ui.collectAsState()
    val (playingKey, isPlaying) = currentPlayback(vm)
    val tracks = remember(recommendations) { recommendations.map { it.track } }
    val day = LocalDate.now()
    DailyRecommendScreen(
        dateLabel = "${day.monthValue} 月 ${day.dayOfMonth} 日",
        dateMonth = day.monthValue,
        dateDay = day.dayOfMonth,
        onShufflePlay = { vm.playTracksFrom(tracks.shuffled(), 0, ListeningPlaySources.DAILY) },
        recommendations = recommendations,
        currentTrackKey = playingKey,
        isPlaying = isPlaying,
        favoriteKeys = ui.favoriteKeys,
        personalizedEnabled = settings.personalizedEnabled,
        onBack = vm::closeOverlay,
        onPlayAll = { vm.playTracksFrom(tracks, 0, ListeningPlaySources.DAILY) },
        onRefreshBatch = vm.music::refreshDaily,
        onPlayTrack = { _, index -> vm.playTracksFrom(tracks, index, ListeningPlaySources.DAILY) },
        onToggleFavorite = vm::toggleFavorite,
        onAddToPlaylist = onAdd,
        onMoreClick = onMore,
        onDislikeTrack = vm.music::dislike,
        onReduceArtist = vm.music::reduceArtist,
        onOpenPrefs = onPrefs,
        onScanLibrary = onScan,
    )
}

@Composable
fun SimilarRoute(
    vm: MainViewModel,
    seed: TrackItem,
    onMore: (TrackItem) -> Unit,
    onAdd: (TrackItem) -> Unit,
) {
    val tracks = insightTracks(vm)
    val config by vm.music.prefs.collectAsState()
    val ledger by vm.music.ledger.collectAsState()
    val ui by vm.ui.collectAsState()
    val (playingKey, isPlaying) = currentPlayback(vm)
    val hearts = if (config.personalizedEnabled) ui.favoriteKeys else emptySet()
    val similar by produceState<List<RecommendedTrack>>(emptyList(), seed, tracks, hearts, config, ledger) {
        value = withContext(Dispatchers.Default) {
            val pairs = if (config.personalizedEnabled) ListeningLedgerStore.buildCoPlayPairs(ledger.events)
                .groupBy { it.firstKey }.mapValues { (_, list) -> list.associate { it.secondKey to it.count } }
                else emptyMap()
            val tags = vm.getApplication<CloudyApp>().proAudio.tagOverrides.value
            RecommendationEngine.findSimilarTracks(
                seed, tracks, hearts, pairs, config,
                genres = tags.mapValues { it.value.genre },
                albumArtists = tags.mapValues { it.value.albumArtist },
            )
        }
    }
    SimilarTracksScreen(
        seedTrack = seed,
        similarTracks = similar,
        currentTrackKey = playingKey,
        isPlaying = isPlaying,
        favoriteKeys = ui.favoriteKeys,
        onBack = vm::closeOverlay,
        onStartRoam = { vm.playTracksFrom(it, 0, ListeningPlaySources.HOME) },
        onPlayTrack = { _, index -> vm.playTracksFrom(similar.map { it.track }, index, ListeningPlaySources.HOME) },
        onToggleFavorite = vm::toggleFavorite,
        onAddToPlaylist = onAdd,
        onMoreClick = onMore,
    )
}

@Composable
fun PreferencesRoute(vm: MainViewModel) {
    val tracks = insightTracks(vm)
    val config by vm.music.prefs.collectAsState()
    RecommendationPrefsScreen(
        prefs = config,
        trackLookup = remember(tracks) { tracks.associateBy { it.identityKey } },
        onBack = vm::closeOverlay,
        onTogglePersonalized = { vm.music.changePrefs(config.copy(personalizedEnabled = it)) },
        onToggleRecordBehavior = vm.music::setRecording,
        onRestoreDislikedTrack = { vm.music.changePrefs(config.copy(dislikedTrackKeys = config.dislikedTrackKeys - it)) },
        onRestoreReducedArtist = { vm.music.changePrefs(config.copy(reducedArtists = config.reducedArtists - it)) },
        onResetPreferences = { vm.music.changePrefs(RecommendationPreferences(recordBehaviorEnabled = config.recordBehaviorEnabled)) },
    )
}

@Composable
fun StatsRoute(vm: MainViewModel, onArtist: (String) -> Unit, onAlbum: (String, String) -> Unit) {
    val tracks = insightTracks(vm)
    val ledger by vm.music.ledger.collectAsState()
    val ui by vm.ui.collectAsState()
    val json = rememberLauncherForActivityResult(CreateDocument(StatsExportFormat.JSON.mimeType)) {
        if (it != null) vm.music.export(it, StatsExportFormat.JSON)
    }
    val csv = rememberLauncherForActivityResult(CreateDocument(StatsExportFormat.CSV.mimeType)) {
        if (it != null) vm.music.export(it, StatsExportFormat.CSV)
    }
    ListeningStatsScreen(
        state = vm.music.reportState,
        events = ledger.events,
        allTracks = tracks,
        favoriteTimes = ui.favoriteTimes,
        isRecordingEnabled = ledger.recordingEnabled,
        readFailed = ledger.readFailed,
        onBack = vm::closeOverlay,
        onPlayTrack = { track, queue ->
            if (!track.playable) vm.showMessage("该歌曲已不在曲库，请重新添加")
            else vm.playTracksFrom(queue, queue.indexOfFirst { it.identityKey == track.identityKey }, ListeningPlaySources.RECENT)
        },
        onOpenArtist = { artist ->
            if (ui.localTracks.isEmpty()) vm.showMessage("本机曲库暂无该歌手的作品") else onArtist(artist)
        },
        onOpenAlbum = { album, artist ->
            if (ui.localTracks.isEmpty()) vm.showMessage("本机曲库暂无该专辑") else onAlbum(album, artist)
        },
        onCreatePlaylistFromRanking = vm.music::saveRanking,
        onToggleRecording = vm.music::setRecording,
        onDeleteByTrack = { vm.music.clearRecords { deleteByTrack(it) } },
        onDeleteByDateRange = { start, end -> vm.music.clearRecords { deleteByDateRange(start, end) } },
        onClearAllRecords = { vm.music.clearRecords { clearAll() } },
        onExportData = { format, name ->
            if (format == StatsExportFormat.JSON) json.launch(name) else csv.launch(name)
        },
    )
}
